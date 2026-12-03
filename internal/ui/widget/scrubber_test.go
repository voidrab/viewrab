package widget

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
)

func newScrubber(t *testing.T, pages int) *Scrubber {
	t.Helper()
	s := NewScrubber(palette, newFaces(t).Small)
	s.Pages = pages
	s.Layout(900, 80, 600, image.Pt(900, 700))
	return s
}

func TestScrubberLayout(t *testing.T) {
	// A few pages take a tick each, at most scrubSlotMax apart, centred
	// between top and bottom against the right edge.
	s := newScrubber(t, 5)
	r := s.Rect()
	if s.slots != 5 || r.Max.X != 900 || r.Dx() != scrubWidth || r.Dy() != 5*scrubSlotMax+2*scrubPad {
		t.Errorf("5 pages: %d ticks in %v", s.slots, r)
	}
	if abs(r.Min.Y-80-(600-r.Max.Y)) > 1 {
		t.Errorf("5 pages: %v is not centred between 80 and 600", r)
	}
	// Many pages fill the room, a tick standing for several pages once there
	// are more than fit.
	s = newScrubber(t, 2000)
	r = s.Rect()
	if r.Min.Y != 80 || r.Max.Y != 600 || s.slots >= 2000 || s.slots < 50 {
		t.Errorf("2000 pages: %d ticks in %v", s.slots, r)
	}
	if first, last := s.pages(0); first != 0 || last < 2 {
		t.Errorf("the first tick stands for pages %d–%d", first, last)
	}
	if _, last := s.pages(s.slots - 1); last != 2000 {
		t.Errorf("the last tick ends at page %d", last)
	}
	// Every page has a tick, in order.
	prev := 0
	for p := range 2000 {
		i := s.slotOf(p)
		if i < prev || i >= s.slots {
			t.Fatalf("page %d on tick %d, after %d", p, i, prev)
		}
		prev = i
	}
	// No pages, or no room, show nothing.
	s = newScrubber(t, 0)
	if !s.Rect().Empty() || !s.TickRect(0).Empty() {
		t.Error("a scrubber with no pages")
	}
	s = NewScrubber(palette, newFaces(t).Small)
	s.Pages = 3
	s.Layout(900, 80, 90, image.Pt(900, 700))
	if !s.Rect().Empty() {
		t.Error("a scrubber with no room")
	}
}

func TestScrubberGoesToThePagePointedAt(t *testing.T) {
	s := newScrubber(t, 10)
	press := func(kind platform.PointerKind, y int) int {
		x := s.Rect().Min.X + scrubWidth/2
		return s.HandlePointer(ptr(kind, platform.Left, x, y))
	}
	// A press on a tick goes to its page, and a drag goes to each page it
	// passes, beyond the column's ends too.
	tick := s.TickRect(6)
	if got := press(platform.Press, tick.Min.Y+tick.Dy()/2); got != 6 {
		t.Errorf("press on page 7's tick = %d", got)
	}
	if got := press(platform.Move, s.TickRect(2).Min.Y+2); got != 2 {
		t.Errorf("drag to page 3's tick = %d", got)
	}
	if got := press(platform.Move, 0); got != 0 {
		t.Errorf("drag above the column = %d", got)
	}
	if got := press(platform.Move, 700); got != 9 {
		t.Errorf("drag below the column = %d", got)
	}
	// After the release, moving only hovers.
	press(platform.Release, 700)
	if got := press(platform.Move, tick.Min.Y+2); got != -1 || s.hover != 6 {
		t.Errorf("a move after the release = %d, hover %d", got, s.hover)
	}
	// Leaving clears the hover; presses off the column, and of other
	// buttons, do nothing.
	s.HandlePointer(ptr(platform.Leave, platform.None, 0, 0))
	if s.hover != -1 {
		t.Error("the hover outlived the pointer")
	}
	if got := s.HandlePointer(ptr(platform.Press, platform.Left, 10, 300)); got != -1 {
		t.Errorf("a press off the column = %d", got)
	}
	x, y := mid(tick)
	if got := s.HandlePointer(ptr(platform.Press, platform.Right, x, y)); got != -1 {
		t.Errorf("a right press = %d", got)
	}
	if !s.Over(image.Pt(x, y)) || s.Over(image.Pt(10, 300)) {
		t.Error("Over disagrees with the column")
	}
}

func TestScrubberMarksAndTips(t *testing.T) {
	s := newScrubber(t, 10)
	s.Page = 4
	s.Marks = map[int]color.NRGBA{1: palette.OK, 7: palette.Bad}
	s.Note = func(p int) string {
		if p == 7 {
			return "3 issues"
		}
		return ""
	}
	c := paint.New(900, 700)
	s.Draw(c)
	// The page shown has the long tick, in the accent colour; marked pages
	// a dot in their colour.
	if inkIn(c, s.TickRect(4), palette.Accent).Empty() {
		t.Error("the page shown is not marked")
	}
	if inkIn(c, s.TickRect(7), palette.Bad).Empty() || inkIn(c, s.TickRect(1), palette.OK).Empty() {
		t.Error("the marked pages have no dots")
	}
	if !inkIn(c, s.TickRect(3), palette.Bad).Empty() {
		t.Error("an unmarked page has a dot")
	}
	// The tooltip names the page, and what is on it.
	if got := s.tip(7); got != "Page 8 · 3 issues" {
		t.Errorf("tip = %q", got)
	}
	if got := s.tip(2); got != "Page 3" {
		t.Errorf("tip = %q", got)
	}
	x, y := mid(s.TickRect(7))
	s.HandlePointer(ptr(platform.Move, platform.None, x, y))
	hovered := paint.New(900, 700)
	s.Draw(hovered)
	if left := image.Rect(0, y-10, s.Rect().Min.X, y+10); anyInk(hovered, left).Empty() {
		t.Error("no tooltip left of the column")
	}
	// A tick for several pages says which, and takes the worst mark.
	s = newScrubber(t, 3000)
	s.Marks = map[int]color.NRGBA{0: palette.OK, 1: palette.Warn, 2: palette.Bad}
	s.Note = func(p int) string {
		if p == 1 {
			return "signed"
		}
		return ""
	}
	if col, ok := s.mark(0); !ok || col != palette.Bad {
		t.Errorf("a shared tick's mark is %v", col)
	}
	if _, ok := s.mark(5); ok {
		t.Error("a tick of unmarked pages has a mark")
	}
	first, last := s.pages(0)
	if got := s.tip(0); !strings.HasPrefix(got, "Pages 1–") || !strings.Contains(got, "p 2: signed") || last-first < 2 {
		t.Errorf("a shared tick's tip = %q", got)
	}
}

func TestToast(t *testing.T) {
	tt := NewToast(palette, newFaces(t).Text)
	dock := image.Rect(400, 600, 600, 656)
	if !tt.Rect(dock, 1000).Empty() {
		t.Error("a toast with no message")
	}
	tt.Message, tt.Kind = "report.pdf: 3 issues", MessageBad
	r := tt.Rect(dock, 1000)
	if r.Max.Y != dock.Min.Y-toastGap || abs(r.Min.X+r.Max.X-dock.Min.X-dock.Max.X) > 1 {
		t.Errorf("toast at %v above %v", r, dock)
	}
	c := paint.New(1000, 700)
	tt.Draw(c, dock, 1000)
	if inkIn(c, r, palette.Bad).Empty() || inkIn(c, r, palette.Text).Empty() {
		t.Error("the toast has no dot in its kind's colour, or no text")
	}
	// A long message stays inside the window.
	tt.Message = strings.Repeat("long ", 100)
	if r := tt.Rect(dock, 1000); r.Min.X < hudMargin || r.Max.X > 1000-hudMargin {
		t.Errorf("a long toast at %v", r)
	}
	for k, want := range map[MessageKind]color.NRGBA{MessageInfo: palette.Accent, MessageOK: palette.OK, MessageWarn: palette.Warn} {
		if tt.colour(k) != want {
			t.Errorf("kind %d has colour %v", k, tt.colour(k))
		}
	}
}
