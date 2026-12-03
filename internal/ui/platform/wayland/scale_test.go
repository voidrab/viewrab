//go:build !windows

package wayland

import (
	"image"
	"slices"
	"testing"

	"viewrab/internal/ui/platform"
)

// openScaledWindow opens a window on a compositor with globals and configures
// it at w x h, after running before, which can send the scale the window
// starts at. It returns the first ResizeEvent and answers the first frame.
func openScaledWindow(t *testing.T, globals []Global, w, h int32, before func(f *fakeWM, s *server)) (*fakeWM, *server, platform.Window, platform.ResizeEvent) {
	t.Helper()
	be, f, srv := wmSetup(t, globals)
	win, err := be.NewWindow(platform.WindowOptions{Size: platform.Size{W: 100, H: 100}})
	if err != nil {
		t.Fatal(err)
	}
	f.wait("commit")
	if before != nil {
		before(f, srv)
	}
	f.configure(srv, w, h, 5)
	ev, ok := next(t, win).(platform.ResizeEvent)
	if !ok {
		t.Fatalf("first event is not a resize")
	}
	if ev := next(t, win); ev != (platform.FrameEvent{}) {
		t.Fatalf("second event = %#v", ev)
	}
	return f, srv, win, ev
}

var fractionalGlobals = append(slices.Clone(wmGlobals),
	Global{Name: 10, Interface: "wp_viewporter", Version: 1},
	Global{Name: 11, Interface: "wp_fractional_scale_manager_v1", Version: 1},
)

// TestNewWindowUsesItsObjectIDsInOrder verifies that a window's objects are
// made in the order of their IDs. A compositor built on libwayland refuses a
// new ID beyond the next one, as a protocol error that ends the connection, so
// an ID allocated before another's but sent after it closes every window.
func TestNewWindowUsesItsObjectIDsInOrder(t *testing.T) {
	globals := append(slices.Clone(fractionalGlobals), Global{Name: 12, Interface: "zxdg_decoration_manager_v1", Version: 1})
	be, f, _ := wmSetup(t, globals)
	if _, err := be.NewWindow(platform.WindowOptions{Size: platform.Size{W: 100, H: 100}}); err != nil {
		t.Fatal(err)
	}
	f.wait("commit")
	f.mu.Lock()
	created := slices.Clone(f.created)
	f.mu.Unlock()
	if len(created) != 6 || !slices.IsSorted(created) {
		t.Errorf("objects made with IDs %v, want six in ascending order", created)
	}
}

// TestFractionalScaleDrawsSharp verifies that with wp_fractional_scale_v1 and
// wp_viewporter, a window reports the compositor's fractional scale, takes
// frames of its size at that scale, and shows them at its size through the
// viewport, so that the compositor need not stretch them.
func TestFractionalScaleDrawsSharp(t *testing.T) {
	f, srv, win, ev := openScaledWindow(t, fractionalGlobals, 101, 50, func(f *fakeWM, s *server) {
		// get_fractional_scale came before the initial commit.
		f.mu.Lock()
		frac := f.fractional
		f.mu.Unlock()
		s.send(frac, fractionalPreferredScale, func(e *Encoder) { e.Uint(180) }) // 1.5
	})
	if want := (platform.ResizeEvent{Size: platform.Size{W: 101, H: 50}, Scale: 1.5}); ev != want {
		t.Fatalf("first resize = %#v, want %#v", ev, want)
	}
	// 101 * 1.5 = 151.5 rounds to 152, as paint.NewScaled rounds it.
	win.Present(image.NewRGBA(image.Rect(0, 0, 152, 75)))
	f.wait("create_buffer")
	f.wait("set_destination")
	f.wait("commit")
	f.mu.Lock()
	if f.dest != [2]int32{101, 50} || f.bufSize[f.attached] != [3]int32{152, 75, 608} || f.bufferScale != 0 {
		t.Errorf("destination %v, buffer %v, buffer scale %d; want 101x50 showing 152x75 at no buffer scale", f.dest, f.bufSize[f.attached], f.bufferScale)
	}
	frac := f.fractional
	f.mu.Unlock()

	// A new scale, as on moving to another output, is reported at once, and
	// frames of the old size are refused.
	srv.send(frac, fractionalPreferredScale, func(e *Encoder) { e.Uint(240) })
	if ev := next(t, win); ev != (platform.ResizeEvent{Size: platform.Size{W: 101, H: 50}, Scale: 2}) {
		t.Errorf("rescale = %#v", ev)
	}
	// The same scale again changes nothing; the frame asked for by the new
	// scale comes next.
	srv.send(frac, fractionalPreferredScale, func(e *Encoder) { e.Uint(240) })
	srv.send(frac, fractionalPreferredScale, func(e *Encoder) { e.Uint(0) }) // not a scale: ignored
	if ev := next(t, win); ev != (platform.FrameEvent{}) {
		t.Errorf("after the rescale = %#v, want a frame", ev)
	}
	win.Present(image.NewRGBA(image.Rect(0, 0, 152, 75))) // the old size
	win.Present(image.NewRGBA(image.Rect(0, 0, 202, 100)))
	f.wait("create_buffer")
	f.wait("commit")
	f.mu.Lock()
	if got := f.bufSize[f.attached]; got != [3]int32{202, 100, 808} {
		t.Errorf("buffer at scale 2 = %v, want 202x100", got)
	}
	f.mu.Unlock()

	win.Close()
	f.wait("destroy_viewport") // sent after the fractional scale's destroy
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.destroyed, "viewport") || !slices.Contains(f.destroyed, "fractional_scale") {
		t.Errorf("destroyed %v, want the viewport and fractional scale among them", f.destroyed)
	}
}

// TestIntegerScaleWithoutFractional verifies that without fractional scaling,
// a window takes the integer scale wl_surface prefers, sets it on the surface
// with its first frame at that scale, and ignores it once fractional scaling
// is in use.
func TestIntegerScaleWithoutFractional(t *testing.T) {
	f, _, win, ev := openScaledWindow(t, wmGlobals, 40, 30, func(f *fakeWM, s *server) {
		f.mu.Lock()
		surface := f.surface
		f.mu.Unlock()
		s.send(surface, surfacePreferredBufferScale, func(e *Encoder) { e.Int(2) })
	})
	if want := (platform.ResizeEvent{Size: platform.Size{W: 40, H: 30}, Scale: 2}); ev != want {
		t.Fatalf("first resize = %#v, want %#v", ev, want)
	}
	win.Present(image.NewRGBA(image.Rect(0, 0, 80, 60)))
	f.wait("set_buffer_scale")
	f.wait("commit")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.bufferScale != 2 || f.bufSize[f.attached] != [3]int32{80, 60, 320} || f.viewport != 0 {
		t.Errorf("buffer scale %d, buffer %v, viewport %d; want 2, 80x60 and none", f.bufferScale, f.bufSize[f.attached], f.viewport)
	}
}

// TestFractionalScaleOverridesTheIntegerOne verifies that a window with
// fractional scaling ignores wl_surface's preferred integer scale.
func TestFractionalScaleOverridesTheIntegerOne(t *testing.T) {
	_, _, _, ev := openScaledWindow(t, fractionalGlobals, 40, 30, func(f *fakeWM, s *server) {
		f.mu.Lock()
		surface := f.surface
		f.mu.Unlock()
		s.send(surface, surfacePreferredBufferScale, func(e *Encoder) { e.Int(2) })
	})
	if ev.Scale != 1 {
		t.Errorf("scale %v, want 1: the integer scale applies only without fractional scaling", ev.Scale)
	}
}

