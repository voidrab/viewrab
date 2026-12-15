package win32

import (
	"image"
	"image/color"
	"testing"
)

func TestPagesArePlacedOnThePaper(t *testing.T) {
	// A4 at 300 dpi, with margins of 50 dots the printer cannot reach.
	a4 := paper{sheet: image.Pt(2480, 3508), printable: image.Rect(50, 50, 2430, 3458), dpi: image.Pt(300, 300)}
	for _, tc := range []struct {
		name   string
		w, h   float64
		want   image.Rectangle
		turned bool
	}{
		{"the sheet's size", 595.2, 841.92, image.Rect(-50, -50, 2430, 3458), false},
		{"smaller", 72, 144, image.Rect(1040, 1404, 1340, 2004), false},
		{"landscape", 144, 72, image.Rect(1040, 1404, 1340, 2004), true},
		{"square", 72, 72, image.Rect(1040, 1554, 1340, 1854), false},
		{"twice as large", 1190.4, 1683.84, image.Rect(0, 20, 2380, 3387), false},
	} {
		if r, turned := a4.place(tc.w, tc.h); r != tc.want || turned != tc.turned {
			t.Errorf("%s: %v turned %v, want %v %v", tc.name, r, turned, tc.want, tc.turned)
		}
	}
}

func TestQuarterTurn(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	img.SetRGBA(0, 0, red)
	img.SetRGBA(1, 0, blue)
	got := quarterTurn(img)
	if got.Rect != image.Rect(0, 0, 1, 2) || got.RGBAAt(0, 0) != red || got.RGBAAt(0, 1) != blue {
		t.Errorf("turned: %v %v", got.Rect, got.Pix)
	}
	// What was at the top is at the right.
	img = image.NewRGBA(image.Rect(0, 0, 1, 2))
	img.SetRGBA(0, 0, red)
	if got := quarterTurn(img); got.RGBAAt(1, 0) != red {
		t.Errorf("the top did not turn to the right: %v", got.Pix)
	}
}

func TestPrintRange(t *testing.T) {
	for _, tc := range [][5]int{{1, 5, 5, 0, 5}, {2, 3, 5, 1, 3}, {3, 2, 5, 1, 3}, {0, 9, 5, 0, 5}} {
		if f, l := printRange(tc[0], tc[1], tc[2]); f != tc[3] || l != tc[4] {
			t.Errorf("printRange(%v) = %d, %d", tc[:3], f, l)
		}
	}
}
