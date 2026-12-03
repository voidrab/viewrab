//go:build !windows

package x11

import (
	"image"
	"slices"
	"sync"
	"time"
	"viewrab/internal/ui/platform/desktop"

	"viewrab/internal/ui/platform"
)

// xdndTarget is the state of a drag from another program over one of the
// program's windows, under the XDND protocol. The dragging program sends
// client messages as the pointer enters, moves over, leaves or drops on the
// window, and the window answers whether it takes the drop.
type xdndTarget struct {
	mu sync.Mutex
	xdndDrag
}

// xdndDrag is the state of one drag from another program.
type xdndDrag struct {
	source  uint32  // the dragging program's window, or zero
	w       *window // the window it is over
	accept  bool    // the drag carries files
	entered bool    // a DragEnter has gone out
	x, y    float64
	// origin is where the window is on the root, worked out at the first
	// move; the window stays put while something is dragged over it.
	origin      image.Point
	originKnown bool
	// dropping is set from a drop until its files arrive, and timer bounds
	// how long they may take.
	dropping bool
	timer    *time.Timer
}

// onMessage handles an XDND client message sent to window w.
func (t *xdndTarget) onMessage(b *Backend, w *window, typ uint32, data func(int) uint32) {
	switch typ {
	case b.atom("XdndEnter"):
		types := []uint32{data(2), data(3), data(4)}
		if data(1)&1 != 0 {
			// More than three types: the full list is on the source window.
			p, err := b.c.getProperty(data(0), b.atom("XdndTypeList"), false, 4096)
			if err == nil {
				types = p.u32s()
			}
		}
		t.mu.Lock()
		t.reset()
		t.source, t.w = data(0), w
		t.accept = slices.Contains(types, b.atom(desktop.URIListMime))
		t.mu.Unlock()
	case b.atom("XdndPosition"):
		t.onPosition(b, w, data(0), int(data(2)>>16), int(data(2)&0xffff))
	case b.atom("XdndLeave"):
		t.mu.Lock()
		if data(0) == t.source && t.w == w {
			t.leave()
			t.reset()
		}
		t.mu.Unlock()
	case b.atom("XdndDrop"):
		t.onDrop(b, w, data(0), data(2))
	}
}

// reset forgets the drag. The caller holds t.mu.
func (t *xdndTarget) reset() {
	if t.timer != nil {
		t.timer.Stop()
	}
	t.xdndDrag = xdndDrag{}
}

// leave tells the window the drag has left it. The caller holds t.mu.
func (t *xdndTarget) leave() {
	if t.entered {
		t.w.emit(platform.DragEvent{Kind: platform.DragLeave, X: t.x, Y: t.y})
	}
}

// onPosition handles the drag moving to (rootX, rootY), answering with
// XdndStatus whether the window takes the drop.
func (t *xdndTarget) onPosition(b *Backend, w *window, source uint32, rootX, rootY int) {
	t.mu.Lock()
	ok := source == t.source && t.w == w && !t.dropping
	accept, origin, known := t.accept, t.origin, t.originKnown
	t.mu.Unlock()
	if !ok {
		return
	}
	if !known {
		ox, oy, _, err := b.c.translate(w.id, b.root, 0, 0)
		if err != nil {
			return
		}
		origin = image.Pt(ox, oy)
		t.mu.Lock()
		t.origin, t.originKnown = origin, true
		t.mu.Unlock()
	}
	x, y := rootX-origin.X, rootY-origin.Y
	action := uint32(0)
	if accept {
		action = b.atom("XdndActionCopy")
		kind := platform.DragMove
		t.mu.Lock()
		if !t.entered {
			kind, t.entered = platform.DragEnter, true
		}
		t.x, t.y = float64(x), float64(y)
		t.mu.Unlock()
		w.emit(platform.DragEvent{Kind: kind, X: float64(x), Y: float64(y)})
	}
	// Flags: whether the drop is taken, and that every move should be told.
	flags := uint32(2)
	if accept {
		flags |= 1
	}
	b.c.Send(sendEvent(source, 0, clientMessage(source, b.atom("XdndStatus"), w.id, flags, 0, 0, action)))
}

// xdndFinish tells the source the drop is over, and whether it was taken.
func (b *Backend) xdndFinish(source, window uint32, taken bool) {
	ok, action := uint32(0), uint32(0)
	if taken {
		ok, action = 1, b.atom("XdndActionCopy")
	}
	b.c.Send(sendEvent(source, 0, clientMessage(source, b.atom("XdndFinished"), window, ok, action)))
}

// onDrop handles a drop: the files are asked for, and arrive by
// SelectionNotify.
func (t *xdndTarget) onDrop(b *Backend, w *window, source, time uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if source != t.source || t.w != w || t.dropping {
		return
	}
	if !t.accept {
		t.reset()
		b.xdndFinish(source, w.id, false)
		return
	}
	t.dropping = true
	t.timer = after(desktop.PasteTimeout, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.dropping && t.source == source {
			t.leave()
			t.reset()
			b.xdndFinish(source, w.id, false)
		}
	})
	b.c.Send(newReq(opConvertSelection, 0).u32(w.id).u32(b.atom("XdndSelection")).u32(b.atom(desktop.URIListMime)).
		u32(b.atom("XdndSelection")).u32(time))
}

// onSelection receives the files of a drop on requestor, in prop.
func (t *xdndTarget) onSelection(b *Backend, requestor, prop uint32) {
	t.mu.Lock()
	if !t.dropping || t.w.id != requestor {
		t.mu.Unlock()
		return
	}
	w, source, x, y := t.w, t.source, t.x, t.y
	t.reset()
	t.mu.Unlock()
	var paths []string
	if prop != atomNone {
		if v, err := b.c.getProperty(requestor, prop, true, desktop.MaxPaste); err == nil {
			paths = desktop.ParseURIList(string(v.value), host())
		}
	}
	b.xdndFinish(source, w.id, len(paths) > 0)
	if len(paths) > 0 {
		w.emit(platform.DropEvent{X: x, Y: y, Paths: paths})
	} else {
		w.emit(platform.DragEvent{Kind: platform.DragLeave, X: x, Y: y})
	}
}
