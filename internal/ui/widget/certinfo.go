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

// Certificate popover geometry, in pixels.
const (
	certWidth  = 420 // the card, at most
	certNarrow = 280 // the card, at least
	certPad    = 20
	certLabel  = 96             // the column of a detail's label
	certGap    = 18             // above a section's heading
	certBeside = 14             // between the card and what it is anchored to
	certTop    = BarHeight + 12 // the least room above the card, clear of the bar
	certMargin = 16             // the least room around it otherwise
	certDot    = 8              // the status dot of the headline
)

// CertDialog is the popover that shows one signature: its status, who signed
// and when, the checks the status rests on, and the certificates of its
// chain, each of which opens to show its fields. It opens beside its anchor,
// such as the signature's field, and while it is open it is drawn over
// everything else and takes every pointer and key event. Its coordinates are
// the window's.
type CertDialog struct {
	Palette theme.Palette
	// Face sets the body text, and Faces the rest.
	Face  *text.Face
	Faces Faces
	// Anchor is what the card opens beside, or empty for the middle of the
	// window.
	Anchor image.Rectangle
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

// NewCertDialog returns a closed dialog drawing its text with faces.
func NewCertDialog(palette theme.Palette, faces Faces) *CertDialog {
	return &CertDialog{Palette: palette, Face: faces.Text, Faces: faces, cert: -1}
}

// Show opens the dialog on s beside anchor, or in the middle of the window
// if anchor is empty, with the chain's certificates closed.
func (d *CertDialog) Show(s gopdfrab.Signature, anchor image.Rectangle) {
	d.Open, d.Signature, d.Anchor, d.cert, d.scroll = true, s, anchor, -1, 0
	d.hover, d.press = target{}, target{}
}

// Close closes the dialog.
func (d *CertDialog) Close() { d.Open, d.hover, d.press = false, target{}, target{} }

// OverLink reports whether the pointer is on something the open dialog lets
// the user click, other than its close button.
func (d *CertDialog) OverLink() bool { return d.Open && d.hover.kind == toCert }

// card returns where the card goes in window, and the height of its content.
// Beside its anchor, it goes right of it if there is room and left of it if
// not, its top level with the anchor's, as far as the window allows; with no
// room either side, below it or above it; with no room there either, or no
// anchor, it goes in the middle.
func (d *CertDialog) card(window image.Rectangle) (card image.Rectangle, items []item, h int) {
	w := max(min(certWidth, window.Dx()-2*certMargin), certNarrow)
	items, h = d.layout(w)
	top := window.Min.Y + certTop
	if window.Dy() < 2*certTop+120 {
		top = window.Min.Y + certMargin
	}
	ch := min(h, max(window.Max.Y-certMargin-top, 120))
	x := window.Min.X + max((window.Dx()-w)/2, 0)
	y := top + max((window.Max.Y-certMargin-top-ch)/2, 0)
	if a := d.Anchor; !a.Empty() {
		switch {
		case a.Max.X+certBeside+w <= window.Max.X-certMargin:
			x = a.Max.X + certBeside
		case a.Min.X-certBeside-w >= window.Min.X+certMargin:
			x = a.Min.X - certBeside - w
		default:
			// No room beside it: below it, or above it, centred on it and
			// kept in the window.
			x = max(window.Min.X+certMargin, min((a.Min.X+a.Max.X-w)/2, window.Max.X-certMargin-w))
			switch {
			case a.Max.Y+certBeside+ch <= window.Max.Y-certMargin:
				y = a.Max.Y + certBeside
			case a.Min.Y-certBeside-ch >= top:
				y = a.Min.Y - certBeside - ch
			default:
				x = window.Min.X + max((window.Dx()-w)/2, 0)
			}
			return image.Rect(x, y, x+w, y+ch), items, h
		}
		y = max(top, min(a.Min.Y, window.Max.Y-certMargin-ch))
	}
	return image.Rect(x, y, x+w, y+ch), items, h
}

// certCloseRect returns where the close button is on card.
func certCloseRect(card image.Rectangle) image.Rectangle {
	return image.Rect(card.Max.X-14-panelClose, card.Min.Y+14, card.Max.X-14, card.Min.Y+14+panelClose)
}

// layout lays the content out on a card of width w and returns its items, in
// the card's coordinates scrolled to its top, and the content's height.
func (d *CertDialog) layout(w int) ([]item, int) {
	pal, s := d.Palette, d.Signature
	f := d.Faces
	b := &builder{face: d.Face, faces: f, pal: pal, x0: certPad, x1: w - certPad, y: certPad}
	col := StatusColor(pal, s.Status)

	// The headline: the status after its dot, in its colour; the signer,
	// large, and their organisation; and what the status means.
	sh := f.Small.Height()
	dy := b.y + (sh-certDot)/2
	b.add(item{r: image.Rect(b.x0, dy, b.x0+certDot, dy+certDot), style: styleDot, col: col})
	b.textIn(f.Bold, b.x0+certDot+8, b.y+(sh-f.Bold.Height())/2, StatusLabel(s), col)
	b.y += sh + 8
	title := f.Title
	b.textIn(title, b.x0, b.y, title.Fit(SignerName(s), b.x1-b.x0-panelClose), pal.Text)
	b.y += title.Height() + 2
	if c := s.Signer; c != nil && len(c.Subject.Organization) > 0 && c.Subject.Organization[0] != "" && c.Subject.Organization[0] != SignerName(s) {
		b.textIn(f.Small, b.x0, b.y, f.Small.Fit(c.Subject.Organization[0], b.x1-b.x0), pal.Muted)
		b.y += sh + 2
	}
	b.y += 6
	b.paragraphIn(f.Small, statusSentence(s), pal.Muted, b.x0, 2)

	if len(s.Checks) > 0 {
		b.heading("Checks")
		for _, c := range s.Checks {
			b.check(c)
		}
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

	chain := s.Chain
	if len(chain) == 0 && s.Signer != nil {
		chain = []*x509.Certificate{s.Signer}
	}
	if len(chain) > 0 {
		b.heading("Certificate chain")
		for i, c := range chain {
			d.certRow(b, i, c, len(chain))
		}
	}
	return b.items, b.y + certPad
}

// heading adds a section's heading.
func (b *builder) heading(s string) {
	b.y += certGap
	b.textIn(b.faces.Small, b.x0, b.y, strings.ToUpper(s), b.pal.Faint)
	b.y += b.faces.Small.Height() + 8
}

// detail adds a labelled value, wrapped beside its label, unless the value
// is empty.
func (b *builder) detail(label, value string) {
	if value == "" {
		return
	}
	f := b.faces.Small
	b.textIn(f, b.x0, b.y, label, b.pal.Muted)
	for _, line := range wrap(f, value, b.x1-b.x0-certLabel) {
		b.textIn(f, b.x0+certLabel, b.y, line, b.pal.Text)
		b.y += f.Height() + 3
	}
	b.y += 3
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
	const m = 14
	b.mark(mark, col, m, b.face.Height())
	x := b.x0 + m + 10
	for _, line := range wrap(b.face, c.Name, b.x1-x) {
		b.text(x, b.y, line, b.pal.Text)
		b.y += b.lineHeight()
	}
	for _, line := range wrap(b.faces.Small, c.Detail, b.x1-x) {
		if line == "" {
			continue
		}
		b.textIn(b.faces.Small, x, b.y, line, b.pal.Muted)
		b.y += b.faces.Small.Height() + 2
	}
	b.y += 6
}

// certRow adds certificate i of a chain of n: a row naming it and its role,
// which opens to show its fields when it is the open one.
func (d *CertDialog) certRow(b *builder, i int, c *x509.Certificate, n int) {
	pal, f := d.Palette, d.Face
	top := b.y
	row := len(b.items)
	b.add(item{style: styleCard, target: target{kind: toCert, n: i}, on: d.cert == i})
	b.y += 10
	chevron := icon.Next
	if d.cert == i {
		chevron = icon.Down
	}
	// The chain reads down from the signer to the root, each step towards
	// the root indented a little further.
	in := min(i, 3) * 12
	x0, x1 := b.x0+12+in, b.x1-12
	cy := b.y + (f.Height()-chevronSize)/2
	b.add(item{r: image.Rect(x0, cy, x0+chevronSize, cy+chevronSize), style: styleIcon, icon: chevron, col: pal.Faint})
	x := x0 + chevronSize + 8
	role := certRole(i, n, c)
	sw := d.Faces.Small.Width(role)
	b.text(x, b.y, f.Fit(certName(c), x1-x-sw-12), pal.Text)
	b.textIn(d.Faces.Small, x1-sw, b.y+(f.Height()-d.Faces.Small.Height())/2, role, pal.Faint)
	b.y += f.Height() + 10
	if d.cert != i {
		b.items[row].r = image.Rect(b.x0, top, b.x1, b.y)
		b.y += cardGap
		return
	}
	save0, save1 := b.x0, b.x1
	b.x0, b.x1 = x0, x1
	defer func() {
		b.x0, b.x1 = save0, save1
		b.y += 6
		b.items[row].r = image.Rect(b.x0, top, b.x1, b.y)
		b.y += cardGap
	}()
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
	if d.Anchor.Empty() {
		c.Fill(window, aboutScrim)
	}
	Sheet(c, card, CardRadius, pal)
	c.PushClip(card.Inset(CardRadius / 3))
	off := card.Min.Sub(image.Pt(0, d.scroll))
	for _, it := range items {
		drawItem(c, pal, d.Face, it, it.r.Add(off), d.hover, d.press)
	}
	c.PopClip()
	// The close button stays put while the content scrolls.
	cr := certCloseRect(card)
	fg := pal.Muted
	if d.hover.kind == toClose {
		c.FillRound(cr, cr.Dy()/2, pal.Hover)
		fg = pal.Text
	}
	icon.Draw(c, cr.Inset((panelClose-toolIcon)/2), icon.Close, fg, 1.6)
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
