//go:build !windows

package wayland

import (
	"fmt"
	"io"
	"os"
	"slices"
	"testing"
	"time"

	"viewrab/internal/ui/platform"
)

// dndSetup is a clipSetup whose compositor also records the requests of drag
// and drop, each as a line such as "accept 4278190081 7 text/uri-list".
type dndSetup struct {
	*clipSetup
	reqs []string // guarded by mu
}

func newDnDSetup(t *testing.T, version uint32) *dndSetup {
	t.Helper()
	ds := &dndSetup{clipSetup: newClipSetupVersion(t, true, version)}
	ds.wait("get_data_device")
	ds.mu.Lock()
	defer ds.mu.Unlock()
	ds.extra = func(ev Event, d *Decoder) bool {
		var line string
		switch {
		case ev.Object >= firstServerID && ev.Opcode == offerAccept:
			serial, n := d.Uint(), d.Uint()
			mime := "<null>"
			if n > 0 {
				b := d.take(int(padded(int(n))))
				mime = string(b[:n-1])
			}
			line = fmt.Sprintf("accept %d %s", serial, mime)
		case ev.Object >= firstServerID && ev.Opcode == offerSetActions:
			line = fmt.Sprintf("offer_actions %d %d", d.Uint(), d.Uint())
		case ev.Object >= firstServerID && ev.Opcode == offerFinish:
			line = "finish"
		default:
			return false
		}
		ds.reqs = append(ds.reqs, line)
		ds.log <- line
		return true
	}
	return ds
}

// requests returns the drag and drop requests recorded so far, and forgets
// them.
func (ds *dndSetup) requests() []string {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	r := ds.reqs
	ds.reqs = nil
	return r
}

// offer has another program announce offer, listing mimes.
func (ds *dndSetup) offer(id uint32, mimes ...string) {
	ds.srv.send(ds.device, deviceDataOffer, func(e *Encoder) { e.Uint(id) })
	for _, m := range mimes {
		ds.srv.send(id, offerOffer, func(e *Encoder) { e.String(m) })
	}
}

func (ds *dndSetup) enter(serial, surface, offer uint32, x, y float64) {
	ds.srv.send(ds.device, deviceEnter, func(e *Encoder) { e.Uint(serial).Uint(surface).Fixed(x).Fixed(y).Uint(offer) })
}

func (ds *dndSetup) motion(x, y float64) {
	ds.srv.send(ds.device, deviceMotion, func(e *Encoder) { e.Uint(0).Fixed(x).Fixed(y) })
}

func (ds *dndSetup) event(opcode uint16) { ds.srv.send(ds.device, opcode, nil) }

// sync waits until the client has handled every event sent so far: a pointer
// entry sent after them arrives last.
func (ds *dndSetup) sync() {
	ds.f.t.Helper()
	ds.pointerEnter(1)
}

func wantEvent[T comparable](t *testing.T, win platform.Window, ev T) {
	t.Helper()
	if got, ok := next(t, win).(T); !ok || got != ev {
		t.Errorf("event %#v, want %#v", got, ev)
	}
}

func sameLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("requests\n%q, want\n%q", got, want)
	}
}

// override sets *v to x until the test ends, restoring the old value in a
// cleanup. Call it before the backend that reads *v starts.
func override[T any](t *testing.T, v *T, x T) {
	old := *v
	*v = x
	t.Cleanup(func() { *v = old })
}

func TestDroppedFilesArriveAsTheirPaths(t *testing.T) {
	override(t, &hostname, func() (string, error) { return "here", nil })
	ds := newDnDSetup(t, 3)
	const offer = firstServerID + 1
	ds.offer(offer, "text/plain", uriListMime)
	ds.enter(7, ds.surface, offer, 10, 20)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragEnter, X: 10, Y: 20})
	ds.motion(30, 40)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragMove, X: 30, Y: 40})
	ds.srv.send(offer, offerAction, func(e *Encoder) { e.Uint(actionCopy) })
	ds.event(deviceDrop)
	ds.wait("receive")
	ds.mu.Lock()
	rq := ds.received[0]
	ds.mu.Unlock()
	if rq.offer != offer || rq.mime != uriListMime {
		t.Errorf("receive %+v", rq)
	}
	w := os.NewFile(uintptr(rq.fd), "pipe")
	io.WriteString(w, "# a comment\r\nfile:///tmp/a.pdf\r\nhttp://example.com/b.pdf\nfile://elsewhere/c.pdf\n\nfile://localhost/d%20e.pdf\nfile://here/f.pdf\nfile:\n%zz\n")
	w.Close()
	ev, _ := next(t, ds.win).(platform.DropEvent)
	if ev.X != 30 || ev.Y != 40 || !slices.Equal(ev.Paths, []string{"/tmp/a.pdf", "/d e.pdf", "/f.pdf"}) {
		t.Errorf("drop %#v", ev)
	}
	ds.wait("destroy_offer")
	// The leave that follows the drop has nothing left to end.
	ds.event(deviceLeave)
	ds.sync()
	sameLines(t, ds.requests(), "accept 7 text/uri-list", "offer_actions 1 1", "finish")
}

func TestADropOfNoFilesTellsNothing(t *testing.T) {
	ds := newDnDSetup(t, 3)
	const offer = firstServerID + 1
	ds.offer(offer, uriListMime)
	ds.enter(7, ds.surface, offer, 1, 1)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragEnter, X: 1, Y: 1})
	ds.event(deviceDrop) // no action was chosen, so there is nothing to finish
	ds.wait("receive")
	ds.mu.Lock()
	rq := ds.received[0]
	ds.mu.Unlock()
	w := os.NewFile(uintptr(rq.fd), "pipe")
	io.WriteString(w, "https://example.com/\n")
	w.Close()
	ds.wait("destroy_offer")
	if !quiet(ds.win, 80*time.Millisecond) {
		t.Error("a drop of no files was reported")
	}
	sameLines(t, ds.requests(), "accept 7 text/uri-list", "offer_actions 1 1")
}

func TestADropGivesUpWhenNoPipeCanBeMade(t *testing.T) {
	override(t, &pipe, func() (*os.File, *os.File, error) { return nil, nil, os.ErrInvalid })
	ds := newDnDSetup(t, 3)
	const offer = firstServerID + 1
	ds.offer(offer, uriListMime)
	ds.enter(7, ds.surface, offer, 1, 1)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragEnter, X: 1, Y: 1})
	ds.event(deviceDrop)
	ds.wait("destroy_offer")
	if !quiet(ds.win, 80*time.Millisecond) {
		t.Error("a drop was reported without its files")
	}
}

func TestWindowsRefuseWhatTheyCannotOpen(t *testing.T) {
	ds := newDnDSetup(t, 3)
	const pictures, files, again = firstServerID + 1, firstServerID + 2, firstServerID + 3
	// A drag of no offer, or of an image, is refused, and neither its motion
	// nor its drop tells the window anything.
	ds.enter(5, ds.surface, 0, 1, 1)
	ds.motion(2, 2)
	ds.event(deviceDrop)
	ds.event(deviceLeave)
	ds.offer(pictures, "image/png")
	ds.enter(6, ds.surface, pictures, 1, 1)
	ds.motion(2, 2)
	ds.event(deviceDrop)
	ds.wait("destroy_offer")
	// Neither is a drag over a surface the program does not know.
	ds.offer(files, uriListMime)
	ds.enter(7, 999, files, 1, 1)
	ds.event(deviceLeave)
	ds.wait("destroy_offer")
	// A drag that enters again without leaving first ends the first offer.
	ds.offer(files, uriListMime)
	ds.enter(8, ds.surface, files, 1, 1)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragEnter, X: 1, Y: 1})
	ds.offer(again, uriListMime)
	ds.enter(9, ds.surface, again, 3, 4)
	ds.wait("destroy_offer")
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragEnter, X: 3, Y: 4})
	ds.event(deviceLeave)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragLeave, X: 3, Y: 4})
	ds.wait("destroy_offer")
	sameLines(t, ds.requests(), "accept 6 <null>", "accept 7 <null>",
		"accept 8 text/uri-list", "offer_actions 1 1", "accept 9 text/uri-list", "offer_actions 1 1")
}

func TestAnOldDataDeviceNegotiatesNoActions(t *testing.T) {
	ds := newDnDSetup(t, 2)
	const offer = firstServerID + 1
	ds.offer(offer, uriListMime)
	ds.enter(7, ds.surface, offer, 1, 1)
	wantEvent(t, ds.win, platform.DragEvent{Kind: platform.DragEnter, X: 1, Y: 1})
	ds.srv.send(offer, offerAction, func(e *Encoder) { e.Uint(actionCopy) })
	ds.event(deviceDrop)
	ds.wait("receive")
	ds.mu.Lock()
	rq := ds.received[0]
	ds.mu.Unlock()
	w := os.NewFile(uintptr(rq.fd), "pipe")
	io.WriteString(w, "file:///a.pdf\n")
	w.Close()
	if ev, _ := next(t, ds.win).(platform.DropEvent); !slices.Equal(ev.Paths, []string{"/a.pdf"}) {
		t.Errorf("drop %#v", ev)
	}
	ds.wait("destroy_offer")
	sameLines(t, ds.requests(), "accept 7 text/uri-list")
}
