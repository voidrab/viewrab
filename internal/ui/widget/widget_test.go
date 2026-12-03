package widget

import (
	"image/color"
	"strings"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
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
