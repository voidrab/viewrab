package widget

import (
	"crypto/x509"
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// StatusLabel names a signature's status as the panel and the dialog show it.
func StatusLabel(s gopdfrab.Signature) string {
	switch s.Status {
	case gopdfrab.SignatureValid:
		if s.DocumentTimestamp {
			return "Valid timestamp"
		}
		return "Valid signature"
	case gopdfrab.SignatureUntrusted:
		return "Signer not trusted"
	case gopdfrab.SignatureModified:
		return "Changed after signing"
	case gopdfrab.SignatureUnsupported:
		return "Could not be checked"
	}
	return "Invalid signature"
}

// StatusColor is the colour that stands for status in pal: the OK colour for
// a valid signature, the Bad one for an invalid one, and the Warn one for the
// rest.
func StatusColor(pal theme.Palette, status gopdfrab.SignatureStatus) color.NRGBA {
	switch status {
	case gopdfrab.SignatureValid:
		return pal.OK
	case gopdfrab.SignatureInvalid:
		return pal.Bad
	}
	return pal.Warn
}

// SignerName is who signed s, as a person reads it: the common name of the
// signer's certificate, else the name the signature gives, else "Unknown
// signer".
func SignerName(s gopdfrab.Signature) string {
	if c := s.Signer; c != nil {
		if n := certName(c); n != "" {
			return n
		}
	}
	if s.Name != "" {
		return s.Name
	}
	return "Unknown signer"
}

// certName names a certificate's subject: its common name, else its
// organization, else the whole name.
func certName(c *x509.Certificate) string {
	switch {
	case c.Subject.CommonName != "":
		return c.Subject.CommonName
	case len(c.Subject.Organization) > 0:
		return c.Subject.Organization[0]
	}
	return c.Subject.String()
}

// SignedTime is when s was signed, in local time, or "" when it does not say.
func SignedTime(s gopdfrab.Signature) string {
	if s.Time.IsZero() {
		return ""
	}
	return localTime(s.Time)
}

// localTime is t in local time, to the minute.
func localTime(t time.Time) string { return t.In(time.Local).Format("2 Jan 2006, 15:04") }

// SignatureShown reports whether w shows on a page: it has an area there.
func SignatureShown(w gopdfrab.SignatureWidget) bool {
	return w.Box.X1 > w.Box.X0 && w.Box.Y1 > w.Box.Y0 && w.Page >= 0
}

// SignatureSummary sums up the statuses of sigs in a line, such as "2 valid"
// or "1 invalid · 1 not trusted", the worst first. ok reports that every
// signature is valid.
func SignatureSummary(sigs []gopdfrab.Signature) (line string, ok bool) {
	counts := map[gopdfrab.SignatureStatus]int{}
	for _, s := range sigs {
		counts[s.Status]++
	}
	words := []struct {
		status gopdfrab.SignatureStatus
		word   string
	}{
		{gopdfrab.SignatureInvalid, "invalid"},
		{gopdfrab.SignatureUnsupported, "not checked"},
		{gopdfrab.SignatureModified, "changed after signing"},
		{gopdfrab.SignatureUntrusted, "not trusted"},
		{gopdfrab.SignatureValid, "valid"},
	}
	var parts []string
	for _, w := range words {
		if n := counts[w.status]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, w.word))
		}
	}
	return strings.Join(parts, " · "), counts[gopdfrab.SignatureValid] == len(sigs)
}

// SignaturePanelActionKind says what the user asked of a SignaturePanel.
type SignaturePanelActionKind int

// Signature panel actions.
const (
	SignaturePanelNone  SignaturePanelActionKind = iota
	SignaturePanelClose                          // close the panel
	SignaturePanelOpen                           // show the details of signature Index
	SignaturePanelShow                           // show signature Index on its page
)

// SignaturePanelAction is the result of a pointer event handled by a
// SignaturePanel.
type SignaturePanelAction struct {
	Kind  SignaturePanelActionKind
	Index int
}

// SignaturePanel is the card that lists the document's signatures, each with
// its status, signer and time, the checks its status rests on, a link to where
// it shows on the page, and a click away from its details.
type SignaturePanel struct {
	Palette theme.Palette
	Face    *text.Face
	Faces   Faces

	// Name is the document's file name.
	Name string
	// Checking reports that the signatures are still being checked.
	Checking bool
	// Error is why they could not be read.
	Error string
	// Signatures are the document's.
	Signatures []gopdfrab.Signature

	scroll       int
	hover, press target
}

// NewSignaturePanel returns an empty signature panel using palette and faces.
func NewSignaturePanel(palette theme.Palette, faces Faces) *SignaturePanel {
	return &SignaturePanel{Palette: palette, Face: faces.Text, Faces: faces}
}

// layout lays out the panel at width w and returns its items and the height
// of its content.
func (p *SignaturePanel) layout(w int) ([]item, int) {
	pal := p.Palette
	b := &builder{face: p.Face, faces: p.Faces, pal: pal, x0: panelPad, x1: w - panelPad, y: panelTop}
	facts := ""
	if !p.Checking && p.Error == "" && len(p.Signatures) > 0 {
		facts, _ = SignatureSummary(p.Signatures)
	}
	b.header("Signatures", facts)
	switch {
	case p.Checking:
		b.paragraph("Checking signatures…", pal.Muted, 0)
	case p.Error != "":
		b.verdict(false, "The signatures could not be read: "+p.Error)
	case len(p.Signatures) == 0:
		b.paragraph("This document is not signed.", pal.Muted, 0)
	default:
		for i, s := range p.Signatures {
			b.signatureCard(i, s)
		}
	}
	return b.items, b.y + panelPad
}

// signatureCard adds the card of signature i: its signer and status, when and
// why it was signed, the checks its status rests on, and the link to its
// page. A click on the card opens its details.
func (b *builder) signatureCard(i int, s gopdfrab.Signature) {
	pal, f, bold, small := b.pal, b.face, b.faces.Bold, b.faces.Small
	col := StatusColor(pal, s.Status)
	top := b.y
	card := len(b.items)
	b.add(item{style: styleCard, target: target{kind: toSignature, n: i}}) // sized below
	x0, x1 := b.x0+cardPad, b.x1-cardPad
	y := top + cardPad - 2
	label := StatusLabel(s)
	lw := bold.Width(label)
	b.textIn(bold, x1-lw, y, label, col)
	b.textIn(bold, x0, y, bold.Fit(SignerName(s), x1-x0-lw-12), pal.Text)
	y += bold.Height() + 2
	var facts []string
	if t := SignedTime(s); t != "" {
		facts = append(facts, t)
	}
	if s.Reason != "" {
		facts = append(facts, s.Reason)
	}
	for _, line := range wrap(small, strings.Join(facts, " · "), x1-x0) {
		if line != "" {
			b.textIn(small, x0, y, line, pal.Muted)
			y += small.Height() + 2
		}
	}
	if len(s.Checks) > 0 {
		y += 6
		for _, c := range s.Checks {
			mark, mcol := icon.Check, pal.OK
			switch c.Result {
			case gopdfrab.SignatureFailed:
				mark, mcol = icon.Close, pal.Bad
			case gopdfrab.SignatureSkipped:
				mark, mcol = icon.Minus, pal.Faint
			}
			const m = 13
			b.add(item{r: image.Rect(x0, y+(f.Height()-m)/2, x0+m, y+(f.Height()+m)/2), style: styleIcon, icon: mark, col: mcol})
			for _, line := range wrap(small, c.Name, x1-x0-m-8) {
				b.textIn(small, x0+m+8, y+(f.Height()-small.Height())/2, line, pal.Muted)
				y += f.Height()
			}
		}
	}
	y += 8
	page := -1
	for _, w := range s.Widgets {
		if SignatureShown(w) {
			page = w.Page
			break
		}
	}
	if page >= 0 {
		b.chip(x0, y, fmt.Sprintf("p %d", page+1), target{kind: toSigPage, n: i}, false)
	} else {
		b.chip(x0, y, "not shown on a page", target{}, false)
	}
	details := "Details ›"
	b.textIn(small, x1-small.Width(details), y+(chipHeight-small.Height())/2, details, pal.Faint)
	y += chipHeight + cardPad
	b.items[card].r = image.Rect(b.x0, top, b.x1, y)
	b.y = y + cardGap
}

// Draw paints the panel into r.
func (p *SignaturePanel) Draw(c *paint.Canvas, r image.Rectangle) {
	pal := p.Palette
	Sheet(c, r, CardRadius, pal)
	items, h := p.layout(r.Dx())
	p.scroll = min(p.scroll, maxScroll(h, r.Dy()))
	c.PushClip(r.Inset(CardRadius / 3))
	defer c.PopClip()
	off := r.Min.Sub(image.Pt(0, p.scroll))
	for _, it := range items {
		drawItem(c, pal, p.Face, it, it.r.Add(off), p.hover, p.press)
	}
}

// HandlePointer applies a pointer event, given in the panel's own coordinates
// for a panel of the given size, and returns what it asks for.
func (p *SignaturePanel) HandlePointer(ev platform.PointerEvent, size image.Point) SignaturePanelAction {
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
			switch t.kind {
			case toClose:
				return SignaturePanelAction{Kind: SignaturePanelClose}
			case toSignature:
				return SignaturePanelAction{Kind: SignaturePanelOpen, Index: t.n}
			case toSigPage:
				return SignaturePanelAction{Kind: SignaturePanelShow, Index: t.n}
			}
		}
	}
	return SignaturePanelAction{}
}

// OverLink reports whether the pointer is on a page link of the panel.
func (p *SignaturePanel) OverLink() bool { return p.hover.kind == toSigPage }

// RowRect returns where the row of signature i is, in the coordinates of a
// panel of the given width scrolled to its top, or an empty rectangle.
func (p *SignaturePanel) RowRect(i, width int) image.Rectangle {
	return p.itemRect(target{kind: toSignature, n: i}, width)
}

// PageLinkRect returns where the page link of signature i is, like RowRect.
func (p *SignaturePanel) PageLinkRect(i, width int) image.Rectangle {
	return p.itemRect(target{kind: toSigPage, n: i}, width)
}

// CloseRect returns where the close button is, like RowRect.
func (p *SignaturePanel) CloseRect(width int) image.Rectangle {
	return p.itemRect(target{kind: toClose}, width)
}

func (p *SignaturePanel) itemRect(t target, width int) image.Rectangle {
	items, _ := p.layout(width)
	for _, it := range items {
		if it.target == t {
			return it.r
		}
	}
	return image.Rectangle{}
}

// Scroll moves the panel's content up by dy pixels, for a panel of the given
// size, within its content.
func (p *SignaturePanel) Scroll(dy float64, size image.Point) {
	_, h := p.layout(size.X)
	p.scroll = max(0, min(p.scroll+int(dy), maxScroll(h, size.Y)))
}

// ScrollOffset returns how far the panel's content is scrolled up.
func (p *SignaturePanel) ScrollOffset() int { return p.scroll }

// ScrollToTop shows the top of the panel's content.
func (p *SignaturePanel) ScrollToTop() { p.scroll = 0 }
