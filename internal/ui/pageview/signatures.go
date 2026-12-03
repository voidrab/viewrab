package pageview

import (
	"image"
	"image/color"
	"math"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/paint"
)

// SignatureMark is a signature field shown on a page, which the view outlines,
// washes when the pointer is over it, and reports when it is clicked.
type SignatureMark struct {
	// ID is what Options.OpenSignature is called with.
	ID int
	// Page is the zero-based page, and Box the field's area on it, like
	// gopdfrab.SignatureWidget's. A mark off the document's pages is not
	// shown.
	Page int
	Box  gopdfrab.Rect
	// Color is the colour of the mark, which says what the signature's status
	// is.
	Color color.NRGBA
}

// sigState is the view's signature marks and the pointer's dealings with them.
type sigState struct {
	marks   []SignatureMark
	hovered int // the index of the mark under the pointer, or -1
	pressed int // the mark a left press began on, or -1
	flashed int // the mark RevealSignature showed, until the pointer moves, or -1
	active  int // the ID of the mark kept lit, such as the one whose details show, or -1
}

// Mark geometry and opacity.
const (
	markOutline = 1.0 // the width of a mark at rest, in pixels
	markHover   = 2.0 // and under the pointer
	markRest    = 0x70
	markWash    = 0x2c
	markRadius  = 3
	markHalo    = 6    // the width of the glow round a lit mark
	markGlow    = 0x40 // its opacity next to the mark

	revealMargin = 24 // pixels of the viewport edge a revealed mark leaves above it
)

// SetSignatures replaces the view's signature marks.
func (v *View) SetSignatures(marks []SignatureMark) {
	s := &v.sigs
	s.marks = nil
	for _, m := range marks {
		if m.Page >= 0 && m.Page < len(v.pages) {
			s.marks = append(s.marks, m)
		}
	}
	s.hovered, s.pressed, s.flashed, s.active = -1, -1, -1, -1
}

// SetActiveSignature keeps the marks with id lit, as if under the pointer,
// or none if id is negative.
func (v *View) SetActiveSignature(id int) { v.sigs.active = id }

// OverSignature reports whether the pointer is over a signature mark.
func (v *View) OverSignature() bool { return v.sigs.hovered >= 0 }

// signatureAt returns the index of the mark under viewport point p, or -1.
// Later marks lie over earlier ones.
func (v *View) signatureAt(p image.Point) int {
	if len(v.sigs.marks) == 0 {
		return -1
	}
	pg, ok := v.pageAt(p)
	if !ok || v.barAt(p) != noAxis {
		return -1
	}
	x, y := v.toPage(pg, p)
	for i := len(v.sigs.marks) - 1; i >= 0; i-- {
		m := v.sigs.marks[i]
		if m.Page == pg && x >= m.Box.X0 && x <= m.Box.X1 && y >= m.Box.Y0 && y <= m.Box.Y1 {
			return i
		}
	}
	return -1
}

// hoverSignature makes the mark under p, while active, the hovered one, and
// reports whether that changed anything drawn.
func (v *View) hoverSignature(p image.Point, active bool) bool {
	s := &v.sigs
	h := -1
	if active {
		h = v.signatureAt(p)
	}
	changed := h != s.hovered || s.flashed >= 0
	s.hovered, s.flashed = h, -1
	return changed
}

// pressSignature notes a left press at p on a mark, and reports whether there
// was one: then the press does not select text.
func (v *View) pressSignature(p image.Point) bool {
	v.sigs.pressed = v.signatureAt(p)
	return v.sigs.pressed >= 0
}

// releaseSignature ends a press on a mark: released over the same mark, it
// opens it. It reports whether a press on a mark ended.
func (v *View) releaseSignature(p image.Point) bool {
	s := &v.sigs
	pressed := s.pressed
	s.pressed = -1
	if pressed < 0 {
		return false
	}
	if v.signatureAt(p) == pressed && v.opts.OpenSignature != nil {
		v.opts.OpenSignature(s.marks[pressed].ID)
	}
	return true
}

// RevealSignature scrolls so that the mark with id shows, a little below the
// top of the view, and highlights it until the pointer next moves over the
// view. It reports whether the view has such a mark.
func (v *View) RevealSignature(id int) bool {
	for i, m := range v.sigs.marks {
		if m.ID != id {
			continue
		}
		v.scrollTo(m.Page, m.Box.Y0, revealMargin)
		v.sigs.flashed = i
		return true
	}
	return false
}

// markRect returns where box of page i is on c, for a view whose top-left
// corner is at origin.
func (v *View) markRect(origin image.Point, i int, b gopdfrab.Rect) image.Rectangle {
	vr := v.lay.ViewRect(i).Add(origin)
	sx, sy := v.scaleOf(i)
	return image.Rect(
		vr.Min.X+int(math.Floor(b.X0*sx)), vr.Min.Y+int(math.Floor(b.Y0*sy)),
		vr.Min.X+int(math.Ceil(b.X1*sx)), vr.Min.Y+int(math.Ceil(b.Y1*sy)),
	)
}

// drawSignatures outlines the marks of page i on c: faintly at rest, and
// washed with a stronger outline under the pointer or when revealed.
func (v *View) drawSignatures(c *paint.Canvas, origin image.Point, i int) {
	s := &v.sigs
	for k, m := range s.marks {
		if m.Page != i {
			continue
		}
		r := v.markRect(origin, i, m.Box)
		col := m.Color
		if k == s.hovered || k == s.flashed || m.ID == s.active && s.active >= 0 {
			for j := markHalo; j >= 1; j-- {
				glow := col
				f := float64(markHalo-j+1) / markHalo
				glow.A = uint8(markGlow * f * f)
				c.StrokeRound(r.Inset(-j), markRadius+j, 1, glow)
			}
			wash := col
			wash.A = markWash
			c.FillRound(r, markRadius, wash)
			c.StrokeRound(r, markRadius, markHover, col)
			continue
		}
		col.A = markRest
		c.StrokeRound(r, markRadius, markOutline, col)
	}
}

// SignatureRect returns where the first mark with id is in the viewport, and
// false when the view has no such mark. Like Toolbar.ButtonRect, it lets a
// caller find a mark to point at.
func (v *View) SignatureRect(id int) (image.Rectangle, bool) {
	for _, m := range v.sigs.marks {
		if m.ID == id {
			return v.markRect(image.Point{}, m.Page, m.Box), true
		}
	}
	return image.Rectangle{}, false
}
