package widget

import (
	"image"
	"strings"
	"testing"
	"time"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
)

// TestScrubberEdges verifies the scrubber at its limits: drawing and taking
// the pointer before it has pages, a page beyond the last, ticks too close
// for their usual height, a tooltip kept inside the window, and a pointer
// leaving it.
func TestScrubberEdges(t *testing.T) {
	s := NewScrubber(palette, newFaces(t).Small)
	c := paint.New(300, 300)
	s.Draw(c)
	if !anyInk(c, c.Bounds()).Empty() || s.HandlePointer(ptr(platform.Press, platform.Left, 5, 5)) != -1 {
		t.Error("a scrubber with no pages drew or took the pointer")
	}
	// Many pages in a short column: hairline ticks, the current one the
	// last when the page is past the end.
	s.Pages, s.Page = 500, 999
	s.Layout(60, 20, 120, image.Pt(60, 140))
	if got := s.slotOf(s.Page); got != s.slots-1 {
		t.Errorf("a page past the end is at tick %d of %d", got, s.slots)
	}
	// Hovering at the left edge of a narrow window keeps the tip inside it.
	r := s.Rect()
	x, y := mid(r)
	s.HandlePointer(ptr(platform.Move, platform.None, x, y))
	c = paint.New(60, 140)
	s.Draw(c)
	if anyInk(c, image.Rect(0, 0, 4, 140)).Empty() {
		t.Error("the tooltip was not kept inside the window")
	}
	// Moving off the column, or out of the window, ends the hover.
	for _, ev := range []platform.PointerEvent{ptr(platform.Move, platform.None, 2, y), ptr(platform.Leave, platform.None, 0, 0)} {
		s.HandlePointer(ptr(platform.Move, platform.None, x, y))
		s.HandlePointer(ev)
		if s.hover != -1 {
			t.Errorf("hover %d after %v", s.hover, ev.Kind)
		}
	}
}

// TestToastWithNoMessageDrawsNothing verifies that a toast with no message
// leaves the canvas as it is.
func TestToastWithNoMessageDrawsNothing(t *testing.T) {
	c := paint.New(400, 300)
	NewToast(palette, newFaces(t).Text).Draw(c, image.Rect(100, 200, 300, 250), 400)
	if !anyInk(c, c.Bounds()).Empty() {
		t.Error("a toast with no message drew")
	}
}

// TestFindBarDrawsNothingWithNoRoom verifies that the find field has
// nothing to draw into an empty rectangle.
func TestFindBarDrawsNothingWithNoRoom(t *testing.T) {
	c := paint.New(200, 100)
	newFind(t).Draw(c, image.Rectangle{})
	if !anyInk(c, c.Bounds()).Empty() {
		t.Error("the find field drew with no room")
	}
}

// TestMenuItemRect verifies that each item's rectangle is the row the
// pointer chooses it on.
func TestMenuItemRect(t *testing.T) {
	m := newMenu(t)
	m.Show(image.Rect(100, 10, 140, 40), image.Rect(0, 0, 800, 600))
	for i := range m.Items {
		r := m.ItemRect(i)
		if !r.In(m.Rect()) || m.itemAt(image.Pt(mid(r))) != i {
			t.Errorf("item %d at %v, which chooses %d", i, r, m.itemAt(image.Pt(mid(r))))
		}
	}
}

// TestPositionWrapsBelowTheChips verifies that an issue's "k of n" line goes
// below its page links when they leave no room for it beside them, for any
// number of links.
func TestPositionWrapsBelowTheChips(t *testing.T) {
	wrapped := false
	for n := 1; n <= MaxPageLinks; n++ {
		p := newPanel(t)
		pages := make([]int, n)
		for i := range pages {
			pages[i] = 101 + i
		}
		p.Result = &PanelResult{Label: "PDF/A-1b", Report: &pdfa.Report{Total: n, Issues: []pdfa.Issue{{Clause: "6.1", Description: "x", Count: n, Pages: pages}}}}
		clickItem(t, p, target{kind: toIssue})
		var pos, last item
		for _, it := range p.items() {
			switch {
			case strings.Contains(it.text, "click for next"):
				pos = it
			case it.style == styleChip:
				last = it
			}
		}
		if pos.r.Overlaps(last.r) || pos.r.Max.X > panelWidth {
			t.Errorf("%d pages: the position %v runs into the links %v", n, pos.r, last.r)
		}
		wrapped = wrapped || pos.r.Min.Y > last.r.Min.Y
	}
	if !wrapped {
		t.Error("the position never went below the links")
	}
}

// TestAnIssueOnNoPageGoesNowhere verifies that clicking an issue of the
// document as a whole asks for no page.
func TestAnIssueOnNoPageGoesNowhere(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: failing()}
	if act := p.activate(target{kind: toIssue, n: 2}); act != (PanelAction{}) {
		t.Errorf("an issue on no page asked for %+v", act)
	}
}

// TestAPressedIconShowsItIsPressed verifies that the close button looks
// different while pressed under the pointer than while only hovered.
func TestAPressedIconShowsItIsPressed(t *testing.T) {
	p := newPanel(t)
	x, y := spot(t, p, target{kind: toClose})
	draw := func() *paint.Canvas {
		c := paint.New(panelSize.X, panelSize.Y)
		p.Draw(c, image.Rectangle{Max: panelSize})
		return c
	}
	p.HandlePointer(ptr(platform.Move, platform.None, x, y), panelSize)
	hovered := draw()
	p.HandlePointer(ptr(platform.Press, platform.Left, x, y), panelSize)
	pressed := draw()
	r := find(t, p, target{kind: toClose}).r
	if pixel(hovered, r.Min.X+3, y) == pixel(pressed, r.Min.X+3, y) {
		t.Error("the pressed close button looks hovered")
	}
}

// TestCertDialogEdges verifies the popover in a window too short for its
// usual margin, a check with no detail, and a dialog with no clock of its
// own, which then reads the time.
func TestCertDialogEdges(t *testing.T) {
	d := newCertDialog(t)
	sig := testSignatures(t)[0]
	sig.Checks[0].Detail = ""
	d.Now = time.Time{}
	d.Show(sig, image.Rectangle{})
	d.cert = 0 // the signer's certificate opened, which reads the time
	short := image.Rect(0, 0, 600, 2*certTop+60)
	if card := d.CardRect(short); card.Min.Y != certMargin {
		t.Errorf("in a short window the card is at %v", card)
	}
	items, _ := d.layout(certWidth)
	for _, it := range items {
		if it.text == "" && it.style == styleText {
			t.Error("an empty detail line was added")
		}
	}
}

// TestToolbarStatusChips verifies that a status control is a chip that
// brightens under the pointer, and shows its label in the text colour while
// its card is open.
func TestToolbarStatusChips(t *testing.T) {
	tb := newToolbar(t)
	r := tb.rects[ButtonPDFA]
	idle := draw(tb)
	tb.On[ButtonPDFA] = true
	open := draw(tb)
	if inkIn(open, r, palette.Text).Empty() || !inkIn(idle, r, palette.Text).Empty() {
		t.Error("an open card's control does not show its label in the text colour")
	}
	tb.On[ButtonPDFA] = false
	x, y := mid(r)
	tb.HandleEvent(ptr(platform.Move, platform.None, x, y))
	if hovered := draw(tb); pixel(hovered, r.Min.X+r.Dy()/2, r.Min.Y+2) == pixel(idle, r.Min.X+r.Dy()/2, r.Min.Y+2) {
		t.Error("the status chip does not brighten under the pointer")
	}
}
