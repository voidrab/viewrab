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

// statusIcon is the mark that stands for status.
func statusIcon(status gopdfrab.SignatureStatus) icon.Icon {
	switch status {
	case gopdfrab.SignatureValid:
		return icon.Check
	case gopdfrab.SignatureInvalid:
		return icon.Close
	}
	return icon.Alert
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

// SignaturePanel is the panel at the right of the content that lists the
// document's signatures, each with its status, signer and time, a link to
// where it shows on the page, and a click away from its details.
type SignaturePanel struct {
	Palette theme.Palette
	Face    *text.Face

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

// NewSignaturePanel returns an empty signature panel using palette and face.
func NewSignaturePanel(palette theme.Palette, face *text.Face) *SignaturePanel {
	return &SignaturePanel{Palette: palette, Face: face}
}

// sigRowPad is the room above and below a signature's row.
const sigRowPad = 8

// layout lays out the panel at width w and returns its items and the height
// of its content.
func (p *SignaturePanel) layout(w int) ([]item, int) {
	pal := p.Palette
	b := &builder{face: p.Face, pal: pal, x0: panelPad, x1: w - panelPad, y: panelTop}
	h := p.Face.Height()

	b.text(b.x0, b.y+(panelClose-h)/2, "Signatures", pal.Muted)
	b.add(item{r: image.Rect(b.x1-panelClose+4, b.y, b.x1+4, b.y+panelClose), style: styleIcon, icon: icon.Close, col: pal.Muted, target: target{kind: toClose}})
	b.y += panelClose + 6
	if p.Name != "" {
		b.text(b.x0, b.y, p.Face.Fit(p.Name, b.x1-b.x0), pal.Text)
		b.y += b.lineHeight() + 8
	}
	switch {
	case p.Checking:
		b.paragraph("Checking signatures…", pal.Muted, 0)
	case p.Error != "":
		b.verdict(false, "The signatures could not be read: "+p.Error)
	case len(p.Signatures) == 0:
		b.paragraph("This document is not signed.", pal.Muted, 0)
	default:
		line, ok := SignatureSummary(p.Signatures)
		b.verdict(ok, plural(len(p.Signatures), "signature", "signatures")+": "+line)
		b.y += 10
		b.rule()
		for i, s := range p.Signatures {
			b.signatureRow(i, s)
			b.rule()
		}
		b.y += 10
		b.paragraph("Signers are trusted by the system's certificates and the EU trusted lists. Revocation is checked only against the data the document carries.", pal.Faint, 0)
	}
	return b.items, b.y + panelPad
}

// signatureRow adds the row of signature i: its mark, its signer, its time
// and reason, and its status beside the link to its page.
func (b *builder) signatureRow(i int, s gopdfrab.Signature) {
	pal, f := b.pal, b.face
	col := StatusColor(pal, s.Status)
	top := b.y
	b.y += sigRowPad
	row := len(b.items)
	b.add(item{style: styleRow, target: target{kind: toSignature, n: i}}) // sized below
	x := b.x0 + panelMark + 8
	h := f.Height()
	b.mark(statusIcon(s.Status), col, panelMark, h)
	b.text(x, b.y, f.Fit(SignerName(s), b.x1-x), pal.Text)
	b.y += b.lineHeight()
	var facts []string
	if t := SignedTime(s); t != "" {
		facts = append(facts, t)
	}
	if s.Reason != "" {
		facts = append(facts, s.Reason)
	}
	for _, line := range wrap(f, strings.Join(facts, " · "), b.x1-x) {
		if line != "" {
			b.text(x, b.y, line, pal.Muted)
			b.y += b.lineHeight()
		}
	}
	label := StatusLabel(s)
	b.text(x, b.y, f.Fit(label, b.x1-x-f.Width("invisible")-8), col)
	where := "invisible"
	page := -1
	for _, w := range s.Widgets {
		if SignatureShown(w) {
			page = w.Page
			break
		}
	}
	if page >= 0 {
		where = fmt.Sprintf("p. %d", page+1)
		b.add(item{r: image.Rect(b.x1-f.Width(where), b.y, b.x1, b.y+h), style: styleLink, text: where, target: target{kind: toSigPage, n: i}})
	} else {
		b.text(b.x1-f.Width(where), b.y, where, pal.Faint)
	}
	b.y += h + sigRowPad
	b.items[row].r = image.Rect(b.x0-6, top, b.x1+6, b.y)
}

// Draw paints the panel into r.
func (p *SignaturePanel) Draw(c *paint.Canvas, r image.Rectangle) {
	pal := p.Palette
	c.Fill(r, pal.Chrome)
	c.Fill(image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), pal.Border)
	items, h := p.layout(r.Dx())
	p.scroll = min(p.scroll, maxScroll(h, r.Dy()))
	c.PushClip(r)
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
