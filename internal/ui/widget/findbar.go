package widget

import (
	"fmt"
	"image"

	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// FindAction says what the user asked of a FindBar.
type FindAction int

// Find bar actions.
const (
	FindNone   FindAction = iota
	FindEdited            // the text changed: search for it again
	FindNext              // go to the next match
	FindPrev              // go to the previous match
	FindClose             // close the search
	FindOpen              // the field was clicked while closed: start a search
)

// Find field geometry, in pixels.
const (
	findPad    = 12
	findButton = 32
)

// findPart is what the pointer is over in a FindBar.
type findPart int

const (
	partNone findPart = iota
	partText
	partPrev
	partNext
	partClose
)

// FindBar is the find field, which takes the dock's place of the page and
// zoom controls during a search: the query, the count of matches, buttons to
// step through them and one to end the search.
type FindBar struct {
	Palette theme.Palette
	Face    *text.Face

	// Field is the query being edited.
	Field
	// Open is set while a search is going on, and the field has the keys.
	Open bool
	// Current is the match shown, counting from 1, out of Total. Searching
	// says the search is still going.
	Current, Total int
	Searching      bool

	hover, press findPart
}

// NewFindBar returns an empty find bar using palette and face.
func NewFindBar(palette theme.Palette, face *text.Face) *FindBar {
	return &FindBar{Palette: palette, Face: face}
}

// stepping reports whether the step buttons show: during a search that found
// something.
func (b *FindBar) stepping() bool { return b.Open && len(b.Text) > 0 && b.Total > 0 }

// button returns where a button lies in the field at r: from the right, close,
// then next and previous while stepping.
func (b *FindBar) button(r image.Rectangle, p findPart) image.Rectangle {
	n := int(partClose - p) // buttons to the right of it
	x1 := r.Max.X - n*findButton
	y := r.Min.Y + (r.Dy()-findButton)/2
	return image.Rect(x1-findButton, y, x1, y+findButton)
}

// NextRect returns where the next-match button is in the field at r, for a
// caller that points at it. It shows only while there are matches to step
// through.
func (b *FindBar) NextRect(r image.Rectangle) image.Rectangle { return b.button(r, partNext) }

// countText is the result count shown in the field.
func (b *FindBar) countText() string {
	switch {
	case !b.Open || len(b.Text) == 0:
		return ""
	case b.Total > 0:
		return fmt.Sprintf("%d of %d", b.Current, b.Total)
	case b.Searching:
		return "…"
	}
	return "No matches"
}

// countRight returns where the count ends: left of the buttons.
func (b *FindBar) countRight(r image.Rectangle) int {
	left := partClose
	if b.stepping() {
		left = partPrev
	}
	return b.button(r, left).Min.X - 6
}

// textArea returns where the query is drawn within the field at r: left of the
// count and the buttons.
func (b *FindBar) textArea(r image.Rectangle) image.Rectangle {
	left := r.Min.X + findPad
	right := b.countRight(r)
	if count := b.countText(); count != "" {
		right -= b.Face.Width(count) + 10
	}
	return image.Rect(left, r.Min.Y+4, max(right, left), r.Max.Y-4)
}

// partAt returns what is at p in the field at r.
func (b *FindBar) partAt(r image.Rectangle, p image.Point) findPart {
	if !p.In(r) {
		return partNone
	}
	parts := []findPart{partClose}
	if b.stepping() {
		parts = append(parts, partPrev, partNext)
	}
	for _, part := range parts {
		if p.In(b.button(r, part)) {
			return part
		}
	}
	return partText
}

// Draw paints the field into r.
func (b *FindBar) Draw(c *paint.Canvas, r image.Rectangle) {
	if r.Empty() {
		return
	}
	p := b.Palette
	ta := b.textArea(r)
	ty := r.Min.Y + (r.Dy()-b.Face.Height())/2
	if len(b.Text) == 0 {
		b.Face.Draw(c, ta.Min.X, ty, b.Face.Fit("Search…", ta.Dx()), p.Faint)
		if b.Open {
			c.Fill(image.Rect(ta.Min.X, ty, ta.Min.X+1, ty+b.Face.Height()), p.Accent)
		}
	} else {
		b.Field.Draw(c, ta, b.Face, p, p.Text, b.Open)
	}

	if count := b.countText(); count != "" {
		col := p.Accent
		if b.Total == 0 && !b.Searching {
			col = p.Bad
		}
		b.Face.Draw(c, b.countRight(r)-b.Face.Width(count), ty, count, col)
	}
	parts := map[findPart]icon.Icon{partClose: icon.Close}
	if b.stepping() {
		parts[partPrev], parts[partNext] = icon.Up, icon.Down
	}
	for part, ic := range parts {
		br := b.button(r, part)
		fg := p.Muted
		if b.hover == part {
			c.FillRound(br, findButton/2, p.Hover)
			fg = p.Text
		}
		drawIcon(c, br, ic, fg, 16)
	}
}

// HandleKey applies a key press to the field and says what it asks for.
func (b *FindBar) HandleKey(ev platform.KeyEvent) FindAction {
	if !ev.Down {
		return FindNone
	}
	switch ev.Key {
	case platform.KeyEscape:
		return FindClose
	case platform.KeyEnter:
		if ev.Mods&platform.Shift != 0 {
			return FindPrev
		}
		return FindNext
	}
	if b.Key(ev) {
		return FindEdited
	}
	return FindNone
}

// Paste inserts s at the caret, with each run of white space replaced by one
// space and none at either end.
func (b *FindBar) Paste(s string) FindAction {
	if b.Insert(squash(s)) {
		return FindEdited
	}
	return FindNone
}

// HandlePointer applies a pointer event, in the same coordinates as r, the
// field's rectangle. over reports whether the event was on the field, or
// belongs to a press that began there, which then takes it; the action is what
// the user asked for.
func (b *FindBar) HandlePointer(ev platform.PointerEvent, r image.Rectangle) (act FindAction, over bool) {
	p := image.Pt(int(ev.X), int(ev.Y))
	part := b.partAt(r, p)
	switch ev.Kind {
	case platform.Move, platform.Enter:
		b.hover = part
	case platform.Leave:
		b.hover = partNone
	case platform.Press:
		if ev.Button != platform.Left || part == partNone {
			return FindNone, part != partNone
		}
		b.press = part
		if !b.Open {
			return FindOpen, true
		}
		if part == partText {
			b.CaretAt(b.Face, b.textArea(r), p.X)
		}
	case platform.Release:
		pressed := b.press
		b.press = partNone
		if ev.Button == platform.Left && pressed != partNone && pressed == part {
			switch part {
			case partPrev:
				return FindPrev, true
			case partNext:
				return FindNext, true
			case partClose:
				return FindClose, true
			}
		}
		return FindNone, part != partNone || pressed != partNone
	}
	return FindNone, part != partNone || b.press != partNone
}
