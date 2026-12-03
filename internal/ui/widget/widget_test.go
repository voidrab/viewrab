package widget

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

var palette = theme.Light()

func ptr(kind platform.PointerKind, button platform.Button, x, y int) platform.PointerEvent {
	return platform.PointerEvent{Kind: kind, Button: button, X: float64(x), Y: float64(y)}
}

// xs returns a string of n x's.
func xs(n int) string { return strings.Repeat("x", n) }

func pixel(c *paint.Canvas, x, y int) color.RGBA { return c.Img.RGBAAt(x, y) }

func nrgba(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }

// inkTolerance is how far a pixel's channels may be from a colour for it to
// count as ink in that colour: well under the distance between any two of a
// palette's text colours.
const inkTolerance = 32

// near reports whether p is within inkTolerance of q in every channel.
func near(p, q color.RGBA) bool {
	d := func(a, b uint8) int { return abs(int(a) - int(b)) }
	return d(p.R, q.R) <= inkTolerance && d(p.G, q.G) <= inkTolerance && d(p.B, q.B) <= inkTolerance && p.A == q.A
}

// plain reports whether p is one of the plain surfaces widgets draw on, and
// so not ink: nothing at all, or the fill of a floating surface or an edge.
func plain(p color.RGBA) bool {
	if p.A == 0 {
		return true
	}
	for _, s := range []color.NRGBA{palette.Glass, palette.Sheet, palette.Edge, palette.Border, palette.Card} {
		if p == blendOver(s) {
			return true
		}
	}
	return false
}

// blendOver returns col painted over a blank canvas, as the canvas stores it.
func blendOver(col color.NRGBA) color.RGBA {
	c := paint.New(1, 1)
	c.Fill(image.Rect(0, 0, 1, 1), col)
	return c.Img.RGBAAt(0, 0)
}

// inkIn returns the rectangle of pixels in rect that match col within
// inkTolerance in each channel. Plain surfaces are ignored.
func inkIn(c *paint.Canvas, rect image.Rectangle, col color.NRGBA) image.Rectangle {
	var out image.Rectangle
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			p := c.Img.RGBAAt(x, y)
			if !plain(p) && near(p, nrgba(col)) {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out
}

// anyInk returns the rectangle of pixels in rect that are not a plain
// surface, including partly covered glyph edges.
func anyInk(c *paint.Canvas, rect image.Rectangle) image.Rectangle {
	var out image.Rectangle
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if !plain(c.Img.RGBAAt(x, y)) {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out
}

// newFaces returns the faces the cards are set in, at the app's sizes.
func newFaces(t *testing.T) Faces {
	t.Helper()
	var f Faces
	var err error
	for _, x := range []struct {
		to   **text.Face
		size float64
		bold bool
	}{
		{&f.Text, theme.FontSize, false}, {&f.Small, theme.SmallFontSize, false}, {&f.Bold, theme.FontSize, true},
		{&f.Title, theme.TitleSize, true}, {&f.Hero, theme.HeroSize, true},
	} {
		if *x.to, err = text.Sans().Face(x.size, x.bold); err != nil {
			t.Fatal(err)
		}
	}
	if f.Mono, err = text.Mono().Face(theme.MonoSize, false); err != nil {
		t.Fatal(err)
	}
	return f
}
