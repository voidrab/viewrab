package widget

import (
	"image"
	"image/color"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// MessageKind selects the colour of a message.
type MessageKind int

// Message kinds.
const (
	MessageInfo MessageKind = iota
	MessageOK
	MessageWarn
	MessageBad
)

// Toast geometry, in pixels.
const (
	toastHeight = 36
	toastPad    = 16
	toastDot    = 7
	toastGap    = 14 // above the dock
)

// Toast is a short message floating above the dock, such as the outcome of a
// check, with a dot in the colour of its kind.
type Toast struct {
	Palette theme.Palette
	Face    *text.Face
	// Message is the text shown, or "" for none, in the colour of Kind's dot.
	Message string
	Kind    MessageKind
}

// NewToast returns an empty toast using palette and face.
func NewToast(palette theme.Palette, face *text.Face) *Toast {
	return &Toast{Palette: palette, Face: face}
}

// colour returns the colour of a message of kind k.
func (t *Toast) colour(k MessageKind) color.NRGBA {
	switch k {
	case MessageOK:
		return t.Palette.OK
	case MessageWarn:
		return t.Palette.Warn
	case MessageBad:
		return t.Palette.Bad
	}
	return t.Palette.Accent
}

// Rect returns where the toast goes above dock, in a window of the given
// width, shortened to fit it.
func (t *Toast) Rect(dock image.Rectangle, width int) image.Rectangle {
	if t.Message == "" {
		return image.Rectangle{}
	}
	w := min(2*toastPad+toastDot+10+t.Face.Width(t.Message), width-2*hudMargin)
	cx := (dock.Min.X + dock.Max.X) / 2
	x := min(max(cx-w/2, hudMargin), width-hudMargin-w)
	y := dock.Min.Y - toastGap - toastHeight
	return image.Rect(x, y, x+w, y+toastHeight)
}

// Draw paints the toast above dock, if there is a message.
func (t *Toast) Draw(c *paint.Canvas, dock image.Rectangle, width int) {
	r := t.Rect(dock, width)
	if r.Empty() {
		return
	}
	p := t.Palette
	Glass(c, r, toastHeight/2, p)
	cy := r.Min.Y + r.Dy()/2
	dot := image.Rect(r.Min.X+toastPad, cy-toastDot/2, r.Min.X+toastPad+toastDot, cy-toastDot/2+toastDot)
	c.FillRound(dot, toastDot, t.colour(t.Kind))
	x := dot.Max.X + 10
	t.Face.Draw(c, x, cy-t.Face.Height()/2, t.Face.Fit(t.Message, r.Max.X-toastPad-x), p.Text)
}
