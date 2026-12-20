package app

import (
	"image"
	"testing"
	"time"

	"viewrab/internal/ui/platform"
)

// settle lets time pass by d, and one step more, and draws the frames the
// dock's timers would ask for: one a step during a fade, and else one when
// the timer set for its next change fires.
func (f *fixture) settle(d time.Duration) {
	end := f.now.Add(d + dockTick)
	for f.now.Before(end) {
		f.a.Handle(platform.FrameEvent{}) // which sees what changed, and sets out
		step := end.Sub(f.now)
		s := f.a.dock
		switch {
		case s.at != s.target:
			step = min(step, dockTick)
		case s.wake.After(f.now):
			step = min(step, s.wake.Sub(f.now))
		}
		f.now = f.now.Add(step)
		f.a.Handle(platform.FrameEvent{})
	}
	f.a.Handle(platform.FrameEvent{})
}

// hide returns how far the dock has faded.
func (f *fixture) hide() float64 { return f.a.toolbar.DockHide }

// away moves the pointer over the pages, far from the dock, to y.
func (f *fixture) away(y int) { f.pointer(platform.Move, platform.None, winW/2, y) }

// gone lets the dock fade out with the pointer resting away from it.
func (f *fixture) gone() {
	f.t.Helper()
	f.away(winH / 3)
	f.settle(dockPeek + dockIdle + dockOutTime)
	if f.hide() != 1 {
		f.t.Fatalf("the dock has not faded out: %v", f.hide())
	}
}

func TestDockShowsWithoutADocument(t *testing.T) {
	f := newFixture(t)
	f.start()
	f.away(winH / 3)
	f.settle(time.Minute)
	if f.hide() != 0 {
		t.Errorf("the dock faded by %v with no document", f.hide())
	}
}

func TestDockFadesAndComesBack(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 2))
	f.away(winH / 3)
	f.a.Handle(platform.FrameEvent{})
	if f.hide() != 0 {
		t.Fatalf("the dock fades right after the document opens: %v", f.hide())
	}
	f.gone()
	dock := f.a.toolbar.DockRect()
	if f.a.toolbar.Over(image.Pt(dock.Min.X+dock.Dx()/2, dock.Min.Y+dock.Dy()/2)) {
		t.Error("the faded dock takes the pointer")
	}

	// A move anywhere brings it back faintly, on its way at first.
	f.away(winH / 4)
	f.a.Handle(platform.FrameEvent{}) // the frame the move asks for starts it
	f.now = f.now.Add(dockInTime / 4)
	f.a.Handle(platform.FrameEvent{})
	if h := f.hide(); h <= dockFaint || h >= 1 {
		t.Errorf("the dock is not on its way in: %v", h)
	}
	f.settle(dockInTime)
	if f.hide() != dockFaint {
		t.Fatalf("the dock is not faint after a move: %v", f.hide())
	}
	// Moving keeps it; resting lets it go.
	f.settle(dockIdle / 2)
	f.away(winH / 3)
	f.settle(dockIdle / 2)
	if f.hide() != dockFaint {
		t.Errorf("the dock went while the pointer moved: %v", f.hide())
	}
	f.settle(dockIdle + dockOutTime)
	if f.hide() != 1 {
		t.Errorf("the dock stayed while the pointer rested: %v", f.hide())
	}

	// Near it, it shows wholly, stays, and lingers when the pointer goes.
	f.pointer(platform.Move, platform.None, dock.Min.X+dock.Dx()/2, winH-2)
	f.settle(dockInTime)
	if f.hide() != 0 {
		t.Fatalf("the dock does not show near the pointer: %v", f.hide())
	}
	f.settle(time.Minute)
	if f.hide() != 0 {
		t.Errorf("the dock went from under the pointer: %v", f.hide())
	}
	f.away(winH / 3)
	f.settle(dockLinger / 2)
	if f.hide() != 0 {
		t.Errorf("the dock did not linger: %v", f.hide())
	}
	f.settle(dockLinger)
	if f.hide() != dockFaint {
		t.Errorf("the dock is not faint once the pointer left it: %v", f.hide())
	}
	// The pointer leaving the window lets it go.
	f.pointer(platform.Leave, platform.None, 0, 0)
	f.settle(dockOutTime)
	if f.hide() != 1 {
		t.Errorf("the dock stayed after the pointer left the window: %v", f.hide())
	}
}

func TestDockStaysWhileInUse(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 2))
	f.gone()
	for _, c := range []struct {
		name       string
		start, end func()
	}{
		{"search", func() { f.key('f', platform.Ctrl) }, f.a.closeFind},
		{"page field", func() { f.a.startPageEdit(image.Point{}) }, func() { f.a.endPageEdit(false) }},
		{"zoom menu", f.a.openZoomMenu, f.a.menu.Close},
	} {
		c.start()
		f.settle(dockIdle + dockInTime)
		if f.hide() != 0 {
			t.Errorf("the dock faded during the %s: %v", c.name, f.hide())
		}
		c.end()
		f.settle(dockOutTime)
		if f.hide() != 1 {
			t.Errorf("the dock stayed after the %s: %v", c.name, f.hide())
		}
	}
	// The application menu's button is in the dock only without the bar.
	f.a.decorated = true
	f.a.openAppMenu()
	f.settle(dockInTime)
	if f.hide() != 0 {
		t.Errorf("the dock faded while its menu was open: %v", f.hide())
	}
}

func TestDockSetsOneTimerAtATime(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 2))
	f.a.Handle(platform.FrameEvent{})
	f.timers = nil
	for range 3 {
		f.away(winH / 3)
		f.a.Handle(platform.FrameEvent{})
	}
	if len(f.timers) != 0 {
		t.Fatalf("%d timers set while one was", len(f.timers))
	}
	f.now = f.a.dock.wake
	f.a.Handle(platform.FrameEvent{})
	if len(f.timers) != 1 {
		t.Fatalf("%d timers set for the next change", len(f.timers))
	}
	f.timers[0]()
	if !f.a.dockDirty.Load() {
		t.Error("the timer did not ask for the dock to be redrawn")
	}
}
