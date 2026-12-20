package app

import (
	"image"
	"math"
	"time"
)

// The dock fades away while the pages are read, as the floating controls of
// other viewers and players do. Any move of the pointer brings it back
// translucent, for a moment, and the pointer on it or near it wholly. It
// shows wholly, too, for a moment after a document opens, so that it is
// found, and for as long as it is in use: with no document, during a search
// or while a page number is typed, and while a menu of its own is open.
const (
	// dockFaint is how much the dock fades while the pointer moves away from
	// it.
	dockFaint = 0.4
	// dockIdle is how long the dock stays after the pointer last moved, and
	// dockLinger how long it stays whole after the pointer leaves it.
	dockIdle   = 1500 * time.Millisecond
	dockLinger = 900 * time.Millisecond
	// dockPeek is how long it shows when a document opens.
	dockPeek = 2 * time.Second
	// dockInTime and dockOutTime are how long it takes to fade in wholly and
	// out wholly.
	dockInTime  = 120 * time.Millisecond
	dockOutTime = 300 * time.Millisecond
	// dockTick is the time between the steps of a fade.
	dockTick = 16 * time.Millisecond
)

// dockState is how far the dock has faded, and where it is going.
type dockState struct {
	near   bool      // the pointer is within the dock's reach
	until  time.Time // it shows wholly until then, though not needed
	moved  time.Time // it shows faintly until then, since the pointer moved
	target float64   // the fade it is going to: 0, dockFaint or 1
	from   float64   // the fade when it set out
	start  time.Time // when it set out
	at     float64   // the fade now
	wake   time.Time // when the timer set for the next change fires
}

// dockPinned reports whether the dock is in use, and so stays.
func (a *App) dockPinned() bool {
	switch {
	case a.current() == nil, a.findBar.Open, a.toolbar.EditingPage:
		return true
	case a.menu.Open && a.menuKind == menuZoom:
		return true
	case a.menu.Open && a.menuKind == menuApp && a.noBar():
		return true // its button is in the dock
	}
	return false
}

// dockTarget returns the fade the dock should have at now, and when that
// changes next by itself, or the zero time.
func (a *App) dockTarget(now time.Time) (float64, time.Time) {
	s := &a.dock
	switch {
	case a.dockPinned(), s.near:
		return 0, time.Time{}
	case now.Before(s.until):
		return 0, s.until
	case now.Before(s.moved):
		return dockFaint, s.moved
	}
	return 1, time.Time{}
}

// stepDock moves the dock's fade toward what it should be, sets the
// toolbar's for it, and keeps a timer set for its next change. It reports
// whether the fade changed.
func (a *App) stepDock() bool {
	s := &a.dock
	now := a.opts.Now()
	target, next := a.dockTarget(now)
	if target != s.target {
		s.target, s.from, s.start = target, s.at, now
	}
	at := target
	if dist := target - s.from; dist != 0 {
		// The fade takes the part of its time that its distance is of the
		// whole way, eased to slow at its end.
		span := dockOutTime
		if dist < 0 {
			span = dockInTime
		}
		full := time.Duration(float64(span) * math.Abs(dist))
		if f := float64(now.Sub(s.start)) / float64(full); f < 1 {
			at = s.from + dist*(1-(1-f)*(1-f)*(1-f))
		}
	}
	if at != target {
		next = now.Add(dockTick)
	}
	// One timer is set at a time: the one set fires first, and its frame
	// sets the next.
	if !next.IsZero() && !s.wake.After(now) {
		s.wake = next
		a.opts.AfterFunc(next.Sub(now), a.redrawDock)
	}
	moved := at != s.at
	s.at = at
	a.toolbar.DockHide = at
	return moved
}

// redrawDock asks for a frame that redraws the dock. It may be called from
// any goroutine.
func (a *App) redrawDock() {
	a.dockDirty.Store(true)
	a.win.Invalidate()
}

// dockPointer follows the pointer at p, or out of the window when in is
// false: a move shows the dock faintly, and wholly near it.
func (a *App) dockPointer(p image.Point, in bool) {
	s := &a.dock
	now := a.opts.Now()
	was, _ := a.dockTarget(now)
	near := in && p.In(a.toolbar.RevealRect())
	if near != s.near {
		s.near = near
		if !near && in {
			s.until = now.Add(dockLinger)
		}
	}
	if in {
		s.moved = now.Add(dockIdle)
	} else {
		s.moved = time.Time{}
	}
	if is, _ := a.dockTarget(now); is != was {
		a.invalidateIn(a.toolbar.DockArea())
	}
}

// lingerDock shows the dock wholly for at least d.
func (a *App) lingerDock(d time.Duration) {
	if until := a.opts.Now().Add(d); until.After(a.dock.until) {
		a.dock.until = until
	}
}
