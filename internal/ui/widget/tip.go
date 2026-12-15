package widget

import (
	"image"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// Tip geometry, in pixels.
const (
	tipHeight = 30
	tipPad    = 12 // left and right of the label
	tipRadius = 10
	tipMargin = 4 // the least room between a tip and the edges it stays inside
)

// DrawTip draws a small sheet with label on c, its right end at right and
// centred on the height cy, moved as far as it takes to stay inside limit. It
// returns where the tip is.
func DrawTip(c *paint.Canvas, p theme.Palette, face *text.Face, label string, right, cy int, limit image.Rectangle) image.Rectangle {
	y := max(min(cy-tipHeight/2, limit.Max.Y-tipMargin-tipHeight), limit.Min.Y+tipMargin)
	x := max(right-face.Width(label)-2*tipPad, limit.Min.X+tipMargin)
	r := image.Rect(x, y, x+face.Width(label)+2*tipPad, y+tipHeight)
	Sheet(c, r, tipRadius, p)
	face.Draw(c, r.Min.X+tipPad, r.Min.Y+(tipHeight-face.Height())/2, label, p.Text)
	return r
}
