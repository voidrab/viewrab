package widget

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"image"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// testCert returns a certificate for name, issued by issuer or, if that is
// nil, by itself.
func testCert(t *testing.T, name string, issuer *x509.Certificate, notAfter time.Time) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name, Organization: []string{"Example Org"}},
		NotBefore: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, EmailAddresses: []string{"someone@example.com"},
	}
	// The widgets only show certificates, so a child names its issuer but
	// signs itself.
	parent := tmpl
	if issuer != nil {
		parent = &x509.Certificate{Subject: issuer.Subject}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// testSignatures returns a valid visible signature with a two-certificate
// chain, and an invalid invisible one.
func testSignatures(t *testing.T) []gopdfrab.Signature {
	t.Helper()
	root := testCert(t, "Example Root", nil, time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC))
	signer := testCert(t, "Alice Example", root, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	return []gopdfrab.Signature{
		{
			Field: "Approval", Name: "Alice", Reason: "I approve", Location: "Vienna",
			Time: time.Date(2025, 6, 7, 8, 9, 0, 0, time.UTC), TimeSource: gopdfrab.SignatureTimeFromSigner,
			SubFilter: "ETSI.CAdES.detached", Revision: 1, Revisions: 2, Signer: signer,
			Chain: []*x509.Certificate{signer, root}, Status: gopdfrab.SignatureValid,
			Widgets: []gopdfrab.SignatureWidget{{Page: 2, Box: gopdfrab.Rect{X0: 10, Y0: 10, X1: 100, Y1: 40}}},
			Checks: []gopdfrab.SignatureCheck{
				{Name: gopdfrab.SignatureCheckIntegrity, Result: gopdfrab.SignaturePassed, Detail: "The signed bytes are unchanged."},
				{Name: gopdfrab.SignatureCheckRevocation, Result: gopdfrab.SignatureSkipped, Detail: "Not checked."},
			},
		},
		{
			Field: "Review", Name: "Mallory", Status: gopdfrab.SignatureInvalid, Widgets: []gopdfrab.SignatureWidget{{Page: 0}},
			Checks: []gopdfrab.SignatureCheck{{Name: gopdfrab.SignatureCheckIntegrity, Result: gopdfrab.SignatureFailed, Detail: "Changed."}},
		},
	}
}

func newSignaturePanel(t *testing.T) *SignaturePanel {
	t.Helper()
	face, err := text.Mono().Face(theme.FontSize, false)
	if err != nil {
		t.Fatal(err)
	}
	p := NewSignaturePanel(palette, face)
	p.Name = "contract.pdf"
	return p
}

func panelTexts(items []item) string {
	var out []string
	for _, it := range items {
		if it.text != "" {
			out = append(out, it.text)
		}
	}
	return strings.Join(out, " ")
}

func TestSignatureHelpers(t *testing.T) {
	sigs := testSignatures(t)
	if got := SignerName(sigs[0]); got != "Alice Example" {
		t.Errorf("SignerName = %q", got)
	}
	if got := SignerName(sigs[1]); got != "Mallory" {
		t.Errorf("SignerName without a certificate = %q", got)
	}
	if got := SignerName(gopdfrab.Signature{}); got != "Unknown signer" {
		t.Errorf("SignerName of nothing = %q", got)
	}
	line, ok := SignatureSummary(sigs)
	if line != "1 invalid · 1 valid" || ok {
		t.Errorf("SignatureSummary = %q, %v", line, ok)
	}
	if line, ok := SignatureSummary(sigs[:1]); line != "1 valid" || !ok {
		t.Errorf("SignatureSummary of a valid one = %q, %v", line, ok)
	}
	for status, want := range map[gopdfrab.SignatureStatus]string{
		gopdfrab.SignatureValid: "Valid signature", gopdfrab.SignatureUntrusted: "Signer not trusted",
		gopdfrab.SignatureModified: "Changed after signing", gopdfrab.SignatureUnsupported: "Could not be checked",
		gopdfrab.SignatureInvalid: "Invalid signature",
	} {
		if got := StatusLabel(gopdfrab.Signature{Status: status}); got != want {
			t.Errorf("StatusLabel(%v) = %q, want %q", status, got, want)
		}
	}
	if StatusLabel(gopdfrab.Signature{DocumentTimestamp: true}) != "Valid timestamp" {
		t.Error("a document timestamp is labelled as a signature")
	}
	if StatusColor(palette, gopdfrab.SignatureValid) != palette.OK || StatusColor(palette, gopdfrab.SignatureInvalid) != palette.Bad ||
		StatusColor(palette, gopdfrab.SignatureUntrusted) != palette.Warn {
		t.Error("StatusColor does not follow the palette")
	}
}

func TestSignaturePanelStates(t *testing.T) {
	p := newSignaturePanel(t)
	p.Checking = true
	items, _ := p.layout(panelSize.X)
	if !strings.Contains(panelTexts(items), "Checking signatures") {
		t.Errorf("checking: %q", panelTexts(items))
	}
	p.Checking, p.Error = false, "broken file"
	items, _ = p.layout(panelSize.X)
	if !strings.Contains(panelTexts(items), "broken file") {
		t.Errorf("error: %q", panelTexts(items))
	}
	p.Error = ""
	items, _ = p.layout(panelSize.X)
	if !strings.Contains(panelTexts(items), "not signed") {
		t.Errorf("unsigned: %q", panelTexts(items))
	}
	p.Signatures = testSignatures(t)
	items, _ = p.layout(panelSize.X)
	got := panelTexts(items)
	for _, want := range []string{"contract.pdf", "2 signatures: 1 invalid · 1 valid", "Alice Example", "I approve",
		"Valid signature", "p. 3", "Mallory", "Invalid signature", "invisible"} {
		if !strings.Contains(got, want) {
			t.Errorf("the panel lacks %q in %q", want, got)
		}
	}
}

// panelClick clicks p, a panel of panelSize, at pt.
func panelClick(p *SignaturePanel, pt image.Point) SignaturePanelAction {
	ev := func(k platform.PointerKind) platform.PointerEvent {
		return platform.PointerEvent{Kind: k, Button: platform.Left, X: float64(pt.X), Y: float64(pt.Y)}
	}
	p.HandlePointer(ev(platform.Move), panelSize)
	p.HandlePointer(ev(platform.Press), panelSize)
	return p.HandlePointer(ev(platform.Release), panelSize)
}

func TestSignaturePanelClicks(t *testing.T) {
	p := newSignaturePanel(t)
	p.Signatures = testSignatures(t)
	if act := panelClick(p, centre(p.RowRect(1, panelSize.X))); act != (SignaturePanelAction{Kind: SignaturePanelOpen, Index: 1}) {
		t.Errorf("clicking the second row: %+v", act)
	}
	link := p.PageLinkRect(0, panelSize.X)
	p.HandlePointer(platform.PointerEvent{Kind: platform.Move, X: float64(centre(link).X), Y: float64(centre(link).Y)}, panelSize)
	if !p.OverLink() {
		t.Error("the page link is not hovered")
	}
	if act := panelClick(p, centre(link)); act != (SignaturePanelAction{Kind: SignaturePanelShow, Index: 0}) {
		t.Errorf("clicking the page link: %+v", act)
	}
	if !p.PageLinkRect(1, panelSize.X).Empty() {
		t.Error("an invisible signature has a page link")
	}
	if act := panelClick(p, centre(p.CloseRect(panelSize.X))); act.Kind != SignaturePanelClose {
		t.Errorf("clicking close: %+v", act)
	}
	// A press that moves off before the release does nothing.
	r := p.RowRect(0, panelSize.X)
	p.HandlePointer(platform.PointerEvent{Kind: platform.Press, Button: platform.Left, X: float64(centre(r).X), Y: float64(centre(r).Y)}, panelSize)
	if act := p.HandlePointer(platform.PointerEvent{Kind: platform.Release, Button: platform.Left, X: 1, Y: 590}, panelSize); act.Kind != SignaturePanelNone {
		t.Errorf("a dragged-off click: %+v", act)
	}
}

func TestSignaturePanelScrollsAndDraws(t *testing.T) {
	p := newSignaturePanel(t)
	for range 6 {
		p.Signatures = append(p.Signatures, testSignatures(t)...)
	}
	small := image.Pt(PanelWidth, 200)
	p.Scroll(100, small)
	if p.ScrollOffset() != 100 {
		t.Errorf("scrolled to %d, want 100", p.ScrollOffset())
	}
	p.Scroll(1e6, small)
	_, h := p.layout(small.X)
	if p.ScrollOffset() != h-small.Y {
		t.Errorf("scrolled to %d, want the end %d", p.ScrollOffset(), h-small.Y)
	}
	p.ScrollToTop()
	if p.ScrollOffset() != 0 {
		t.Error("ScrollToTop did not")
	}
	c := paint.New(PanelWidth, 200)
	p.Draw(c, c.Bounds())
	if got := c.Img.RGBAAt(PanelWidth/2, 5); got.A == 0 {
		t.Error("the panel drew nothing")
	}
}

func newCertDialog(t *testing.T) *CertDialog {
	t.Helper()
	face := func(size float64, bold bool) *text.Face {
		f, err := text.Mono().Face(size, bold)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	d := NewCertDialog(palette, face(theme.FontSize, false), face(theme.SmallFontSize, false), face(theme.FontSize+2, true))
	d.Now = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	return d
}

func dialogTexts(d *CertDialog) string {
	items, _ := d.layout(certWidth)
	return panelTexts(items)
}

func TestCertDialogShowsTheSignature(t *testing.T) {
	d := newCertDialog(t)
	sigs := testSignatures(t)
	d.Show(sigs[0])
	got := dialogTexts(d)
	for _, want := range []string{"Valid signature", "Alice Example", "Example Org", "I approve", "Vienna",
		"(signer's clock)", "Approval", "1 of 2", "ETSI.CAdES.detached", "Integrity", "The signed bytes are unchanged.",
		"Revocation", "Certificates", "signer", "root", "ECDSA P-256", "(expired)", "digital signature", "someone@example.com", "SHA-256"} {
		if !strings.Contains(got, want) {
			t.Errorf("the dialog lacks %q in %q", want, got)
		}
	}
	d.Show(sigs[1])
	got = dialogTexts(d)
	if !strings.Contains(got, "Invalid signature") || !strings.Contains(got, "Mallory") || strings.Contains(got, "Certificates") {
		t.Errorf("the invalid signature's dialog: %q", got)
	}
}

// dialogEvent sends a left-button pointer event of kind at p.
func dialogEvent(d *CertDialog, kind platform.PointerKind, p image.Point) bool {
	return d.HandlePointer(platform.PointerEvent{Kind: kind, Button: platform.Left, X: float64(p.X), Y: float64(p.Y)}, aboutWindow)
}

func dialogClick(d *CertDialog, p image.Point) {
	dialogEvent(d, platform.Move, p)
	dialogEvent(d, platform.Press, p)
	dialogEvent(d, platform.Release, p)
}

func TestCertDialogTogglesCertificates(t *testing.T) {
	d := newCertDialog(t)
	d.Show(testSignatures(t)[0])
	d.Scroll(1e6, aboutWindow) // the chain is at the end
	root := d.CertRowRect(1, aboutWindow)
	if root.Empty() || !root.Overlaps(d.CardRect(aboutWindow)) {
		t.Fatalf("the root's row is at %v, outside the card %v", root, d.CardRect(aboutWindow))
	}
	dialogEvent(d, platform.Move, centre(root))
	if !d.OverLink() {
		t.Error("the certificate row is not hovered")
	}
	dialogClick(d, centre(root))
	if d.cert != 1 {
		t.Errorf("the open certificate is %d, want 1", d.cert)
	}
	dialogClick(d, centre(d.CertRowRect(1, aboutWindow)))
	if d.cert != -1 {
		t.Errorf("clicking the open certificate left %d open", d.cert)
	}
}

func TestCertDialogCloses(t *testing.T) {
	d := newCertDialog(t)
	if d.HandlePointer(platform.PointerEvent{Kind: platform.Move}, aboutWindow) {
		t.Error("a closed dialog took an event")
	}
	sig := testSignatures(t)[0]
	d.Show(sig)
	d.HandleKey(platform.KeyEvent{Down: true, Key: platform.KeyEscape}, aboutWindow)
	if d.Open {
		t.Error("Escape did not close the dialog")
	}
	d.Show(sig)
	card := d.CardRect(aboutWindow)
	dialogClick(d, centre(certCloseRect(card)))
	if d.Open {
		t.Error("the close button did not close the dialog")
	}
	d.Show(sig)
	if !dialogEvent(d, platform.Press, image.Pt(2, 2)) || d.Open {
		t.Error("a press outside the card did not close the dialog")
	}
	if !dialogEvent(d, platform.Release, image.Pt(2, 2)) {
		t.Error("the release of the closing press went through")
	}
	if dialogEvent(d, platform.Release, image.Pt(2, 2)) {
		t.Error("a later release was taken")
	}
}

func TestCertDialogScrollsAndDraws(t *testing.T) {
	d := newCertDialog(t)
	d.Show(testSignatures(t)[0])
	short := image.Rect(0, 0, 700, 300)
	d.HandleKey(platform.KeyEvent{Down: true, Key: platform.KeyDown}, short)
	if d.scroll != 40 {
		t.Errorf("Down scrolled to %d", d.scroll)
	}
	d.HandleKey(platform.KeyEvent{Down: true, Key: platform.KeyPageUp}, short)
	if d.scroll != 0 {
		t.Errorf("PageUp scrolled to %d", d.scroll)
	}
	c := paint.New(700, 300)
	d.Draw(c, short)
	card := d.CardRect(short)
	if card.Dy() > 300-2*aboutMargin {
		t.Errorf("the card %v does not fit the window", card)
	}
	if got := c.Img.RGBAAt(2, 2); got.A == 0 {
		t.Error("the window is not dimmed")
	}
	d.Close()
	before := c.Img.RGBAAt(2, 2)
	d.Draw(c, short)
	if c.Img.RGBAAt(2, 2) != before {
		t.Error("a closed dialog drew")
	}
}

func TestSignatureWordingCoversEveryCase(t *testing.T) {
	for status, icn := range map[gopdfrab.SignatureStatus]string{
		gopdfrab.SignatureValid: "check", gopdfrab.SignatureInvalid: "close", gopdfrab.SignatureUntrusted: "alert",
	} {
		got := statusIcon(status)
		want := map[string]int{"check": len(icon.Check), "close": len(icon.Close), "alert": len(icon.Alert)}[icn]
		if len(got) != want {
			t.Errorf("statusIcon(%v) has %d paths, want the %s icon's %d", status, len(got), icn, want)
		}
	}
	seen := map[string]bool{}
	for _, s := range []gopdfrab.Signature{
		{Status: gopdfrab.SignatureValid, CoversDocument: true}, {Status: gopdfrab.SignatureValid},
		{Status: gopdfrab.SignatureUntrusted}, {Status: gopdfrab.SignatureModified},
		{Status: gopdfrab.SignatureUnsupported}, {Status: gopdfrab.SignatureInvalid},
	} {
		sentence := statusSentence(s)
		if sentence == "" || seen[sentence] {
			t.Errorf("status %v, covers %v: sentence %q is empty or repeated", s.Status, s.CoversDocument, sentence)
		}
		seen[sentence] = true
	}
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	for _, c := range []struct {
		s    gopdfrab.Signature
		want string
	}{
		{gopdfrab.Signature{}, ""},
		{gopdfrab.Signature{Time: at, TimeSource: gopdfrab.SignatureTimeFromTimestamp, Timestamp: &gopdfrab.SignatureTimestamp{Trusted: true}}, "(trusted timestamp)"},
		{gopdfrab.Signature{Time: at, TimeSource: gopdfrab.SignatureTimeFromTimestamp, Timestamp: &gopdfrab.SignatureTimestamp{}}, "(timestamp)"},
		{gopdfrab.Signature{Time: at, TimeSource: gopdfrab.SignatureTimeFromDocument}, "(signer's clock)"},
	} {
		if got := signedWhen(c.s); !strings.HasSuffix(got, c.want) || (c.want == "") != (got == "") {
			t.Errorf("signedWhen = %q, want it to end %q", got, c.want)
		}
	}
	if certifies(1) == certifies(2) || certifies(2) == certifies(3) {
		t.Error("the certification permissions read alike")
	}
	org := &x509.Certificate{Subject: pkix.Name{Organization: []string{"Org Only"}}}
	bare := &x509.Certificate{Subject: pkix.Name{Country: []string{"AT"}}, Issuer: pkix.Name{Country: []string{"AT"}}}
	if certName(org) != "Org Only" || certName(bare) != "C=AT" {
		t.Errorf("certName: %q, %q", certName(org), certName(bare))
	}
	if certRole(1, 3, org) != "intermediate" || certRole(2, 3, bare) != "root" {
		t.Errorf("certRole: %q, %q", certRole(1, 3, org), certRole(2, 3, bare))
	}
}

func TestCertDialogShowsCertificationAndALoneSigner(t *testing.T) {
	d := newCertDialog(t)
	d.Now = time.Time{} // the current time
	s := testSignatures(t)[0]
	s.Chain, s.Certifies = nil, 1
	d.Show(s)
	got := dialogTexts(d)
	if !strings.Contains(got, "No changes are permitted.") || !strings.Contains(got, "signer") || strings.Contains(got, "root") {
		t.Errorf("dialog %q", got)
	}
	if !d.CertRowRect(5, aboutWindow).Empty() {
		t.Error("a certificate past the chain has a row")
	}
}

func TestCertDialogPointerDetails(t *testing.T) {
	d := newCertDialog(t)
	d.Show(testSignatures(t)[0])
	card := d.CardRect(aboutWindow)
	closeAt := centre(certCloseRect(card))
	dialogEvent(d, platform.Move, closeAt)
	c := paint.New(aboutWindow.Dx(), aboutWindow.Dy())
	d.Draw(c, aboutWindow)
	if d.hover.kind != toClose {
		t.Error("the close button is not hovered")
	}
	dialogEvent(d, platform.Leave, closeAt)
	if d.hover != (target{}) {
		t.Error("the hover outlived the pointer leaving")
	}
	// A right click, or a release away from the press, does nothing.
	d.HandlePointer(platform.PointerEvent{Kind: platform.Press, Button: platform.Right, X: float64(closeAt.X), Y: float64(closeAt.Y)}, aboutWindow)
	d.HandlePointer(platform.PointerEvent{Kind: platform.Release, Button: platform.Right, X: float64(closeAt.X), Y: float64(closeAt.Y)}, aboutWindow)
	dialogEvent(d, platform.Press, closeAt)
	dialogEvent(d, platform.Release, centre(card))
	if !d.Open {
		t.Error("the dialog closed on a click that was not one")
	}
	short := image.Rect(0, 0, 700, 300)
	d.HandleKey(platform.KeyEvent{Down: true, Key: platform.KeyPageDown}, short)
	d.HandleKey(platform.KeyEvent{Down: true, Key: platform.KeyUp}, short)
	if d.scroll != 150-40 {
		t.Errorf("PageDown then Up scrolled to %d, want 110", d.scroll)
	}
	d.HandleKey(platform.KeyEvent{Key: platform.KeyEscape}, short) // a release
	if !d.Open {
		t.Error("a key release closed the dialog")
	}
}

func TestSignaturePanelLeaveClearsTheHover(t *testing.T) {
	p := newSignaturePanel(t)
	p.Signatures = testSignatures(t)
	r := p.RowRect(0, panelSize.X)
	p.HandlePointer(platform.PointerEvent{Kind: platform.Move, X: float64(centre(r).X), Y: float64(centre(r).Y)}, panelSize)
	p.HandlePointer(platform.PointerEvent{Kind: platform.Leave}, panelSize)
	if p.hover != (target{}) {
		t.Error("the hover outlived the pointer leaving")
	}
}

func TestKeyName(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	edKey, _, _ := ed25519.GenerateKey(rand.Reader)
	for _, c := range []struct {
		cert *x509.Certificate
		want string
	}{
		{&x509.Certificate{PublicKey: &rsaKey.PublicKey}, "RSA 1024-bit"},
		{&x509.Certificate{PublicKey: edKey}, "Ed25519"},
		{&x509.Certificate{PublicKeyAlgorithm: x509.DSA}, "DSA"},
	} {
		if got := keyName(c.cert); got != c.want {
			t.Errorf("keyName = %q, want %q", got, c.want)
		}
	}
}
