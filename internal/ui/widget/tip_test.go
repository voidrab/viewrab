package widget

import (
	"image"
	"testing"

	"viewrab/internal/ui/paint"
)

func TestTipStaysInsideItsLimits(t *testing.T) {
	f := newFaces(t).Small
	limit := image.Rect(0, 50, 300, 250)
	for _, tc := range []struct {
		name      string
		right, cy int
		at        func(r image.Rectangle) bool
	}{
		{"in the middle", 280, 150, func(r image.Rectangle) bool { return r.Max.X == 280 && r.Min.Y+r.Max.Y == 300 }},
		{"at the top", 280, 50, func(r image.Rectangle) bool { return r.Min.Y == 54 }},
		{"at the bottom", 280, 250, func(r image.Rectangle) bool { return r.Max.Y == 246 }},
		{"at the left", 10, 150, func(r image.Rectangle) bool { return r.Min.X == 4 }},
	} {
		c := paint.New(300, 300)
		r := DrawTip(c, palette, f, "Page 3 of 12", tc.right, tc.cy, limit)
		if !tc.at(r) || !r.In(limit) {
			t.Errorf("%s: at %v", tc.name, r)
		}
		if anyInk(c, r).Empty() {
			t.Errorf("%s: nothing drawn", tc.name)
		}
	}
}
