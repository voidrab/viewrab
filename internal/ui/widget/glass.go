package widget

import (
	"image"
	"image/color"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/theme"
)

// The shadows under glass, ring by ring outwards: a soft one that falls a
// little below the surface, deeper on the dark backdrop.
var (
	glassShadowDark  = shadowRings(18, 56)
	glassShadowLight = shadowRings(18, 9)
)

// CardRadius rounds the corners of the floating cards.
const CardRadius = 22

// glassDrop is how far the shadow under glass falls.
const glassDrop = 7

// shadowRings returns n rings fading out from opacity top.
func shadowRings(n int, top float64) []uint8 {
	rings := make([]uint8, n)
	for i := range rings {
		f := 1 - float64(i)/float64(n)
		rings[i] = uint8(top*f*f + 0.5)
	}
	return rings
}

// Glass paints a floating surface into r: its shadow, its translucent fill and
// the hairline around it, with corners rounded to radius.
func Glass(c *paint.Canvas, r image.Rectangle, radius int, p theme.Palette) {
	surface(c, r, radius, p, p.Glass)
}

// Sheet paints a floating card into r, like Glass but opaque.
func Sheet(c *paint.Canvas, r image.Rectangle, radius int, p theme.Palette) {
	surface(c, r, radius, p, p.Sheet)
}

// surface paints a floating surface filled with fill.
func surface(c *paint.Canvas, r image.Rectangle, radius int, p theme.Palette, fill color.NRGBA) {
	rings := glassShadowLight
	if p.Dark {
		rings = glassShadowDark
	}
	c.Shadow(r, radius, glassDrop, rings)
	c.FillRound(r, radius, fill)
	c.StrokeRound(r, radius, 1, p.Edge)
}
