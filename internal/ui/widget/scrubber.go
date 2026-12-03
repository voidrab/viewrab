package widget

import (
	"fmt"
	"image"
	"image/color"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// Scrubber geometry, in pixels.
const (
	scrubWidth   = 42
	scrubPad     = 12 // above the first tick and below the last
	scrubSlotMax = 22 // the most room a tick takes
	scrubSlotMin = 5  // the least: below it, ticks stand for several pages
	scrubTick    = 10 // a tick at rest
	scrubCurrent = 20 // the tick of the page shown
	scrubDot     = 5  // the mark of a page with something to see
	scrubTip     = 30 // the height of the tooltip
)

// Scrubber is the column of ticks at the right of the window, one for each
// page, or for each run of pages in a long document: the page shown is the
// long tick, and pages with something to look at, such as PDF/A issues or a
// signature, have a dot beside theirs. A click on a tick goes to its page, and
// a drag along the column scrubs through the document. The tick under the
// pointer says what it stands for. Its coordinates are the window's.
type Scrubber struct {
	Palette theme.Palette
	Face    *text.Face

	// Pages is how many pages there are and Page the one shown, counting
	// from zero.
	Pages, Page int
	// Marks colours the dot of the pages that have one, by page.
	Marks map[int]color.NRGBA
	// Note, if set, says what is on a page, such as "3 issues", for the
	// tooltip.
	Note func(page int) string

	r      image.Rectangle // where the column is
	slots  int             // how many ticks
	hover  int             // the tick under the pointer, or -1
	drag   bool            // a drag along the column is going on
	window image.Point     // the size of the window, which the tooltip stays in
}

// NewScrubber returns a scrubber using palette and face, for its tooltip.
func NewScrubber(palette theme.Palette, face *text.Face) *Scrubber {
	return &Scrubber{Palette: palette, Face: face, hover: -1}
}

// Layout places the column with its right edge at right, centred between
// top and bottom, as tall as the pages need and at most that tall.
func (s *Scrubber) Layout(right, top, bottom int, window image.Point) {
	s.window = window
	room := bottom - top - 2*scrubPad
	if s.Pages <= 0 || room < scrubSlotMin {
		s.r, s.slots = image.Rectangle{}, 0
		return
	}
	s.slots = min(s.Pages, room/scrubSlotMin)
	h := min(s.slots*scrubSlotMax, room) + 2*scrubPad
	y := top + (bottom-top-h)/2
	s.r = image.Rect(right-scrubWidth, y, right, y+h)
	s.hover = min(s.hover, s.slots-1)
}

// Rect returns where the column is, or an empty rectangle when it is not
// shown.
func (s *Scrubber) Rect() image.Rectangle { return s.r }

// slot returns the vertical extent of tick i.
func (s *Scrubber) slot(i int) (y0, y1 int) {
	room := s.r.Dy() - 2*scrubPad
	top := s.r.Min.Y + scrubPad
	return top + i*room/s.slots, top + (i+1)*room/s.slots
}

// pages returns the pages tick i stands for: [first, last).
func (s *Scrubber) pages(i int) (first, last int) {
	return i * s.Pages / s.slots, (i + 1) * s.Pages / s.slots
}

// slotOf returns the tick of page p.
func (s *Scrubber) slotOf(p int) int {
	for i := range s.slots {
		if _, last := s.pages(i); p < last {
			return i
		}
	}
	return s.slots - 1
}

// slotAt returns the tick at height y, clamped to the column.
func (s *Scrubber) slotAt(y int) int {
	room := s.r.Dy() - 2*scrubPad
	i := (y - s.r.Min.Y - scrubPad) * s.slots / max(room, 1)
	return min(max(i, 0), s.slots-1)
}

// mark returns the colour of tick i's dot: the worst of its pages', Bad over
// Warn over the rest, and whether it has one.
func (s *Scrubber) mark(i int) (color.NRGBA, bool) {
	first, last := s.pages(i)
	var col color.NRGBA
	found, rank := false, -1
	for p := first; p < last; p++ {
		c, ok := s.Marks[p]
		if !ok {
			continue
		}
		r := 0
		switch c {
		case s.Palette.Bad:
			r = 2
		case s.Palette.Warn:
			r = 1
		}
		if r > rank {
			col, found, rank = c, true, r
		}
	}
	return col, found
}

// Draw paints the column, and the tooltip of the tick under the pointer.
func (s *Scrubber) Draw(c *paint.Canvas) {
	if s.r.Empty() {
		return
	}
	p := s.Palette
	Sheet(c, s.r, scrubWidth/2, p)
	current := s.slotOf(s.Page)
	x1 := s.r.Max.X - 9
	for i := range s.slots {
		y0, y1 := s.slot(i)
		cy := (y0 + y1) / 2
		w, h, col := scrubTick, 2, p.Faint
		switch {
		case i == current:
			w, h, col = scrubCurrent, 3, p.Accent
		case i == s.hover:
			w, col = scrubCurrent-4, p.Text
		}
		if y1-y0 < 4 {
			h = 1 // ticks crowd: hairlines keep them apart
		}
		c.FillRound(image.Rect(x1-w, cy-h/2, x1, cy-h/2+h), 1, col)
		if mc, ok := s.mark(i); ok {
			dx := s.r.Min.X + 7
			c.FillRound(image.Rect(dx, cy-scrubDot/2, dx+scrubDot, cy-scrubDot/2+scrubDot), scrubDot, mc)
		}
	}
	if s.hover >= 0 {
		s.drawTip(c, s.hover)
	}
}

// tip returns the tooltip's text for tick i.
func (s *Scrubber) tip(i int) string {
	first, last := s.pages(i)
	label := fmt.Sprintf("Page %d", first+1)
	if last-first > 1 {
		label = fmt.Sprintf("Pages %d–%d", first+1, last)
	}
	if s.Note != nil {
		for p := first; p < last; p++ {
			if n := s.Note(p); n != "" {
				if last-first > 1 {
					n = fmt.Sprintf("p %d: %s", p+1, n)
				}
				return label + " · " + n
			}
		}
	}
	return label
}

// drawTip draws the tooltip of tick i, left of the column.
func (s *Scrubber) drawTip(c *paint.Canvas, i int) {
	p := s.Palette
	label := s.tip(i)
	w := s.Face.Width(label) + 24
	y0, y1 := s.slot(i)
	cy := (y0 + y1) / 2
	r := image.Rect(s.r.Min.X-10-w, cy-scrubTip/2, s.r.Min.X-10, cy-scrubTip/2+scrubTip)
	if r.Min.X < 0 {
		r = r.Add(image.Pt(-r.Min.X, 0))
	}
	Sheet(c, r, 10, p)
	s.Face.Draw(c, r.Min.X+12, cy-s.Face.Height()/2, label, p.Text)
}

// Over reports whether p is on the column.
func (s *Scrubber) Over(p image.Point) bool { return p.In(s.r) }

// HandlePointer applies a pointer event, in window coordinates, and returns
// the page to go to, or -1. A press on the column goes to the page of the
// tick under it, and a drag from there goes to each page it passes.
func (s *Scrubber) HandlePointer(ev platform.PointerEvent) int {
	if s.slots == 0 {
		return -1
	}
	pt := image.Pt(int(ev.X), int(ev.Y))
	switch ev.Kind {
	case platform.Leave:
		if !s.drag {
			s.hover = -1
		}
	case platform.Move, platform.Enter:
		switch {
		case s.drag:
			s.hover = s.slotAt(pt.Y)
			first, _ := s.pages(s.hover)
			return first
		case pt.In(s.r):
			s.hover = s.slotAt(pt.Y)
		default:
			s.hover = -1
		}
	case platform.Press:
		if ev.Button == platform.Left && pt.In(s.r) {
			s.drag = true
			s.hover = s.slotAt(pt.Y)
			first, _ := s.pages(s.hover)
			return first
		}
	case platform.Release:
		s.drag = false
		if !pt.In(s.r) {
			s.hover = -1
		}
	}
	return -1
}

// TickRect returns where the tick of page p is, for a caller that points at
// it.
func (s *Scrubber) TickRect(p int) image.Rectangle {
	if s.slots == 0 {
		return image.Rectangle{}
	}
	y0, y1 := s.slot(s.slotOf(p))
	return image.Rect(s.r.Min.X, y0, s.r.Max.X, y1)
}
