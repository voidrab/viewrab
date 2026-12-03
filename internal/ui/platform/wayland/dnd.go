//go:build !windows

package wayland

import (
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/platform/desktop"
)

// Events of drag and drop on wl_data_device, opcodes and events of
// wl_data_offer, and the drag actions.
const (
	deviceEnter  = 1
	deviceLeave  = 2
	deviceMotion = 3
	deviceDrop   = 4

	offerAccept     = 0
	offerFinish     = 3
	offerSetActions = 4
	offerAction     = 2

	actionCopy = 1
	actionAsk  = 4
)

// uriListMime is the format files are dragged in.
const uriListMime = desktop.URIListMime

// now and hostname are replaced by tests.
var (
	now      = time.Now
	hostname = os.Hostname
)

// dnd is the state of a drag of files over one of the program's windows.
type dnd struct {
	mu sync.Mutex

	offer  uint32  // the wl_data_offer of the drag over a window, or zero
	over   *window // the window that takes it, or nil when none does
	action uint32  // the action the compositor chose for the offer
	x, y   float64 // where it is over the window
}

// onOfferAction records the drag action the compositor chose for offer.
func (b *Backend) onOfferAction(offer uint32, d *Decoder) {
	action := d.Uint()
	g := &b.dnd
	g.mu.Lock()
	if offer == g.offer {
		g.action = action
	}
	g.mu.Unlock()
}

// onDrag handles the drag events of the data device: a drag entering one of
// the program's windows, moving over it, leaving it and dropping on it. A
// window takes files; it refuses anything else.
func (b *Backend) onDrag(opcode uint16, d *Decoder) {
	g := &b.dnd
	switch opcode {
	case deviceEnter:
		serial, surface, x, y, offer := d.Uint(), d.Uint(), d.Fixed(), d.Fixed(), d.Uint()
		b.dropOffer() // one whose leave never came
		mimes := b.takeMimes(offer)
		w := b.windowFor(surface)
		g.mu.Lock()
		defer g.mu.Unlock()
		g.offer, g.over, g.action, g.x, g.y = offer, nil, 0, x, y
		if offer == 0 {
			return
		}
		if w == nil || !slices.Contains(mimes, uriListMime) {
			b.c.Send(offer, offerAccept, func(e *Encoder) { e.Uint(serial).Uint(0) }) // a null type refuses it
			return
		}
		g.over = w
		b.c.Send(offer, offerAccept, func(e *Encoder) { e.Uint(serial).String(uriListMime) })
		if b.dataVersion >= 3 {
			b.c.Send(offer, offerSetActions, func(e *Encoder) { e.Uint(actionCopy).Uint(actionCopy) })
		}
		w.emit(platform.DragEvent{Kind: platform.DragEnter, X: x, Y: y})
	case deviceMotion:
		_, x, y := d.Uint(), d.Fixed(), d.Fixed()
		g.mu.Lock()
		defer g.mu.Unlock()
		g.x, g.y = x, y
		if g.over != nil {
			g.over.emit(platform.DragEvent{Kind: platform.DragMove, X: x, Y: y})
		}
	case deviceLeave:
		g.mu.Lock()
		if g.over != nil {
			g.over.emit(platform.DragEvent{Kind: platform.DragLeave, X: g.x, Y: g.y})
		}
		g.mu.Unlock()
		b.dropOffer()
	case deviceDrop:
		g.mu.Lock()
		w, offer, action, x, y := g.over, g.offer, g.action, g.x, g.y
		g.offer, g.over = 0, nil
		g.mu.Unlock()
		switch {
		case w != nil:
			b.receiveFiles(w, offer, action, x, y)
		case offer != 0:
			b.c.Send(offer, offerDestroy, nil)
		}
	}
}

// takeMimes returns the formats offer lists, forgetting them.
func (b *Backend) takeMimes(offer uint32) []string {
	cb := &b.clip
	cb.mu.Lock()
	defer cb.mu.Unlock()
	mimes := cb.mimes[offer]
	delete(cb.mimes, offer)
	return mimes
}

// dropOffer destroys the offer of the drag over a window, if there is one.
func (b *Backend) dropOffer() {
	g := &b.dnd
	g.mu.Lock()
	offer := g.offer
	g.offer, g.over = 0, nil
	g.mu.Unlock()
	if offer != 0 {
		b.c.Send(offer, offerDestroy, nil)
	}
}

// finishOffer tells the source of a dropped offer that the drop is done, as
// version 3 requires for an action other than ask, and destroys the offer.
func (b *Backend) finishOffer(offer, action uint32) {
	if b.dataVersion >= 3 && action != 0 && action != actionAsk {
		b.c.Send(offer, offerFinish, nil)
	}
	b.c.Send(offer, offerDestroy, nil)
}

// receiveFiles reads the URIs of the files dropped with offer, in the
// background, and tells w of the local files among them.
func (b *Backend) receiveFiles(w *window, offer, action uint32, x, y float64) {
	r, wr, err := pipe()
	if err != nil {
		b.c.Send(offer, offerDestroy, nil)
		return
	}
	b.c.Send(offer, offerReceive, func(e *Encoder) { e.String(uriListMime).FD(int(wr.Fd())) })
	wr.Close()
	go func() {
		defer r.Close()
		r.SetReadDeadline(now().Add(desktop.PasteTimeout))
		data, err := io.ReadAll(io.LimitReader(r, desktop.MaxPaste))
		b.finishOffer(offer, action)
		host, _ := hostname()
		if paths := desktop.ParseURIList(string(data), host); err == nil && len(paths) > 0 {
			w.emit(platform.DropEvent{X: x, Y: y, Paths: paths})
		}
	}()
}
