package widget

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// Certificate dialog geometry, in pixels.
const (
	certWidth  = 560 // the card, at most
	certNarrow = 280 // the card, at least
	certPad    = 20
	certLabel  = 116 // the column of a detail's label
	certMark   = 22  // the status mark beside the headline
	certGap    = 14  // above a section's heading
)

// CertDialog is the dialog that shows one signature: its status, who signed
// and when, the checks the status rests on, and the certificates of its
// chain, each of which opens to show its fields. While it is open it is drawn
// over everything else, on a dimmed window, and takes every pointer and key
// event. Its coordinates are the window's.
type CertDialog struct {
	Palette           theme.Palette
	Face, Small, Bold *text.Face
	// Open is set while the dialog shows.
	Open bool
	// Signature is the signature shown.
	Signature gopdfrab.Signature
	// Now is the time certificates are judged expired by; zero means the
	// current time.
	Now time.Time

	cert         int // the certificate of the chain shown open, or -1
	scroll       int
	hover, press target
	swallow      bool // the release of the press that closed the dialog is still to come
}

// NewCertDialog returns a closed dialog drawing its text with face, small and
// bold.
func NewCertDialog(palette theme.Palette, face, small, bold *text.Face) *CertDialog {
	return &CertDialog{Palette: palette, Face: face, Small: small, Bold: bold, cert: -1}
}

// Show opens the dialog on s, with the signer's certificate open.
func (d *CertDialog) Show(s gopdfrab.Signature) {
	d.Open, d.Signature, d.cert, d.scroll = true, s, 0, 0
	d.hover, d.press = target{}, target{}
}

// Close closes the dialog.
func (d *CertDialog) Close() { d.Open, d.hover, d.press = false, target{}, target{} }

// OverLink reports whether the pointer is on something the open dialog lets
// the user click, other than its close button.
func (d *CertDialog) OverLink() bool { return d.Open && d.hover.kind == toCert }

// card returns where the card goes in window, and the height of its content.
func (d *CertDialog) card(window image.Rectangle) (card image.Rectangle, items []item, h int) {
	w := max(min(certWidth, window.Dx()-2*aboutMargin), certNarrow)
	items, h = d.layout(w)
	ch := min(h, max(window.Dy()-2*aboutMargin, 120))
	x := window.Min.X + max((window.Dx()-w)/2, 0)
	y := window.Min.Y + max((window.Dy()-ch)/2, 0)
	return image.Rect(x, y, x+w, y+ch), items, h
}

// certCloseRect returns where the close button is on card.
func certCloseRect(card image.Rectangle) image.Rectangle {
	return image.Rect(card.Max.X-8-aboutClose, card.Min.Y+8, card.Max.X-8, card.Min.Y+8+aboutClose)
}

// layout lays the content out on a card of width w and returns its items, in
// the card's coordinates scrolled to its top, and the content's height.
func (d *CertDialog) layout(w int) ([]item, int) {
	pal, s := d.Palette, d.Signature
	b := &builder{face: d.Face, pal: pal, x0: certPad, x1: w - certPad, y: certPad}
	col := StatusColor(pal, s.Status)

	// The headline: the status, beside its mark, in its colour and bold.
	bh := d.Bold.Height()
	b.mark(statusIcon(s.Status), col, certMark, bh)
	hx := b.x0 + certMark + 10
	b.add(item{r: image.Rect(hx, b.y, hx+d.Bold.Width(StatusLabel(s)), b.y+bh), text: StatusLabel(s), col: col, style: styleBold})
	b.y += bh + 6
	b.text(hx, b.y, d.Face.Fit(SignerName(s), b.x1-hx), pal.Text)
	b.y += b.lineHeight()
	if c := s.Signer; c != nil && len(c.Subject.Organization) > 0 && c.Subject.Organization[0] != SignerName(s) {
		b.text(hx, b.y, d.Face.Fit(c.Subject.Organization[0], b.x1-hx), pal.Muted)
		b.y += b.lineHeight()
	}
	b.y += 4
	for _, line := range wrap(d.Face, statusSentence(s), b.x1-hx) {
		b.text(hx, b.y, line, pal.Muted)
		b.y += b.lineHeight()
	}

	b.heading("Signature")
	b.detail("Signed", signedWhen(s))
	b.detail("Reason", s.Reason)
	b.detail("Location", s.Location)
	b.detail("Contact", s.ContactInfo)
	if s.Name != "" && s.Name != SignerName(s) {
		b.detail("Name given", s.Name)
	}
	b.detail("Field", s.Field)
	if s.Certifies > 0 {
		b.detail("Certifies", certifies(s.Certifies))
	}
	if s.Revision > 0 && s.Revisions > 0 {
		b.detail("Revision", fmt.Sprintf("%d of %d", s.Revision, s.Revisions))
	}
	b.detail("Format", s.SubFilter)

	if len(s.Checks) > 0 {
		b.heading("Checks")
		for _, c := range s.Checks {
			b.check(c)
		}
	}

	chain := s.Chain
	if len(chain) == 0 && s.Signer != nil {
		chain = []*x509.Certificate{s.Signer}
	}
	if len(chain) > 0 {
		b.heading("Certificates")
		b.rule()
		for i, c := range chain {
			d.certRow(b, i, c, len(chain))
			b.rule()
		}
	}
	return b.items, b.y + certPad
}

// heading adds a section's heading.
func (b *builder) heading(s string) {
	b.y += certGap
	b.text(b.x0, b.y, s, b.pal.Text)
	b.y += b.lineHeight() + 4
}

// detail adds a labelled value, wrapped beside its label, unless the value
// is empty.
func (b *builder) detail(label, value string) {
	if value == "" {
		return
	}
	b.text(b.x0, b.y, label, b.pal.Muted)
	for _, line := range wrap(b.face, value, b.x1-b.x0-certLabel) {
		b.text(b.x0+certLabel, b.y, line, b.pal.Text)
		b.y += b.lineHeight()
	}
	b.y += 2
}

// check adds one of the checks: its result's mark, its name and its detail.
func (b *builder) check(c gopdfrab.SignatureCheck) {
	mark, col := icon.Check, b.pal.OK
	switch c.Result {
	case gopdfrab.SignatureFailed:
		mark, col = icon.Close, b.pal.Bad
	case gopdfrab.SignatureSkipped:
		mark, col = icon.Minus, b.pal.Muted
	}
	b.mark(mark, col, panelMark, b.face.Height())
	x := b.x0 + panelMark + 8
	b.text(x, b.y, c.Name, b.pal.Text)
	b.y += b.lineHeight()
	for _, line := range wrap(b.face, c.Detail, b.x1-x) {
		b.text(x, b.y, line, b.pal.Muted)
		b.y += b.lineHeight()
	}
	b.y += 4
}

// certRow adds certificate i of a chain of n: a row naming it and its role,
// which opens to show its fields when it is the open one.
func (d *CertDialog) certRow(b *builder, i int, c *x509.Certificate, n int) {
	pal, f := d.Palette, d.Face
	top := b.y
	row := len(b.items)
	b.add(item{style: styleRow, target: target{kind: toCert, n: i}})
	b.y += issuePad
	chevron := icon.Next
	if d.cert == i {
		chevron = icon.Down
	}
	cy := b.y + (f.Height()-chevronSize)/2
	b.add(item{r: image.Rect(b.x0, cy, b.x0+chevronSize, cy+chevronSize), style: styleIcon, icon: chevron, col: pal.Faint})
	x := b.x0 + chevronSize + 8
	role := certRole(i, n, c)
	b.text(x, b.y, f.Fit(certName(c), b.x1-x-f.Width(role)-12), pal.Text)
	b.text(b.x1-f.Width(role), b.y, role, pal.Muted)
	b.y += f.Height() + issuePad
	b.items[row].r = image.Rect(b.x0-6, top, b.x1+6, b.y)
	if d.cert != i {
		return
	}
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	b.y += 4
	b.detail("Subject", c.Subject.String())
	b.detail("Issuer", c.Issuer.String())
	b.detail("Serial", colonHex(c.SerialNumber.Bytes()))
	b.detail("Valid from", localTime(c.NotBefore))
	until := localTime(c.NotAfter)
	if now.After(c.NotAfter) {
		until += " (expired)"
	}
	b.detail("Valid until", until)
	b.detail("Key", keyName(c))
	b.detail("Key usage", keyUsage(c))
	if len(c.EmailAddresses) > 0 {
		b.detail("Email", strings.Join(c.EmailAddresses, ", "))
	}
	sum := sha256.Sum256(c.Raw)
	b.detail("SHA-256", colonHex(sum[:]))
	b.y += 4
}

// certRole names the part certificate i plays in a chain of n.
func certRole(i, n int, c *x509.Certificate) string {
	switch {
	case i == 0:
		return "signer"
	case i == n-1 && c.Subject.String() == c.Issuer.String():
		return "root"
	}
	return "intermediate"
}

// statusSentence explains the status of s in a sentence.
func statusSentence(s gopdfrab.Signature) string {
	switch s.Status {
	case gopdfrab.SignatureValid:
		if !s.CoversDocument {
			return "The signature is valid. The document was signed again or extended later, without changing what was signed."
		}
		return "The document has not been changed since it was signed, and the signer's certificate is trusted."
	case gopdfrab.SignatureUntrusted:
		return "The document has not been changed since it was signed, but the signer's certificate is not trusted."
	case gopdfrab.SignatureModified:
		return "The signature is intact, but the document was changed after it was signed."
	case gopdfrab.SignatureUnsupported:
		return "The signature could not be checked."
	}
	return "The signature does not match the document: what was signed has been changed, or the signature is broken."
}

// signedWhen says when s was signed and how the time is known.
func signedWhen(s gopdfrab.Signature) string {
	t := SignedTime(s)
	switch {
	case t == "":
		return ""
	case s.TimeSource == gopdfrab.SignatureTimeFromTimestamp && s.Timestamp != nil && s.Timestamp.Trusted:
		return t + " (trusted timestamp)"
	case s.TimeSource == gopdfrab.SignatureTimeFromTimestamp:
		return t + " (timestamp)"
	}
	return t + " (signer's clock)"
}

// certifies says what a certification signature permits.
func certifies(p int) string {
	switch p {
	case 1:
		return "No changes are permitted."
	case 3:
		return "Filling in forms, signing and annotating are permitted."
	}
	return "Filling in forms and signing are permitted."
}

// keyName names the public key of c, such as "RSA 2048-bit" or "ECDSA P-256".
func keyName(c *x509.Certificate) string {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d-bit", k.Size()*8)
	case *ecdsa.PublicKey:
		return "ECDSA " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return c.PublicKeyAlgorithm.String()
}

// keyUsage lists what c's key may be used for.
func keyUsage(c *x509.Certificate) string {
	names := []struct {
		u    x509.KeyUsage
		name string
	}{
		{x509.KeyUsageDigitalSignature, "digital signature"}, {x509.KeyUsageContentCommitment, "non-repudiation"},
		{x509.KeyUsageKeyEncipherment, "key encipherment"}, {x509.KeyUsageDataEncipherment, "data encipherment"},
		{x509.KeyUsageKeyAgreement, "key agreement"}, {x509.KeyUsageCertSign, "certificate signing"},
		{x509.KeyUsageCRLSign, "CRL signing"},
	}
	var out []string
	for _, n := range names {
		if c.KeyUsage&n.u != 0 {
			out = append(out, n.name)
		}
	}
	return strings.Join(out, ", ")
}

// colonHex writes b as pairs of hex digits separated by colons.
func colonHex(b []byte) string {
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = fmt.Sprintf("%02X", c)
	}
	return strings.Join(parts, ":")
}

// Draw paints the dialog over window if it is open.
func (d *CertDialog) Draw(c *paint.Canvas, window image.Rectangle) {
	if !d.Open {
		return
	}
	pal := d.Palette
	card, items, h := d.card(window)
	d.scroll = min(d.scroll, maxScroll(h, card.Dy()))
	c.Fill(window, aboutScrim)
	c.Shadow(card, aboutRadius, 2, menuShadow)
	c.FillRound(card, aboutRadius, pal.Raised)
	c.StrokeRound(card, aboutRadius, 1, pal.Border)
	c.PushClip(card.Inset(1))
	off := card.Min.Sub(image.Pt(0, d.scroll))
	for _, it := range items {
		r := it.r.Add(off)
		if it.style == styleBold {
			d.Bold.Draw(c, r.Min.X, r.Min.Y, it.text, it.col)
			continue
		}
		drawItem(c, pal, d.Face, it, r, d.hover, d.press)
	}
	c.PopClip()
	// The close button stays put while the content scrolls.
	cr := certCloseRect(card)
	fg := pal.Muted
	if d.hover.kind == toClose {
		c.FillRound(cr, theme.Radius, pal.Hover)
		fg = pal.Text
	}
	icon.Draw(c, cr.Inset((aboutClose-toolIcon)/2), icon.Close, fg, 1.6)
}

// hit returns the target at p, in window coordinates.
func (d *CertDialog) hit(p image.Point, window image.Rectangle) target {
	card, items, _ := d.card(window)
	switch {
	case p.In(certCloseRect(card)):
		return target{kind: toClose}
	case !p.In(card):
		return target{}
	}
	return at(items, p.Sub(card.Min).Add(image.Pt(0, d.scroll)))
}

// HandlePointer applies ev to the dialog, which is laid out in window. While
// the dialog is open it takes every event: a click on a certificate opens or
// closes its fields, a click on the close button closes the dialog, and a
// press outside the card closes it too. It also takes the release of the press
// that closed it. It reports whether the event was the dialog's.
func (d *CertDialog) HandlePointer(ev platform.PointerEvent, window image.Rectangle) bool {
	if !d.Open {
		if d.swallow && ev.Kind == platform.Release {
			d.swallow = false
			return true
		}
		return false
	}
	p := image.Pt(int(ev.X), int(ev.Y))
	t := d.hit(p, window)
	switch ev.Kind {
	case platform.Move, platform.Enter:
		d.hover = t
	case platform.Leave:
		d.hover = target{}
	case platform.Press:
		card, _, _ := d.card(window)
		if !p.In(card) {
			d.Close()
			d.swallow = true
			break
		}
		if ev.Button == platform.Left {
			d.press = t
		}
	case platform.Release:
		pressed := d.press
		d.press = target{}
		if ev.Button != platform.Left || pressed.kind == toNone || pressed != t {
			break
		}
		switch t.kind {
		case toClose:
			d.Close()
		case toCert:
			if d.cert == t.n {
				d.cert = -1
			} else {
				d.cert = t.n
			}
		}
	}
	return true
}

// Scroll moves the open dialog's content up by dy pixels, within its content,
// for a dialog laid out in window.
func (d *CertDialog) Scroll(dy float64, window image.Rectangle) {
	card, _, h := d.card(window)
	d.scroll = max(0, min(d.scroll+int(dy), maxScroll(h, card.Dy())))
}

// HandleKey applies a key press while the dialog is open: Escape closes it,
// and the arrow and page keys scroll it.
func (d *CertDialog) HandleKey(ev platform.KeyEvent, window image.Rectangle) {
	if !ev.Down {
		return
	}
	switch ev.Key {
	case platform.KeyEscape:
		d.Close()
	case platform.KeyUp:
		d.Scroll(-40, window)
	case platform.KeyDown:
		d.Scroll(40, window)
	case platform.KeyPageUp:
		d.Scroll(-float64(window.Dy())/2, window)
	case platform.KeyPageDown:
		d.Scroll(float64(window.Dy())/2, window)
	}
}

// CardRect returns where the dialog's card is in window.
func (d *CertDialog) CardRect(window image.Rectangle) image.Rectangle {
	card, _, _ := d.card(window)
	return card
}

// CertRowRect returns where the row of certificate i is in window, scrolled
// as the dialog is, or an empty rectangle.
func (d *CertDialog) CertRowRect(i int, window image.Rectangle) image.Rectangle {
	card, items, _ := d.card(window)
	for _, it := range items {
		if it.target == (target{kind: toCert, n: i}) {
			return it.r.Add(card.Min).Sub(image.Pt(0, d.scroll))
		}
	}
	return image.Rectangle{}
}
