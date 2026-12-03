package widget

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// The item machinery the cards and the certificate popover share: each lays itself out as a list of
// items, from the top down, which it draws and hit-tests.

// targetKind is what clicking an item of the panel does.
type targetKind uint8

const (
	toNone targetKind = iota
	toClose
	toProfile // one of the profiles, n
	toVerify
	toConvert
	toCancel
	toIssue // issue n: go to the next page it is on
	toPage  // page n, counting from 1, of issue m
	toOpen
	toSignature // a signature's row
	toSigPage   // the link to a signature's page
	toCert      // a certificate of the chain
)

// target is what an item does when clicked: a kind, with the index of the
// profile, issue or page, or the path to open.
type target struct {
	kind targetKind
	n, m int
	path string
}

// itemStyle is how an item is drawn.
type itemStyle uint8

const (
	styleText    itemStyle = iota // a line of text, in face if set
	styleIcon                     // an icon, washed when hovered if clickable
	styleCard                     // an item's card: a rounded fill, brighter hovered, outlined when on
	styleChip                     // a small pill, such as a page link
	stylePill                     // a large round button: the accent fill when primary
	styleHero                     // the tinted box of a result, in col
	styleProfile                  // a profile to choose: outlined, in the accent colour when chosen
	styleDot                      // a round dot in col, with a faint halo
)

// item is one laid-out part of the panel, in content coordinates: those of
// the panel scrolled to its top.
type item struct {
	r        image.Rectangle
	style    itemStyle
	text     string
	col      color.NRGBA
	icon     icon.Icon
	target   target
	disabled bool
	// face sets the text in place of the panel's own face; on marks a card,
	// chip or profile as the one chosen; primary a pill as the main action.
	face    *text.Face
	on      bool
	primary bool
}

// builder lays out the panel's items from the top down.
type builder struct {
	face   *text.Face
	faces  Faces // the other faces, where the panel has them
	pal    theme.Palette
	items  []item
	x0, x1 int // the content's left and right edges
	y      int
}

func (b *builder) add(it item) { b.items = append(b.items, it) }

// lineHeight is the height of a line of a paragraph, with its leading.
func (b *builder) lineHeight() int { return b.face.Height() + panelLead }

// text adds a line of text with its top-left corner at (x, y).
func (b *builder) text(x, y int, s string, col color.NRGBA) {
	b.add(item{r: image.Rect(x, y, x+b.face.Width(s), y+b.face.Height()), text: s, col: col})
}

// textIn adds a line of text in face f with its top-left corner at (x, y),
// and returns its width.
func (b *builder) textIn(f *text.Face, x, y int, s string, col color.NRGBA) int {
	w := f.Width(s)
	b.add(item{r: image.Rect(x, y, x+w, y+f.Height()), text: s, col: col, face: f})
	return w
}

// paragraphIn adds s in face f wrapped between x and the content's right
// edge, leading lines lead apart.
func (b *builder) paragraphIn(f *text.Face, s string, col color.NRGBA, x, lead int) {
	for _, line := range wrap(f, s, b.x1-x) {
		b.textIn(f, x, b.y, line, col)
		b.y += f.Height() + lead
	}
}

// pill adds a large round button from x to x1 on the current line.
func (b *builder) pill(x, x1 int, label string, primary bool, t target, disabled bool) {
	b.add(item{r: image.Rect(x, b.y, x1, b.y+pillHeight), style: stylePill, text: label, primary: primary, target: t, disabled: disabled})
}

// chip adds a small pill labelled label at (x, y) and returns its width.
func (b *builder) chip(x, y int, label string, t target, on bool) int {
	w := b.faces.Small.Width(label) + 2*chipPad
	b.add(item{r: image.Rect(x, y, x+w, y+chipHeight), style: styleChip, text: label, target: t, on: on, face: b.faces.Small})
	return w
}

// header adds a card's title, a line of facts below it when facts is not
// empty, and the close button.
func (b *builder) header(title, facts string) {
	f := b.faces.Title
	b.add(item{r: image.Rect(b.x1-panelClose+6, b.y-2, b.x1+6, b.y-2+panelClose), style: styleIcon, icon: icon.Close, col: b.pal.Muted, target: target{kind: toClose}})
	b.textIn(f, b.x0, b.y, title, b.pal.Text)
	b.y += f.Height() + 2
	if facts != "" {
		b.paragraphIn(b.faces.Small, facts, b.pal.Muted, b.x0, 2)
	}
	b.y += 12
}

// Card item geometry, in pixels.
const (
	pillHeight  = 38
	chipHeight  = 20
	chipPad     = 8
	cardPad     = 14 // inside an item's card
	cardGap     = 6  // between items' cards
	itemRadius  = 14 // an item's card
	heroPad     = 16
	heroRadius  = 16
	profileH    = 28 // a profile to choose
	profilePad  = 12
	profileGapX = 6
)

// paragraph adds s wrapped to the content's width less indent.
func (b *builder) paragraph(s string, col color.NRGBA, indent int) {
	for _, line := range wrap(b.face, s, b.x1-b.x0-indent) {
		b.text(b.x0+indent, b.y, line, col)
		b.y += b.lineHeight()
	}
}

// verdict adds a tick or a cross and s beside it, in the OK or Bad colour.
func (b *builder) verdict(ok bool, s string) {
	mark, col := icon.Close, b.pal.Bad
	if ok {
		mark, col = icon.Check, b.pal.OK
	}
	b.mark(mark, col, panelMark, b.face.Height())
	b.paragraph(s, col, panelMark+6)
}

// mark adds icon ic, size pixels square, at the left of the content and
// centred on a line h pixels high.
func (b *builder) mark(ic icon.Icon, col color.NRGBA, size, h int) {
	b.add(item{r: image.Rect(b.x0, b.y+(h-size)/2, b.x0+size, b.y+(h+size)/2), style: styleIcon, icon: ic, col: col})
}

// plural returns n followed by one or many, as n calls for.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// wrap breaks s into lines at most width pixels wide, at spaces where it can
// and inside words too long for a line of their own. It returns at least one
// line, which is empty for an empty s.
func wrap(f *text.Face, s string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && f.Width(line+" "+word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		// A word wider than a line fills whole lines with as much as fits,
		// and at least one rune, so the loop always ends.
		rs := []rune(word)
		for f.Width(string(rs)) > width && len(rs) > 1 {
			n := 1
			for n < len(rs)-1 && f.Width(string(rs[:n+1])) <= width {
				n++
			}
			lines = append(lines, string(rs[:n]))
			rs = rs[n:]
		}
		line = string(rs)
	}
	return append(lines, line)
}

// maxScroll returns the largest scroll offset for content of height h shown
// in a panel of height view.
func maxScroll(h, view int) int { return max(0, h-view) }

// drawItem paints it at r, where it lies on the canvas, with hover and press
// the targets under the pointer and pressed.
func drawItem(c *paint.Canvas, pal theme.Palette, face *text.Face, it item, r image.Rectangle, hover, press target) {
	if it.face != nil {
		face = it.face
	}
	hovered := it.target.kind != toNone && !it.disabled && hover == it.target
	wash := func() {
		switch {
		case hovered && press == it.target:
			c.FillRound(r, theme.Radius, pal.Active)
		case hovered:
			c.FillRound(r, theme.Radius, pal.Hover)
		}
	}
	centred := func(col color.NRGBA) {
		face.Draw(c, r.Min.X+(r.Dx()-face.Width(it.text))/2, r.Min.Y+(r.Dy()-face.Height())/2, it.text, col)
	}
	switch it.style {
	case styleText:
		face.Draw(c, r.Min.X, r.Min.Y, it.text, it.col)
	case styleIcon:
		wash()
		icon.Draw(c, r.Inset(r.Dx()/8), it.icon, it.col, 2)
	case styleCard:
		bg := pal.Card
		if hovered {
			bg = pal.CardHover
		}
		c.FillRound(r, itemRadius, bg)
		if it.on {
			c.StrokeRound(r, itemRadius, 1, pal.Accent)
		}
	case styleChip:
		bg, fg := pal.Chip, pal.Muted
		switch {
		case it.on:
			bg, fg = pal.Accent, pal.OnAccent
		case hovered:
			bg, fg = pal.ChipHover, pal.Text
		case it.target.kind == toNone:
			bg, fg = color.NRGBA{}, pal.Faint
		}
		c.FillRound(r, r.Dy()/2, bg)
		centred(fg)
	case stylePill:
		fg := pal.Text
		switch {
		case it.primary:
			bg := pal.Accent
			if it.disabled {
				bg = dim(bg)
			}
			c.FillRound(r, r.Dy()/2, bg)
			fg = pal.OnAccent
			if hovered {
				c.FillRound(r, r.Dy()/2, pal.Hover)
			}
		default:
			if it.disabled {
				fg = dim(fg)
			}
			wash := pal.Card
			if hovered {
				wash = pal.CardHover
			}
			c.FillRound(r, r.Dy()/2, wash)
			c.StrokeRound(r, r.Dy()/2, 1, pal.Edge)
		}
		centred(fg)
	case styleDot:
		halo := it.col
		halo.A = 60
		c.FillRound(r.Inset(-3), r.Dx()/2+3, halo)
		c.FillRound(r, r.Dx()/2, it.col)
	case styleHero:
		bg := it.col
		bg.A = 30
		c.FillRound(r, heroRadius, bg)
		edge := it.col
		edge.A = 70
		c.StrokeRound(r, heroRadius, 1, edge)
	case styleProfile:
		fg, edge := pal.Muted, pal.Edge
		switch {
		case it.on:
			fg, edge = pal.Accent, pal.Accent
			bg := pal.Accent
			bg.A = 22
			c.FillRound(r, r.Dy()/2, bg)
		case it.disabled:
			fg = dim(fg)
		case hovered:
			c.FillRound(r, r.Dy()/2, pal.Hover)
			fg = pal.Text
		}
		c.StrokeRound(r, r.Dy()/2, 1, edge)
		centred(fg)
	}
}

// at returns the target of the clickable item at p, in content coordinates,
// or the zero target.
func at(items []item, pt image.Point) target {
	for i := len(items) - 1; i >= 0; i-- {
		if it := items[i]; it.target.kind != toNone && !it.disabled && pt.In(it.r) {
			return it.target
		}
	}
	return target{}
}
