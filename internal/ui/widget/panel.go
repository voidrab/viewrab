package widget

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// Panel geometry, in pixels.
const (
	panelPad    = 20
	panelTop    = 20
	panelClose  = 30
	panelMark   = 16 // the verdict's tick or cross
	panelIndent = 16 // of a paragraph set off from the one above
	panelLead   = 3  // between the lines of a paragraph
	chevronSize = 12
	// MaxPageLinks is how many pages an issue links to before the rest are
	// only counted.
	MaxPageLinks = 12
)

// PanelActionKind says what the user asked of a Panel.
type PanelActionKind int

// Panel actions.
const (
	PanelNone    PanelActionKind = iota
	PanelClose                   // close the panel
	PanelVerify                  // verify the document against the chosen profile
	PanelConvert                 // convert it to the chosen profile
	PanelCancel                  // stop the verification or conversion running
	PanelPage                    // go to page Page, counting from 1
	PanelOpen                    // open the file at Path
	PanelProfile                 // choose profile Profile
)

// PanelAction is the result of a pointer event handled by a Panel.
type PanelAction struct {
	Kind    PanelActionKind
	Page    int
	Path    string
	Profile int
}

// PanelResult is what the panel shows below its controls for one document:
// the check running, or the outcome of the last one. The application keeps
// one per document and replaces it with each run.
type PanelResult struct {
	// Busy, when not empty, says what is running, such as "Checking against
	// PDF/A-1b…".
	Busy string
	// Error is why the last run failed.
	Error string
	// Label is the display label of the profile the result is for.
	Label string
	// Report is the outcome of a verification and Conversion that of a
	// conversion; at most one is set.
	Report     *pdfa.Report
	Conversion *pdfa.ConvertReport

	// active is the issue last clicked, counting from 1, or 0 for none, and
	// cursor the place each issue has stepped to among its pages.
	active int
	cursor map[int]int
}

// Panel is the PDF/A card: a choice of profile, buttons to verify and
// convert, and the result of the last run, with the issues found. Clicking an
// issue goes to the first page it is on, and each click after that to the
// next.
type Panel struct {
	Palette theme.Palette
	Face    *text.Face
	Faces   Faces

	// Name is the document's file name and Meta a line of facts about it.
	Name, Meta string
	// Profiles are the labels of the profiles offered, and Profile the index
	// of the one chosen.
	Profiles []string
	Profile  int
	// Running reports that a check is running, for this document or another;
	// only one runs at a time, so the buttons that start one are disabled.
	Running bool
	// Result is the active document's, or nil before its first run.
	Result *PanelResult

	scroll       int
	hover, press target
}

// NewPanel returns a panel using palette and faces, offering profiles.
func NewPanel(palette theme.Palette, faces Faces, profiles []string) *Panel {
	return &Panel{Palette: palette, Face: faces.Text, Faces: faces, Profiles: profiles}
}

// The labels of the panel's buttons.
const (
	verifyLabel  = "Verify"
	recheckLabel = "Check again"
	convertLabel = "Convert…"
	cancelLabel  = "Cancel"
)

// layout lays out the panel at width w and returns its items and the height
// of its content.
func (p *Panel) layout(w int) ([]item, int) {
	pal := p.Palette
	b := &builder{face: p.Face, faces: p.Faces, pal: pal, x0: panelPad, x1: w - panelPad, y: panelTop}
	res := p.Result
	facts := p.Meta
	if res != nil && res.Report != nil && res.Busy == "" {
		facts = fmt.Sprintf("%s · checked in %d ms", res.Label, res.Report.Millis)
	}
	b.header("Archive readiness", facts)
	b.profiles(p.Profiles, p.Profile, p.Running)

	busy := res != nil && res.Busy != ""
	switch {
	case res == nil:
		b.hero(pal.Faint, "", "Not checked yet", "Verify the document to see whether it conforms to the profile chosen.")
	case busy:
		b.hero(pal.Accent, "", "Checking…", res.Busy)
	case res.Error != "":
		b.hero(pal.Bad, "", "The check failed", res.Error)
	case res.Conversion != nil:
		b.conversion(res)
	case res.Report != nil:
		b.reportHero(res)
	}

	// The actions: verify first, then convert once there is a result to
	// act on; cancel while a run is going.
	half := (b.x1 - b.x0 - 8) / 2
	switch {
	case busy:
		b.pill(b.x0, b.x1, cancelLabel, false, target{kind: toCancel}, false)
	case res == nil || res.Error != "":
		b.pill(b.x0, b.x0+half, verifyLabel, true, target{kind: toVerify}, p.Running)
		b.pill(b.x1-half, b.x1, convertLabel, false, target{kind: toConvert}, p.Running)
	case res.Conversion != nil:
		b.pill(b.x0, b.x0+half, "Open the copy", true, target{kind: toOpen, path: res.Conversion.Output}, false)
		b.pill(b.x1-half, b.x1, recheckLabel, false, target{kind: toVerify}, p.Running)
	case res.Report.Valid:
		b.pill(b.x0, b.x1, recheckLabel, false, target{kind: toVerify}, p.Running)
	default:
		b.pill(b.x0, b.x0+half, "Convert to "+res.Label, true, target{kind: toConvert}, p.Running)
		b.pill(b.x1-half, b.x1, recheckLabel, false, target{kind: toVerify}, p.Running)
	}
	b.y += pillHeight + 16

	if res != nil && !busy {
		switch {
		case res.Conversion != nil:
			b.notes(res.Conversion)
			b.issues(res, res.Conversion.Report.Issues)
		case res.Report != nil:
			b.issues(res, res.Report.Issues)
		}
	}
	return b.items, b.y + panelPad
}

// profiles adds the profiles to choose from, flowed across the lines, with
// chosen marked.
func (b *builder) profiles(labels []string, chosen int, disabled bool) {
	f := b.faces.Small
	x := b.x0
	for i, l := range labels {
		w := f.Width(l) + 2*profilePad
		if x > b.x0 && x+w > b.x1 {
			x = b.x0
			b.y += profileH + profileGapX
		}
		b.add(item{r: image.Rect(x, b.y, x+w, b.y+profileH), style: styleProfile, text: l, face: f,
			target: target{kind: toProfile, n: i}, on: i == chosen, disabled: disabled && i != chosen})
		x += w + profileGapX
	}
	b.y += profileH + 14
}

// hero adds the box that sums up a result, tinted col: a big figure, when
// figure is not empty, beside a headline and a line below it.
func (b *builder) hero(col color.NRGBA, figure, headline, line string) {
	top := b.y
	box := len(b.items)
	b.add(item{style: styleHero, col: col}) // sized below
	x := b.x0 + heroPad
	y := top + heroPad
	if figure != "" {
		hf := b.faces.Hero
		w := b.textIn(hf, x, y, figure, col)
		x += w + 14
	}
	b.y = y
	b.textIn(b.faces.Bold, x, b.y, headline, b.pal.Text)
	b.y += b.faces.Bold.Height() + 2
	if line != "" {
		save := b.x1
		b.x1 -= heroPad
		b.paragraphIn(b.faces.Small, line, b.pal.Muted, x, 2)
		b.x1 = save
	}
	bottom := b.y
	if figure != "" {
		bottom = max(bottom, y+b.faces.Hero.Height())
	}
	bottom += heroPad - 2
	b.items[box].r = image.Rect(b.x0, top, b.x1, bottom)
	b.y = bottom + 14
}

// figure is n as the hero shows it: in thousands with one decimal from 1000.
func figure(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return fmt.Sprintf("%.1fk", float64(n)/1000)
}

// pagesWith returns how many distinct pages the issues are on, not counting
// the document as a whole.
func pagesWith(issues []pdfa.Issue) int {
	seen := map[int]bool{}
	for _, is := range issues {
		for _, p := range is.Pages {
			if p > 0 {
				seen[p] = true
			}
		}
	}
	return len(seen)
}

// reportHero adds the outcome of a verification.
func (b *builder) reportHero(res *PanelResult) {
	r := res.Report
	if r.Valid {
		b.hero(b.pal.OK, "✓", "Conforms to "+res.Label, "No issues found.")
		return
	}
	line := plural(r.Total, "issue", "issues") + " in " + plural(len(r.Issues), "check", "checks")
	if n := pagesWith(r.Issues); n > 0 {
		line += " on " + plural(n, "page", "pages")
	}
	b.hero(b.pal.Bad, figure(r.Total), "Not "+res.Label, line)
}

// conversion adds the outcome of a conversion.
func (b *builder) conversion(res *PanelResult) {
	cr := res.Conversion
	line := fmt.Sprintf("Saved as %s · %s · %d ms", filepath.Base(cr.Output), plural(cr.Iterations, "pass", "passes"), cr.Report.Millis)
	if cr.Report.Valid {
		b.hero(b.pal.OK, "✓", "Converted to "+res.Label, line)
		return
	}
	b.hero(b.pal.Warn, figure(cr.Report.Total), "Converted, but issues remain", line)
}

// notes adds what a conversion could not carry over.
func (b *builder) notes(cr *pdfa.ConvertReport) {
	pal := b.pal
	if len(cr.Rasterized) > 0 {
		pages := make([]string, len(cr.Rasterized))
		for i, p := range cr.Rasterized {
			pages[i] = strconv.Itoa(p)
		}
		b.paragraph("Rebuilt as images, so their text is no longer selectable: pages "+strings.Join(pages, ", "), pal.Warn, 0)
		b.y += 8
	}
	if len(cr.Lost) > 0 {
		b.paragraph("Not carried over:", pal.Warn, 0)
		for _, l := range cr.Lost {
			b.paragraph(l, pal.Muted, panelIndent)
		}
		b.y += 8
	}
}

// issues adds a card for each issue: its clause and count, its description,
// and links to the pages it is on. The issue last clicked is outlined, shows
// which of its pages is current, and its messages.
func (b *builder) issues(res *PanelResult, issues []pdfa.Issue) {
	pal, f, mono, small := b.pal, b.face, b.faces.Mono, b.faces.Small
	for i, is := range issues {
		active := res.active == i+1
		top := b.y
		card := len(b.items)
		numbered := numberedPages(is.Pages)
		t := target{}
		if len(numbered) > 0 {
			t = target{kind: toIssue, n: i}
		}
		b.add(item{style: styleCard, target: t, on: active}) // sized below
		x0, x1 := b.x0+cardPad, b.x1-cardPad
		y := top + cardPad - 2
		count := fmt.Sprintf("%d", is.Count)
		b.textIn(mono, x0, y+(b.faces.Bold.Height()-mono.Height())/2, is.Clause, pal.Faint)
		b.textIn(b.faces.Bold, x1-b.faces.Bold.Width(count), y, count, pal.Bad)
		y += b.faces.Bold.Height() + 4
		for _, line := range wrap(f, is.Description, x1-x0) {
			b.textIn(f, x0, y, line, pal.Text)
			y += f.Height() + panelLead
		}
		y += 4
		// The page links, flowed across the lines; the position among them on
		// the right of the last line while the issue is active.
		x := x0
		pos := ""
		if active && len(numbered) > 0 {
			pos = fmt.Sprintf("%d of %d · click for next", res.cursor[i]+1, len(numbered))
		}
		type chip struct {
			label string
			t     target
			on    bool
		}
		var chips []chip
		if slices.Contains(is.Pages, 0) {
			chips = append(chips, chip{"document", target{}, false})
		}
		for j, p := range numbered[:min(len(numbered), MaxPageLinks)] {
			chips = append(chips, chip{fmt.Sprintf("p %d", p), target{kind: toPage, n: p, m: i}, active && res.cursor[i] == j})
		}
		if more := len(numbered) - MaxPageLinks; more > 0 {
			chips = append(chips, chip{fmt.Sprintf("+%d", more), target{}, false})
		}
		for _, c := range chips {
			w := small.Width(c.label) + 2*chipPad
			if x > x0 && x+w > x1 {
				x = x0
				y += chipHeight + 4
			}
			x += b.chip(x, y, c.label, c.t, c.on) + 4
		}
		if pos != "" {
			if x+small.Width(pos)+8 > x1 {
				x = x0
				y += chipHeight + 4
			}
			b.textIn(small, x1-small.Width(pos), y+(chipHeight-small.Height())/2, pos, pal.Faint)
		}
		y += chipHeight
		if active {
			y += 6
			for _, m := range is.Messages {
				for _, line := range wrap(small, m, x1-x0) {
					b.textIn(small, x0, y, line, pal.Muted)
					y += small.Height() + 2
				}
			}
		}
		y += cardPad
		b.items[card].r = image.Rect(b.x0, top, b.x1, y)
		b.y = y + cardGap
	}
}

// numberedPages returns the pages of pages other than the document as a
// whole, page 0.
func numberedPages(pages []int) []int {
	var out []int
	for _, p := range pages {
		if p > 0 {
			out = append(out, p)
		}
	}
	return out
}

// Draw paints the panel into r.
func (p *Panel) Draw(c *paint.Canvas, r image.Rectangle) {
	pal := p.Palette
	Sheet(c, r, CardRadius, pal)
	items, h := p.layout(r.Dx())
	p.scroll = min(p.scroll, maxScroll(h, r.Dy()))
	c.PushClip(r.Inset(CardRadius / 3))
	defer c.PopClip()
	off := r.Min.Sub(image.Pt(0, p.scroll))
	for _, it := range items {
		drawItem(c, p.Palette, p.Face, it, it.r.Add(off), p.hover, p.press)
	}
}

// HandlePointer applies a pointer event, given in the panel's own coordinates
// for a panel of the given size, and returns what it asks for. Opening an issue
// is handled here and returns PanelNone.
func (p *Panel) HandlePointer(ev platform.PointerEvent, size image.Point) PanelAction {
	items, _ := p.layout(size.X)
	pt := image.Pt(int(ev.X), int(ev.Y))
	t := target{}
	if pt.In(image.Rectangle{Max: size}) {
		t = at(items, pt.Add(image.Pt(0, p.scroll)))
	}
	switch ev.Kind {
	case platform.Move, platform.Enter:
		p.hover = t
	case platform.Leave:
		p.hover = target{}
	case platform.Press:
		if ev.Button == platform.Left {
			p.press = t
		}
	case platform.Release:
		pressed := p.press
		p.press = target{}
		if ev.Button == platform.Left && pressed.kind != toNone && pressed == t {
			return p.activate(t)
		}
	}
	return PanelAction{}
}

// activate carries out a click on an item with target t. A click on an
// issue steps to the next page it is on, or to the first if it was not the
// issue last clicked, and wraps round after the last; a click on one of its
// page links goes to that page, from where the next click on the issue
// steps on.
func (p *Panel) activate(t target) PanelAction {
	res := p.Result
	switch t.kind {
	case toIssue, toPage:
		issue := t.n
		if t.kind == toPage {
			issue = t.m
		}
		pages := numberedPages(p.issueList()[issue].Pages)
		if len(pages) == 0 {
			return PanelAction{}
		}
		if res.cursor == nil {
			res.cursor = map[int]int{}
		}
		switch {
		case t.kind == toPage:
			res.cursor[issue] = max(slices.Index(pages, t.n), 0)
		case res.active != issue+1:
			res.cursor[issue] = 0
		default:
			res.cursor[issue] = (res.cursor[issue] + 1) % len(pages)
		}
		res.active = issue + 1
		return PanelAction{Kind: PanelPage, Page: pages[res.cursor[issue]]}
	}
	return actionOf(t)
}

// issueList returns the issues the panel shows. It is asked only once an
// issue was clicked, so there is a report or a conversion to take them from.
func (p *Panel) issueList() []pdfa.Issue {
	if c := p.Result.Conversion; c != nil {
		return c.Report.Issues
	}
	return p.Result.Report.Issues
}

// actionOf returns what clicking an item with target t asks of the
// application: nothing for the targets the panel handles itself.
func actionOf(t target) PanelAction {
	switch t.kind {
	case toClose:
		return PanelAction{Kind: PanelClose}
	case toVerify:
		return PanelAction{Kind: PanelVerify}
	case toConvert:
		return PanelAction{Kind: PanelConvert}
	case toCancel:
		return PanelAction{Kind: PanelCancel}
	case toPage:
		return PanelAction{Kind: PanelPage, Page: t.n}
	case toOpen:
		return PanelAction{Kind: PanelOpen, Path: t.path}
	case toProfile:
		return PanelAction{Kind: PanelProfile, Profile: t.n}
	}
	return PanelAction{}
}

// ItemRect returns where the control that asks for act is, in the coordinates
// of a panel of the given width scrolled to its top, or an empty rectangle
// when the panel shows none. Like Toolbar.ButtonRect, it lets a caller find a
// control to point at.
func (p *Panel) ItemRect(act PanelAction, width int) image.Rectangle {
	items, _ := p.layout(width)
	for _, it := range items {
		if act.Kind != PanelNone && actionOf(it.target) == act {
			return it.r
		}
	}
	return image.Rectangle{}
}

// IssueRect returns where the card of issue i is, in the coordinates of a
// panel of the given width scrolled to its top, or an empty rectangle when the
// panel shows no such issue or it is on no page to go to.
func (p *Panel) IssueRect(i, width int) image.Rectangle {
	items, _ := p.layout(width)
	for _, it := range items {
		if it.target == (target{kind: toIssue, n: i}) {
			return it.r
		}
	}
	return image.Rectangle{}
}

// Scroll moves the panel's content up by dy pixels, for a panel of the given
// size, within its content.
func (p *Panel) Scroll(dy float64, size image.Point) {
	_, h := p.layout(size.X)
	p.scroll = max(0, min(p.scroll+int(dy), maxScroll(h, size.Y)))
}

// ScrollOffset returns how far the panel's content is scrolled up.
func (p *Panel) ScrollOffset() int { return p.scroll }

// ScrollToTop shows the top of the panel's content.
func (p *Panel) ScrollToTop() { p.scroll = 0 }
