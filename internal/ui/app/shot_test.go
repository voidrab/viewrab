//go:build uishot

// Screenshots of the window in its main states, for checking the interface
// by eye. They are not tests: run them with
//
//	UISHOT_PDF=doc.pdf UISHOT_OUT=dir go test -tags uishot -run TestShots ./internal/ui/app
//
// and look at the PNGs in dir. UISHOT_SCALE sets the device scale (default 1).
package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"image"
	"image/png"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/platform"
)

const shotW, shotH = 1440, 900

// shotCert returns a certificate for name, issued by parent (self-signed when
// parent is nil), and its key.
func shotCert(t *testing.T, name, org string, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: name, Organization: []string{org}},
		NotBefore:    time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		IsCA:         parent == nil, BasicConstraintsValid: true,
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c, key
}

// shotSignatures are a valid signature on the first page and an untrusted
// one on the last.
func shotSignatures(t *testing.T, pages int) []gopdfrab.Signature {
	root, rootKey := shotCert(t, "Example Root CA", "Example Trust Services", nil, nil)
	ca, caKey := shotCert(t, "Example Qualified CA 2024", "Example Trust Services", root, rootKey)
	signer, _ := shotCert(t, "M. Keller", "Example Notary Office", ca, caKey)
	self, _ := shotCert(t, "Unknown signer", "", nil, nil)
	ok := []gopdfrab.SignatureCheck{
		{Name: "Document unchanged since signing", Result: gopdfrab.SignaturePassed},
		{Name: "Certificate chain trusted", Detail: "Example Root CA, from the EU trusted lists", Result: gopdfrab.SignaturePassed},
		{Name: "Certificate valid at signing time", Result: gopdfrab.SignaturePassed},
		{Name: "Revocation data embedded", Result: gopdfrab.SignaturePassed},
	}
	bad := []gopdfrab.SignatureCheck{
		{Name: "Document unchanged since signing", Result: gopdfrab.SignaturePassed},
		{Name: "Certificate chain trusted", Detail: "The certificate is self-signed.", Result: gopdfrab.SignatureFailed},
		{Name: "Revocation data embedded", Result: gopdfrab.SignatureSkipped},
	}
	return []gopdfrab.Signature{
		{Field: "Approval", Name: "M. Keller", Reason: "Approval", Status: gopdfrab.SignatureValid, CoversDocument: true,
			Time: time.Date(2026, 11, 28, 14, 2, 0, 0, time.UTC), Signer: signer, Chain: []*x509.Certificate{signer, ca, root},
			Checks: ok, SubFilter: "ETSI.CAdES.detached",
			Widgets: []gopdfrab.SignatureWidget{{Page: 0, Box: gopdfrab.Rect{X0: 360, Y0: 60, X1: 540, Y1: 110}}}},
		{Field: "Review", Name: "Unknown signer", Reason: "Review", Status: gopdfrab.SignatureUntrusted, CoversDocument: true,
			Time: time.Date(2026, 11, 30, 9, 41, 0, 0, time.UTC), Signer: self, Chain: []*x509.Certificate{self},
			Checks: bad, SubFilter: "adbe.pkcs7.detached",
			Widgets: []gopdfrab.SignatureWidget{{Page: pages - 1, Box: gopdfrab.Rect{X0: 360, Y0: 60, X1: 540, Y1: 110}}}},
	}
}

// shooter runs one App on a fake window and saves its frames.
type shooter struct {
	t     *testing.T
	a     *App
	win   *platform.FakeWindow
	out   string
	scale float64
}

func newShooter(t *testing.T, dark bool, sigs []gopdfrab.Signature) *shooter {
	t.Helper()
	plat := new(platform.Fake)
	w, err := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: shotW, H: shotH}})
	if err != nil {
		t.Fatal(err)
	}
	scale := 1.0
	if s, err := strconv.ParseFloat(os.Getenv("UISHOT_SCALE"), 64); err == nil && s > 0 {
		scale = s
	}
	a, err := New(w, Options{
		Dark: dark,
		Now:  func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) },
		Signatures: func(context.Context, *gopdfrab.Document) ([]gopdfrab.Signature, error) {
			return sigs, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.closeAll)
	s := &shooter{t: t, a: a, win: w.(*platform.FakeWindow), out: os.Getenv("UISHOT_OUT"), scale: scale}
	a.Handle(platform.StateEvent{Decorated: false})
	a.Handle(platform.ResizeEvent{Size: platform.Size{W: shotW, H: shotH}, Scale: scale})
	return s
}

// settle runs the work handed back to the window and redraws, until the
// pages have had time to render.
func (s *shooter) settle(d time.Duration) {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		select {
		case fn := <-s.a.inbox:
			fn()
		case <-time.After(40 * time.Millisecond):
		}
		s.a.Handle(platform.FrameEvent{})
	}
}

// save draws a frame and writes it as name.png.
func (s *shooter) save(name string) {
	s.t.Helper()
	s.a.Handle(platform.FrameEvent{})
	img := s.a.canvas.Img
	f, err := os.Create(filepath.Join(s.out, name+".png"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		s.t.Fatal(err)
	}
}

func (s *shooter) move(x, y int) {
	s.a.Handle(platform.PointerEvent{Kind: platform.Move, X: float64(x), Y: float64(y)})
}

func (s *shooter) click(x, y int) {
	s.move(x, y)
	s.a.Handle(platform.PointerEvent{Kind: platform.Press, Button: platform.Left, X: float64(x), Y: float64(y)})
	s.a.Handle(platform.PointerEvent{Kind: platform.Release, Button: platform.Left, X: float64(x), Y: float64(y)})
}

func centre(r image.Rectangle) (int, int) { return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2 }

func TestShots(t *testing.T) {
	pdf, out := os.Getenv("UISHOT_PDF"), os.Getenv("UISHOT_OUT")
	if pdf == "" || out == "" {
		t.Skip("set UISHOT_PDF and UISHOT_OUT")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		suffix := map[bool]string{true: "dark", false: "light"}[dark]

		s := newShooter(t, dark, nil)
		s.settle(100 * time.Millisecond)
		s.save("empty-" + suffix)

		doc, _, err := openFile(pdf, nil)
		if err != nil {
			t.Fatal(err)
		}
		pages, _ := doc.PageCount()
		doc.Close()
		s = newShooter(t, dark, shotSignatures(t, pages))
		s.a.Open(pdf)
		s.settle(1500 * time.Millisecond)
		s.save("doc-" + suffix)
		for _, sc := range shotScenarios {
			sc.run(s)
			s.settle(sc.wait)
			s.save(sc.name + "-" + suffix)
		}
	}
}
