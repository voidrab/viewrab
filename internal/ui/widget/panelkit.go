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

// The item machinery the side panels share: each lays itself out as a list of
// items, from the top down, which it draws and hit-tests.

// targetKind is what clicking an item of the panel does.
type targetKind uint8

const (
	toNone targetKind = iota
	toClose
	toProfile
	toVerify
	toConvert
	toCancel
	toIssue
	toPage
	toOpen
	toSignature // a signature's row
	toSigPage   // the link to a signature's page
	toCert      // a certificate of the chain
)

// target is what an item does when clicked: a kind, with the index of the
// profile, issue or page, or the path to open.
type target struct {
	kind targetKind
	n    int
	path string
}

// itemStyle is how an item is drawn.
type itemStyle uint8

const (
	styleText    itemStyle = iota // a line of text
	styleButton                   // a bordered button
	stylePrimary                  // a button in the accent colour
	styleSelect                   // the profile drop-down
	styleLink                     // a page link in the accent colour
	styleRow                      // the clickable band of an issue's summary
	styleIcon                     // an icon, washed when hovered if clickable
	styleRule                     // a dividing line
	styleBold                     // a line in the bold face, which the dialog draws itself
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
}

// builder lays out the panel's items from the top down.
type builder struct {
	face   *text.Face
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

// paragraph adds s wrapped to the content's width less indent.
func (b *builder) paragraph(s string, col color.NRGBA, indent int) {
	for _, line := range wrap(b.face, s, b.x1-b.x0-indent) {
		b.text(b.x0+indent, b.y, line, col)
		b.y += b.lineHeight()
	}
}

// button adds a button at x on the current line and returns the x after it.
func (b *builder) button(x int, label string, style itemStyle, t target, disabled bool) int {
	w := b.face.Width(label) + 16
	b.add(item{r: image.Rect(x, b.y, x+w, b.y+panelControl), style: style, text: label, target: t, disabled: disabled})
	return x + w + 6
}

// buttonWidth returns the width of a button labelled label, with the gap
// after it.
func (b *builder) buttonWidth(label string) int { return b.face.Width(label) + 16 + 6 }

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

// rule adds a dividing line across the content.
func (b *builder) rule() {
	b.add(item{r: image.Rect(b.x0, b.y, b.x1, b.y+1), style: styleRule})
	b.y++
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
	case styleRule:
		c.Fill(r, pal.Border)
	case styleRow:
		wash()
	case styleIcon:
		wash()
		icon.Draw(c, r.Inset(r.Dx()/8), it.icon, it.col, 2)
	case styleLink:
		face.Draw(c, r.Min.X, r.Min.Y, it.text, pal.Accent)
		if hovered {
			c.Fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), pal.Accent)
		}
	case stylePrimary, styleButton, styleSelect:
		// A primary button is outlined and labelled in the accent colour.
		fg, border := pal.Text, pal.Border
		if it.style == stylePrimary {
			fg, border = pal.Accent, pal.Accent
		}
		if it.disabled {
			fg, border = dim(fg), dim(border)
		}
		wash()
		c.StrokeRound(r, theme.Radius, 1, border)
		if it.style != styleSelect {
			centred(fg)
			return
		}
		face.Draw(c, r.Min.X+8, r.Min.Y+(r.Dy()-face.Height())/2, it.text, fg)
		cy := r.Min.Y + (r.Dy()-chevronSize)/2
		icon.Draw(c, image.Rect(r.Max.X-6-chevronSize, cy, r.Max.X-6, cy+chevronSize), icon.Chevron, pal.Muted, 2)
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
