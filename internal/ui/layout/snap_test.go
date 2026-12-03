package layout

import (
	"image"
	"math"
	"testing"
)

// whole reports whether s is a whole number of steps of 1/steps.
func whole(s, steps float64) bool {
	n := s * steps
	return math.Abs(n-math.Round(n)) < 1e-9
}

// TestSnapFitModesRoundDown verifies that with snapping on, the fit modes
// lay pages out at a whole number of snap steps no larger than the fit, so
// that the pages still fit.
func TestSnapFitModesRoundDown(t *testing.T) {
	for _, mode := range []ZoomMode{ZoomFitWidth, ZoomFitPage} {
		for w := 150; w < 400; w += 7 {
			l := New([]Size{{100, 200}}, image.Pt(w, 300), 10, 10)
			l.SetMode(mode)
			free := l.Scale()
			l.SetSnap(72)
			if !whole(l.Scale(), 72) || l.Scale() > free || free-l.Scale() >= 1.0/72 {
				t.Errorf("mode %v, width %d: snapped %v from %v, want the largest step at most it", mode, w, l.Scale(), free)
			}
		}
	}
}

// TestSnapFixedZoomKeepsTheZoomAskedFor verifies that a fixed zoom lays out at
// the nearest snap step, that Zoom keeps the zoom asked for, and that zoom
// steps smaller than a snap step add up rather than being lost to rounding.
func TestSnapFixedZoomKeepsTheZoomAskedFor(t *testing.T) {
	l := sample()
	l.SetSnap(72)
	l.SetZoom(1.3)
	if l.Zoom() != 1.3 || l.Scale() != 94.0/72 {
		t.Errorf("zoom 1.3: Zoom %v Scale %v, want 1.3 and 94/72", l.Zoom(), l.Scale())
	}
	for range 100 {
		l.ZoomAt(l.Zoom()*1.001, image.Pt(0, 0))
	}
	if l.Scale() <= 94.0/72 {
		t.Errorf("a hundred zooms by 0.1%% left the scale at %v", l.Scale())
	}

	l.SetSnap(0)
	if l.Scale() != l.Zoom() {
		t.Errorf("without snapping Scale %v, want the zoom %v", l.Scale(), l.Zoom())
	}
	l.SetSnap(-1)
	if l.snap != 0 {
		t.Errorf("a negative snap left steps of %v", l.snap)
	}
}

// TestSnapStaysWithinTheLimits verifies that a snapped scale that would leave
// [MinScale, MaxScale] is not snapped.
func TestSnapStaysWithinTheLimits(t *testing.T) {
	l := sample()
	l.SetSnap(72)
	l.SetZoom(MinScale)
	if l.Scale() != MinScale {
		t.Errorf("Scale at the minimum zoom = %v, want %v", l.Scale(), MinScale)
	}
}

// TestZoomFollowsTheFitScale verifies that Zoom is the scale in a fit mode,
// and that switching to ZoomFixed keeps that scale.
func TestZoomFollowsTheFitScale(t *testing.T) {
	l := sample()
	l.SetZoom(3)
	l.SetMode(ZoomFitWidth)
	if l.Zoom() != l.Scale() {
		t.Errorf("fit width: Zoom %v, want the scale %v", l.Zoom(), l.Scale())
	}
	fit := l.Scale()
	l.SetMode(ZoomFixed)
	if l.Zoom() != fit || l.Scale() != fit {
		t.Errorf("fixed from fit width: Zoom %v Scale %v, want %v", l.Zoom(), l.Scale(), fit)
	}
}
