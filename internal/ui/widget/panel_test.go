package widget

import (
	"image"
	"slices"
	"strings"
	"testing"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
)

// panelWidth is the width of the card in a window wide enough for it.
const panelWidth = 380

var panelSize = image.Pt(panelWidth, 600)

func newPanel(t *testing.T) *Panel {
	t.Helper()
	p := NewPanel(palette, newFaces(t), []string{"PDF/A-1b", "PDF/A-2b", "PDF structure"})
	p.Name, p.Meta = "report.pdf", "3 pages · 12.0 KB · PDF 1.7"
	return p
}

// items lays the panel out at its usual size.
func (p *Panel) items() []item {
	items, _ := p.layout(panelSize.X)
	return items
}

// find returns the first item with target t, failing the test without one.
func find(t *testing.T, p *Panel, tg target) item {
	t.Helper()
	for _, it := range p.items() {
		if it.target == tg {
			return it
		}
	}
	t.Fatalf("no item with target %+v", tg)
	return item{}
}

// has reports whether the panel shows a line of text containing s.
func has(p *Panel, s string) bool {
	return slices.ContainsFunc(p.items(), func(it item) bool { return strings.Contains(it.text, s) })
}

// texts returns every text the panel shows, joined by spaces.
func texts(p *Panel) string {
	var out []string
	for _, it := range p.items() {
		if it.text != "" {
			out = append(out, it.text)
		}
	}
	return strings.Join(out, " ")
}

// spot returns a point on the item with target tg that no other item covers,
// such as a card's corner clear of the links on it, or its middle if there is
// none, as for a disabled item.
func spot(t *testing.T, p *Panel, tg target) (int, int) {
	t.Helper()
	items := p.items()
	r := find(t, p, tg).r
	for _, pt := range []image.Point{{(r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2}, r.Min.Add(image.Pt(4, 4)), r.Max.Sub(image.Pt(4, 4))} {
		if at(items, pt) == tg {
			return pt.X, pt.Y
		}
	}
	return mid(r)
}

// clickItem clicks the item with target tg, in a panel scrolled as it is.
func clickItem(t *testing.T, p *Panel, tg target) PanelAction {
	t.Helper()
	x, y := spot(t, p, tg)
	y -= p.scroll
	p.HandlePointer(ptr(platform.Move, platform.None, x, y), panelSize)
	p.HandlePointer(ptr(platform.Press, platform.Left, x, y), panelSize)
	return p.HandlePointer(ptr(platform.Release, platform.Left, x, y), panelSize)
}

func TestPanelShowsTheProfilesAndControls(t *testing.T) {
	p := newPanel(t)
	for _, s := range []string{"Archive readiness", "3 pages", "Not checked yet", "Verify", "Convert…", "PDF/A-1b", "PDF/A-2b", "PDF structure"} {
		if !has(p, s) {
			t.Errorf("the panel does not show %q: %s", s, texts(p))
		}
	}
	if has(p, "Cancel") {
		t.Errorf("the panel shows %s, with nothing running", texts(p))
	}
	// The profiles share a line, the chosen one marked; the two buttons
	// share the next, spanning the content between them.
	one, two := find(t, p, target{kind: toProfile, n: 0}), find(t, p, target{kind: toProfile, n: 1})
	if !one.on || two.on || one.r.Min.Y != two.r.Min.Y || one.r.Max.X > two.r.Min.X {
		t.Errorf("profiles: %v on %v, %v on %v", one.r, one.on, two.r, two.on)
	}
	verify, conv := find(t, p, target{kind: toVerify}), find(t, p, target{kind: toConvert})
	if verify.r.Min.X != panelPad || conv.r.Max.X != panelWidth-panelPad || verify.r.Min.Y != conv.r.Min.Y || !verify.primary || conv.primary {
		t.Errorf("buttons: verify %v, convert %v", verify.r, conv.r)
	}
	// Profiles that do not fit on a line flow onto the next.
	narrow, _ := p.layout(200)
	var ys []int
	for _, it := range narrow {
		if it.target.kind == toProfile {
			ys = append(ys, it.r.Min.Y)
		}
	}
	if len(ys) != 3 || ys[0] == ys[2] {
		t.Errorf("profiles in a narrow panel at %v", ys)
	}
	// Without meta or profiles, those parts are left out.
	bare := NewPanel(palette, p.Faces, nil)
	if got := texts(bare); strings.Contains(got, "PDF/A-1b") || strings.Contains(got, "pages") {
		t.Errorf("a bare panel shows %q", got)
	}
}

func TestPanelButtons(t *testing.T) {
	p := newPanel(t)
	for tg, want := range map[target]PanelAction{
		{kind: toClose}: {Kind: PanelClose}, {kind: toVerify}: {Kind: PanelVerify}, {kind: toConvert}: {Kind: PanelConvert},
		{kind: toProfile, n: 2}: {Kind: PanelProfile, Profile: 2},
	} {
		if a := clickItem(t, p, tg); a != want {
			t.Errorf("clicking %+v = %+v, want %+v", tg, a, want)
		}
	}
	if got := p.ItemRect(PanelAction{Kind: PanelProfile, Profile: 1}, panelWidth); got != find(t, p, target{kind: toProfile, n: 1}).r {
		t.Errorf("ItemRect of a profile = %v", got)
	}
	// While something runs, the controls that start a run are disabled, as
	// are the profiles not chosen, and the run can be cancelled.
	p.Running = true
	p.Result = &PanelResult{Busy: "Checking against PDF/A-2b…"}
	for _, tg := range []target{{kind: toProfile, n: 1}} {
		if a := clickItem(t, p, tg); a != (PanelAction{}) {
			t.Errorf("a disabled %+v = %+v", tg, a)
		}
	}
	if !has(p, "Checking against PDF/A-2b…") || has(p, "Verify") {
		t.Errorf("busy: %s", texts(p))
	}
	if a := clickItem(t, p, target{kind: toCancel}); a.Kind != PanelCancel {
		t.Errorf("cancel = %+v", a)
	}
}

func TestPanelClicksNeedAPressAndReleaseOnTheSameItem(t *testing.T) {
	p := newPanel(t)
	vx, vy := mid(find(t, p, target{kind: toVerify}).r)
	cx, cy := mid(find(t, p, target{kind: toConvert}).r)
	p.HandlePointer(ptr(platform.Press, platform.Left, vx, vy), panelSize)
	if a := p.HandlePointer(ptr(platform.Release, platform.Left, cx, cy), panelSize); a != (PanelAction{}) {
		t.Errorf("press on one, release on another = %+v", a)
	}
	p.HandlePointer(ptr(platform.Press, platform.Right, vx, vy), panelSize)
	if a := p.HandlePointer(ptr(platform.Release, platform.Right, vx, vy), panelSize); a != (PanelAction{}) {
		t.Errorf("right click = %+v", a)
	}
	// A press outside the panel's area finds nothing, even where an item
	// would be if the panel were larger.
	p.HandlePointer(ptr(platform.Press, platform.Left, vx, vy), image.Pt(panelWidth, 10))
	if a := p.HandlePointer(ptr(platform.Release, platform.Left, vx, vy), image.Pt(panelWidth, 10)); a != (PanelAction{}) {
		t.Errorf("a click beyond the panel = %+v", a)
	}
	// Hover follows the pointer and ends when it leaves.
	p.HandlePointer(ptr(platform.Enter, platform.None, vx, vy), panelSize)
	if p.hover.kind != toVerify {
		t.Errorf("hover = %+v", p.hover)
	}
	p.HandlePointer(ptr(platform.Leave, platform.None, 0, 0), panelSize)
	if p.hover.kind != toNone {
		t.Errorf("hover after leaving = %+v", p.hover)
	}
}

// failing is a report with three issues: one on the document and many pages,
// one on a single page, and one on the document alone.
func failing() *pdfa.Report {
	many := []int{0}
	for i := 1; i <= MaxPageLinks+3; i++ {
		many = append(many, 100+i)
	}
	return &pdfa.Report{Total: 1200, Millis: 42, Issues: []pdfa.Issue{
		{Clause: "6.1.13/1", Description: "A long description of what the document does wrong, which takes more than one line", Count: 1198, Pages: many, Messages: []string{"first message", "second message"}},
		{Clause: "6.3.4/1", Description: "Fonts are not embedded", Count: 1, Pages: []int{2}},
		{Clause: "6.1.11/1", Description: "No embedded files", Count: 1, Pages: []int{0}},
	}}
}

func TestPanelShowsAVerification(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: &pdfa.Report{Valid: true, Millis: 7}}
	if !has(p, "Conforms to PDF/A-1b") || !has(p, "PDF/A-1b · checked in 7 ms") || !has(p, "Check again") {
		t.Errorf("a valid report shows %s", texts(p))
	}
	if has(p, "Convert") {
		t.Errorf("a valid report offers to convert: %s", texts(p))
	}

	p.Result = &PanelResult{Label: "PDF/A-1b", Report: failing()}
	for _, s := range []string{"1.2k", "Not PDF/A-1b", "1200 issues in 3 checks on 16 pages", "Convert to PDF/A-1b",
		"6.1.13/1", "1198", "6.3.4/1", "Fonts are not embedded", "document", "p 101", "p 112", "+3"} {
		if !has(p, s) {
			t.Errorf("a failing report does not show %q: %s", s, texts(p))
		}
	}
	if has(p, "p 113") {
		t.Error("more than MaxPageLinks pages are linked")
	}
	if has(p, "first message") || has(p, "click for next") {
		t.Error("an issue not clicked shows its details")
	}
	// The page links flow onto more than one line.
	first, last := find(t, p, target{kind: toPage, n: 101}), find(t, p, target{kind: toPage, n: 112})
	if last.r.Min.Y <= first.r.Min.Y {
		t.Errorf("the links did not wrap: %v then %v", first.r, last.r)
	}
	// An issue on the document alone has nowhere to go to.
	for _, it := range p.items() {
		if it.target == (target{kind: toIssue, n: 2}) {
			t.Error("an issue on no page is clickable")
		}
	}
	// One check with one issue reads in the singular.
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: &pdfa.Report{Total: 1, Issues: []pdfa.Issue{{Clause: "1/1", Count: 1, Pages: []int{1}}}}}
	if !has(p, "1 issue in 1 check on 1 page") {
		t.Errorf("singular: %s", texts(p))
	}
}

func TestClickingAnIssueStepsThroughItsPages(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: failing()}
	// The first click goes to the first page, each one after to the next.
	for _, want := range []int{101, 102, 103} {
		if a := clickItem(t, p, target{kind: toIssue, n: 0}); a != (PanelAction{Kind: PanelPage, Page: want}) {
			t.Fatalf("a click on the issue = %+v, want page %d", a, want)
		}
	}
	// The issue shows which page it is on, marks its link, and shows its
	// messages.
	if !has(p, "3 of 15 · click for next") || !has(p, "first message") || !find(t, p, target{kind: toPage, n: 103, m: 0}).on {
		t.Errorf("the issue clicked shows %s", texts(p))
	}
	if !find(t, p, target{kind: toIssue, n: 0}).on {
		t.Error("the issue clicked is not marked")
	}
	// A page link goes to its page, and the next click steps on from there.
	if a := clickItem(t, p, target{kind: toPage, n: 110, m: 0}); a != (PanelAction{Kind: PanelPage, Page: 110}) {
		t.Errorf("a page link = %+v", a)
	}
	if a := clickItem(t, p, target{kind: toIssue, n: 0}); a.Page != 111 {
		t.Errorf("after the link, a click went to %+v", a)
	}
	// Past the last page it starts again, including the pages not linked.
	for range 4 {
		clickItem(t, p, target{kind: toIssue, n: 0})
	}
	if a := clickItem(t, p, target{kind: toIssue, n: 0}); a.Page != 101 {
		t.Errorf("after the last page, a click went to %+v", a)
	}
	// Another issue starts at its first page, and takes the mark.
	if a := clickItem(t, p, target{kind: toIssue, n: 1}); a != (PanelAction{Kind: PanelPage, Page: 2}) {
		t.Errorf("another issue = %+v", a)
	}
	if find(t, p, target{kind: toIssue, n: 0}).on || has(p, "first message") {
		t.Error("the issue left still shows as clicked")
	}
	// Coming back starts it afresh.
	if a := clickItem(t, p, target{kind: toIssue, n: 0}); a.Page != 101 {
		t.Errorf("back to the first issue = %+v", a)
	}
	// IssueRect finds the cards, and nothing for an issue with no pages.
	if r := p.IssueRect(1, panelWidth); r != find(t, p, target{kind: toIssue, n: 1}).r {
		t.Errorf("IssueRect = %v", r)
	}
	if r := p.IssueRect(2, panelWidth); !r.Empty() {
		t.Errorf("IssueRect of an issue on no page = %v", r)
	}
}

func TestPanelShowsAConversion(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Label: "PDF/A-2b", Conversion: &pdfa.ConvertReport{
		Output: "/tmp/out/report.pdfa.pdf", Iterations: 1, Report: pdfa.Report{Valid: true, Millis: 9},
	}}
	for _, s := range []string{"Converted to PDF/A-2b", "Saved as report.pdfa.pdf · 1 pass · 9 ms", "Open the copy"} {
		if !has(p, s) {
			t.Errorf("a conversion does not show %q: %s", s, texts(p))
		}
	}
	if has(p, "Rebuilt") || has(p, "Not carried over") {
		t.Errorf("a clean conversion reports losses: %s", texts(p))
	}
	if a := clickItem(t, p, target{kind: toOpen, path: "/tmp/out/report.pdfa.pdf"}); a != (PanelAction{Kind: PanelOpen, Path: "/tmp/out/report.pdfa.pdf"}) {
		t.Errorf("open = %+v", a)
	}

	p.Result = &PanelResult{Label: "PDF/A-2b", Conversion: &pdfa.ConvertReport{
		Output: "x.pdf", Iterations: 3, Rasterized: []int{2, 5}, Lost: []string{"page 2: not drawn: shading"},
		Report: pdfa.Report{Total: 1, Issues: failing().Issues[1:2]},
	}}
	for _, s := range []string{"Converted, but issues remain", "3 passes", "pages 2, 5", "Not carried over:", "page 2: not drawn: shading", "6.3.4/1"} {
		if !has(p, s) {
			t.Errorf("a lossy conversion does not show %q: %s", s, texts(p))
		}
	}
	// Its issues step through their pages too.
	if a := clickItem(t, p, target{kind: toIssue, n: 0}); a.Page != 2 {
		t.Errorf("an issue left after converting = %+v", a)
	}
}

func TestPanelShowsAnError(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Error: "This PDF is password protected."}
	if !has(p, "This PDF is password protected.") || !has(p, "The check failed") || !has(p, "Verify") {
		t.Errorf("error: %s", texts(p))
	}
}

func TestPanelScrolls(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: failing()}
	small := image.Pt(panelWidth, 120)
	_, h := p.layout(panelWidth)
	p.Scroll(50, small)
	if p.scroll != 50 || p.ScrollOffset() != 50 {
		t.Errorf("scroll = %d", p.scroll)
	}
	p.Scroll(1e6, small)
	if p.scroll != h-small.Y {
		t.Errorf("scroll = %d, want the bottom %d", p.scroll, h-small.Y)
	}
	p.Scroll(-1e6, small)
	if p.scroll != 0 {
		t.Errorf("scroll = %d, want the top", p.scroll)
	}
	// Clicks land on what is shown, scrolled.
	x, y := spot(t, p, target{kind: toIssue, n: 1})
	p.Scroll(float64(y-60), small)
	y -= p.scroll
	p.HandlePointer(ptr(platform.Press, platform.Left, x, y), small)
	if a := p.HandlePointer(ptr(platform.Release, platform.Left, x, y), small); a.Page != 2 {
		t.Errorf("a click on the scrolled panel = %+v", a)
	}
	// Drawing into a taller panel brings the scroll back within the content.
	p.Draw(paint.New(panelWidth, 2000), image.Rect(0, 0, panelWidth, 2000))
	if p.scroll != 0 {
		t.Errorf("scroll after a tall draw = %d", p.scroll)
	}
	p.Scroll(30, small)
	p.ScrollToTop()
	if p.scroll != 0 {
		t.Errorf("scroll after ScrollToTop = %d", p.scroll)
	}
}

func TestPanelDraws(t *testing.T) {
	p := newPanel(t)
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: failing()}
	const left = 40
	draw := func() *paint.Canvas {
		c := paint.New(panelWidth+2*left, 760)
		p.Draw(c, image.Rect(left, 0, panelWidth+left, 700))
		return c
	}
	c := draw()
	// The card is opaque, and nothing but its shadow falls outside it.
	if got := c.Img.RGBAAt(left+panelWidth/2, 3); got != nrgba(palette.Sheet) {
		t.Errorf("the card at its top = %v", got)
	}
	if got := c.Img.RGBAAt(2, 300); got.A != 0 {
		t.Errorf("drew far outside its rectangle: %v", got)
	}
	// The main action is filled with the accent colour.
	conv := find(t, p, target{kind: toConvert})
	if inkIn(c, conv.r.Add(image.Pt(left, 0)), palette.Accent).Empty() {
		t.Error("convert is not drawn in the accent colour")
	}
	// Every clickable item changes when hovered.
	for _, tg := range []target{
		{kind: toVerify}, {kind: toConvert}, {kind: toClose}, {kind: toProfile, n: 1},
		{kind: toIssue, n: 1}, {kind: toPage, n: 101},
	} {
		it := find(t, p, tg)
		idle := draw()
		x, y := spot(t, p, tg)
		p.HandlePointer(ptr(platform.Move, platform.None, x, y), panelSize)
		hovered := draw()
		p.HandlePointer(ptr(platform.Leave, platform.None, 0, 0), panelSize)
		r := it.r.Add(image.Pt(left, 0))
		if sumRed(idle, r) == sumRed(hovered, r) && sumAlpha(idle, r) == sumAlpha(hovered, r) {
			t.Errorf("%+v looks the same hovered", tg)
		}
	}
	// Disabled controls look different.
	p.Running = true
	dim := draw()
	for _, tg := range []target{{kind: toVerify}, {kind: toConvert}} {
		r := find(t, p, tg).r.Add(image.Pt(left, 0))
		if sumRed(dim, r) == sumRed(c, r) {
			t.Errorf("a disabled %+v looks enabled", tg)
		}
	}
}

func TestWrap(t *testing.T) {
	face, _ := text.Mono().Face(13, false) // whole pixels a character
	ch := face.Width("x")
	for _, tc := range []struct {
		s     string
		width int
		want  []string
	}{
		{"", 10 * ch, []string{""}},
		{"short", 10 * ch, []string{"short"}},
		{"one two three four", 10 * ch, []string{"one two", "three four"}},
		{"  spaced   out  ", 20 * ch, []string{"spaced out"}},
		{"abcdefghijklmnopqrstuvwxyz", 10 * ch, []string{"abcdefghij", "klmnopqrst", "uvwxyz"}},
		{"to abcdefghijkl end", 5 * ch, []string{"to", "abcde", "fghij", "kl", "end"}},
		{"ab", 0, []string{"a", "b"}}, // too narrow for anything: a rune a line
	} {
		if got := wrap(face, tc.s, tc.width); !slices.Equal(got, tc.want) {
			t.Errorf("wrap(%q, %d chars) = %q, want %q", tc.s, tc.width/ch, got, tc.want)
		}
	}
}

func TestPlural(t *testing.T) {
	if got := plural(1, "pass", "passes"); got != "1 pass" {
		t.Errorf("one = %q", got)
	}
	if got := plural(0, "pass", "passes"); got != "0 passes" {
		t.Errorf("none = %q", got)
	}
}

func TestFigure(t *testing.T) {
	for n, want := range map[int]string{0: "0", 47: "47", 999: "999", 1000: "1.0k", 1250: "1.2k"} {
		if got := figure(n); got != want {
			t.Errorf("figure(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestPanelItemRect(t *testing.T) {
	p := newPanel(t)
	if got, want := p.ItemRect(PanelAction{Kind: PanelVerify}, panelWidth), find(t, p, target{kind: toVerify}).r; got != want {
		t.Errorf("verify at %v, want %v", got, want)
	}
	// An action the panel shows no control for has no rectangle: no action at
	// all, a cancel with nothing running, or a page with no link shown.
	for _, act := range []PanelAction{{}, {Kind: PanelCancel}, {Kind: PanelPage, Page: 3}} {
		if r := p.ItemRect(act, panelWidth); !r.Empty() {
			t.Errorf("%+v at %v", act, r)
		}
	}
	// A page link's rectangle is found by its page.
	p.Result = &PanelResult{Label: "PDF/A-1b", Report: failing()}
	if r := p.ItemRect(PanelAction{Kind: PanelPage, Page: 2}, panelWidth); r != find(t, p, target{kind: toPage, n: 2, m: 1}).r {
		t.Errorf("the link to page 2 at %v", r)
	}
}
