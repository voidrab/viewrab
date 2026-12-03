package app

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/layout"
	"viewrab/internal/ui/pageview"
	"viewrab/internal/ui/theme"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/widget"
)

// humanSize formats a byte count for display, with one decimal below 10:
// "512 B", "1.5 KB", "270 KB".
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	size, suffix := float64(n), ""
	for _, s := range []string{"KB", "MB", "GB"} {
		size /= unit
		suffix = s
		if size < unit {
			break
		}
	}
	if size < 10 {
		return fmt.Sprintf("%.1f %s", size, suffix)
	}
	return fmt.Sprintf("%.0f %s", size, suffix)
}

// titleFacts are the facts shown after document d's name in the title: its
// page count and size.
func titleFacts(d *document) string {
	pages := "1 page"
	if n := d.view.Pages(); n != 1 {
		pages = fmt.Sprintf("%d pages", n)
	}
	return pages + " · " + humanSize(d.bytes)
}

// chrome brings the widgets in line with the current state.
func (a *App) chrome() {
	d := a.current()
	tb := a.toolbar

	tb.NoDocument = d == nil // which hides the controls that need one
	tb.Finding = a.findBar.Open
	if d == nil {
		a.endPageEdit(false)
		if a.menuKind != menuApp {
			a.menu.Close() // the zoom and profile menus need a document
		}
		tb.Page, tb.Pages, tb.ZoomText = 0, 0, ""
		tb.Title, tb.Facts = "Viewrab", ""
		a.setTitle("Viewrab")
	} else {
		page, pages := d.view.Page(), d.view.Pages()
		tb.Page, tb.Pages = page+1, pages
		tb.ZoomText = d.view.ZoomPercent()
		tb.Disabled[widget.ButtonPrev] = page <= 0
		tb.Disabled[widget.ButtonNext] = page >= pages-1
		tb.Title, tb.Facts = d.name, titleFacts(d)
		a.setTitle(d.name + " — Viewrab")
	}
	a.syncFind()
	tb.On[widget.ButtonFind] = a.findBar.Open
	tb.On[widget.ButtonFit] = d != nil && fitting(d)
	tb.On[widget.ButtonZoomMode] = a.menu.Open && a.menuKind == menuZoom
	tb.On[widget.ButtonMenu] = a.menu.Open && a.menuKind == menuApp
	tb.On[widget.ButtonPDFA] = a.side == sidePDFA
	tb.Controls, tb.Maximized = !a.decorated, a.maximized
	a.panelChrome(d)
	a.pdfaChrome(d)
	a.sigChrome(d) // which shows or hides a control, before the layout
	tb.Layout(image.Pt(a.size.W, a.size.H))
	a.scrubChrome(d)
	if d != nil {
		lit := -1
		if a.certs.Open {
			lit = a.certSig
		}
		d.view.SetActiveSignature(lit)
	}

	if a.message != "" && !a.opts.Now().Before(a.messageUntil) {
		a.message = ""
	}
	a.toast.Message, a.toast.Kind = a.message, a.messageKind
}

// fitting reports whether d's view fits its pages to the window, to their
// width or whole, rather than showing them at a fixed zoom.
func fitting(d *document) bool {
	i := d.view.ZoomPresetIndex()
	return i >= 0 && pageview.ZoomPresets[i].Mode != layout.ZoomFixed
}

// Scrubber geometry, in pixels: the room it keeps from the window's top and
// bottom edges, which leaves it clear of the controls there, and from a card.
const (
	scrubTop    = widget.BarHeight + 12
	scrubBottom = 96
	scrubGap    = 12
)

// scrubChrome brings the scrubber in line with the document d, or nil: its
// pages, the marks of those with issues or signatures on them, and its place,
// left of the card if one shows.
func (a *App) scrubChrome(d *document) {
	s := a.scrub
	s.Pages, s.Page, s.Marks, s.Note = 0, 0, nil, nil
	if d != nil {
		s.Pages, s.Page = d.view.Pages(), d.view.Page()
		s.Marks, s.Note = a.pageMarks(d)
	}
	right := a.size.W - cardMargin
	if r := a.panelRect(); !r.Empty() {
		right = r.Min.X - scrubGap
	}
	s.Layout(right, scrubTop, a.size.H-scrubBottom, image.Pt(a.size.W, a.size.H))
}

// pageMarks returns the marks of d's pages that have something to look at,
// counting from zero: the Bad colour for issues from the last PDF/A check,
// and the colour of its status for a signature; and what each such page has.
func (a *App) pageMarks(d *document) (map[int]color.NRGBA, func(int) string) {
	p := a.opts.Palette
	marks := map[int]color.NRGBA{}
	issues := map[int]int{}
	if res := d.result; res != nil && res.Busy == "" {
		var list []pdfa.Issue
		switch {
		case res.Conversion != nil:
			list = res.Conversion.Report.Issues
		case res.Report != nil:
			list = res.Report.Issues
		}
		for _, is := range list {
			for _, pg := range is.Pages {
				if pg > 0 {
					issues[pg-1]++
					marks[pg-1] = p.Bad
				}
			}
		}
	}
	signed := map[int]string{}
	for _, s := range d.sigs {
		for _, w := range s.Widgets {
			if !widget.SignatureShown(w) {
				continue
			}
			signed[w.Page] = widget.SignerName(s)
			if _, bad := marks[w.Page]; !bad {
				marks[w.Page] = widget.StatusColor(p, s.Status)
			}
		}
	}
	note := func(page int) string {
		var parts []string
		if n := issues[page]; n > 0 {
			parts = append(parts, plural(n, "issue", "issues"))
		}
		if who, ok := signed[page]; ok {
			parts = append(parts, "signed by "+who)
		}
		return strings.Join(parts, " · ")
	}
	return marks, note
}

// plural returns n followed by one or many, as n calls for.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// pdfaChrome brings the PDF/A control in line with the document d, or nil: it
// names the conformance the document claims, or PDF/A, with a dot in the
// colour of the last check's outcome.
func (a *App) pdfaChrome(d *document) {
	tb := a.toolbar
	tb.Labels[widget.ButtonPDFA] = "PDF/A"
	delete(tb.Badges, widget.ButtonPDFA)
	if d == nil {
		return
	}
	if d.claimed != "" {
		tb.Labels[widget.ButtonPDFA] = d.claimed
	}
	if res := d.result; res != nil && res.Busy == "" {
		switch {
		case res.Error != "" || !resultValid(res):
			tb.Badges[widget.ButtonPDFA] = a.opts.Palette.Bad
		default:
			tb.Badges[widget.ButtonPDFA] = a.opts.Palette.OK
		}
	}
}

// syncFind brings the find field's count in line with its search.
func (a *App) syncFind() {
	if a.findBar.Open {
		a.findBar.Current, a.findBar.Total, a.findBar.Searching = a.findDoc.view.FindStatus()
	}
}

// panelChrome brings the PDF/A panel in line with the document d, or nil.
func (a *App) panelChrome(d *document) {
	p := a.panel
	if d != a.panelDoc {
		a.panelDoc = d
		p.ScrollToTop()
	}
	p.Running = a.job != nil
	p.Name, p.Meta, p.Result = "", "", nil
	if d != nil {
		p.Name, p.Meta, p.Result = d.name, panelMeta(d), d.result
	}
}

// setTitle sets the window title when it changes.
func (a *App) setTitle(title string) {
	if title != a.title {
		a.title = title
		a.win.SetTitle(title)
	}
}

// draw paints the whole window and presents it.
func (a *App) draw() {
	if a.size == (platform.Size{}) {
		return
	}
	// The canvas keeps the last frame, so a frame redraws only what may have
	// changed since: all of a new canvas, or after anything but the pointer
	// moving, and else what the moves changed, if anything.
	clips := a.dirty
	a.dirty = nil
	if a.whole.Swap(false) {
		clips = []image.Rectangle{a.bounds()}
	}
	if c := a.canvas; c == nil || c.Bounds().Size() != image.Pt(a.size.W, a.size.H) || c.Scale() != a.scale {
		a.canvas = a.canvas.Resize(a.size.W, a.size.H, a.scale)
		clips = []image.Rectangle{a.bounds()}
	}
	a.chrome() // the controls' state is kept up to date all the same
	for _, clip := range clips {
		a.canvas.PushClip(clip)
		a.paint()
		a.canvas.PopClip()
	}
	a.win.Present(a.canvas.Img) // a frame asked for is answered, drawn or not
}

// paint draws the window within the canvas's clip.
func (a *App) paint() {
	c := a.canvas
	content := a.content()
	d := a.current()
	if d != nil {
		d.view.DrawIn(c, content)
	} else {
		a.backdrop(c, content)
		a.hint(content)
	}
	if a.dropTint {
		tint(c, content, a.opts.Palette.Accent)
	}
	if d != nil {
		a.scrub.Draw(c)
	}
	a.toolbar.Draw(c)
	if d != nil {
		if a.findBar.Open {
			a.findBar.Draw(c, a.findRect())
		}
		switch r := a.panelRect(); {
		case r.Empty():
		case a.side == sideSignatures:
			a.sigPanel.Draw(c, r)
		default:
			a.panel.Draw(c, r)
		}
	}
	a.toast.Draw(c, a.toolbar.DockRect(), a.size.W)
	a.menu.Draw(c)
	a.certs.Draw(c, a.bounds())
	a.about.Draw(c, a.bounds())
}

// findRect returns where the find field is, in window coordinates.
func (a *App) findRect() image.Rectangle { return a.toolbar.FindRect() }

// Empty state geometry, in pixels: the logo, the gap below it, the padding
// of the keycaps, and the open button's height and padding.
const (
	hintLogo    = 88
	hintGap     = 18
	kbdPad      = 6
	hintButtonH = 40
	hintButtonP = 22
)

// hintLayout returns where the parts of the empty state lie when it is
// centred in r: the logo, the top of the title and of the line below it, and
// the open button.
func (a *App) hintLayout(r image.Rectangle) (logo image.Rectangle, line1, line2 int, button image.Rectangle) {
	th, lh := a.faces.Title.Height(), a.face.Height()+6
	bw := a.faces.Bold.Width(hintButton) + 2*hintButtonP
	total := hintLogo + hintGap + th + 8 + lh + 22 + hintButtonH
	y := r.Min.Y + (r.Dy()-total)/2
	cx := r.Min.X + r.Dx()/2
	logo = image.Rect(cx-hintLogo/2, y, cx+hintLogo/2, y+hintLogo)
	line1 = logo.Max.Y + hintGap
	line2 = line1 + th + 8
	by := line2 + lh + 22
	button = image.Rect(cx-bw/2, by, cx-bw/2+bw, by+hintButtonH)
	return
}

// hintTitle, hintKeys and hintButton are the text of the empty state.
const (
	hintTitle  = "Open a PDF"
	hintDrop   = "Drop a file here, or press "
	hintButton = "Open file…"
)

// hint draws the empty state centred in r: the logo, what to do to open a
// file, and a button that opens one.
func (a *App) hint(r image.Rectangle) {
	p := a.opts.Palette
	c := a.canvas
	logo, y1, y2, button := a.hintLayout(r)
	icon.DrawLogo(c, logo)
	tf := a.faces.Title
	tf.Draw(c, r.Min.X+(r.Dx()-tf.Width(hintTitle))/2, y1, hintTitle, p.Text)

	// The line, then Ctrl and O as keycaps.
	f := a.face
	keys := []string{"Ctrl", "O"}
	w := f.Width(hintDrop)
	for _, k := range keys {
		w += f.Width(k) + 2*kbdPad + 4
	}
	x := r.Min.X + (r.Dx()-w)/2
	f.Draw(c, x, y2+3, hintDrop, p.Muted)
	x += f.Width(hintDrop)
	for _, k := range keys {
		kr := image.Rect(x, y2, x+f.Width(k)+2*kbdPad, y2+f.Height()+6)
		c.FillRound(kr, 6, p.Chip)
		c.StrokeRound(kr, 6, 1, p.Edge)
		f.Draw(c, kr.Min.X+kbdPad, kr.Min.Y+3, k, p.Text)
		x = kr.Max.X + 4
	}

	c.FillRound(button, hintButtonH/2, p.Accent)
	if a.hintHover {
		c.FillRound(button, hintButtonH/2, p.Hover)
	}
	bf := a.faces.Bold
	bf.Draw(c, button.Min.X+hintButtonP, button.Min.Y+(hintButtonH-bf.Height())/2, hintButton, p.OnAccent)
}

// backdrop paints the window's backdrop into r of c: a glow, a little above
// the middle of the window, fading out to the canvas colour at the edges.
func (a *App) backdrop(c *paint.Canvas, r image.Rectangle) {
	p := a.opts.Palette
	size := c.Img.Rect.Size()
	if a.glow == nil || a.glowPal != p || !near(a.glow.Rect.Size(), size) {
		s := c.Scale()
		a.glow = paint.Glow(size, image.Pt(size.X/2, size.Y*3/10), 1200*s, 760*s, p.Glow, p.Canvas)
		a.glowPal = p
	}
	dr := c.Device(r).Intersect(c.Img.Rect)
	if dr.Empty() {
		return
	}
	// A glow made for a size near the canvas's is stretched to it: while the
	// window is resized, making a new one each frame would slow it down, and
	// the stretch does not show in a gradient so soft.
	gs := a.glow.Rect.Size()
	src := image.Rect(dr.Min.X*gs.X/size.X, dr.Min.Y*gs.Y/size.Y, dr.Max.X*gs.X/size.X, dr.Max.Y*gs.Y/size.Y)
	if sub, ok := a.glow.SubImage(src).(*image.RGBA); ok && !sub.Rect.Empty() {
		c.DrawScaled(dr, sub)
	}
}

// near reports whether a glow made for size g may be stretched to size s:
// whether each side is within a tenth of the other's.
func near(g, s image.Point) bool {
	within := func(a, b int) bool { return a*10 >= b*9 && b*10 >= a*9 }
	return within(g.X, s.X) && within(g.Y, s.Y)
}

// pageShadow returns the rings of the shadow under the pages in palette p,
// and how far it falls: a long soft shadow, deeper in the dark palette.
func pageShadow(p theme.Palette) ([]uint8, int) {
	top := 64.0
	if !p.Dark {
		top = 10
	}
	const n = 24
	rings := make([]uint8, n)
	for i := range rings {
		f := 1 - float64(i)/n
		rings[i] = uint8(top*f*f + 0.5)
	}
	return rings, 10
}
