package app

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/widget"
)

// twoSignatures is a valid signature shown on page 1 and an invalid
// invisible one.
var twoSignatures = []gopdfrab.Signature{
	{Field: "Approval", Name: "Alice", Status: gopdfrab.SignatureValid, Time: time.Unix(900, 0),
		Widgets: []gopdfrab.SignatureWidget{{Page: 0, Box: gopdfrab.Rect{X0: 20, Y0: 20, X1: 120, Y1: 70}}}},
	{Field: "Review", Name: "Mallory", Status: gopdfrab.SignatureInvalid, Widgets: []gopdfrab.SignatureWidget{{Page: 0}}},
}

// signed makes the fixture's documents report sigs, or fail with err.
func (f *fixture) signed(sigs []gopdfrab.Signature, err error) {
	f.a.opts.Signatures = func(context.Context, *gopdfrab.Document) ([]gopdfrab.Signature, error) { return sigs, err }
}

// openSigned opens a document with twoSignatures and takes their check's
// outcome.
func (f *fixture) openSigned() *document {
	f.t.Helper()
	f.signed(twoSignatures, nil)
	f.open(f.pdf("signed.pdf", 2))
	f.drain()
	f.a.Handle(platform.FrameEvent{})
	return f.a.current()
}

func TestSignaturesAreCheckedWhenADocumentOpens(t *testing.T) {
	f := newFixture(t)
	d := f.openSigned()
	if !d.sigsReady || len(d.sigs) != 2 {
		t.Fatalf("ready %v, %d signatures", d.sigsReady, len(d.sigs))
	}
	if f.a.message != "signed.pdf: signed · 1 invalid · 1 valid" || f.a.messageKind != widget.MessageBad {
		t.Errorf("message %q kind %d", f.a.message, f.a.messageKind)
	}
	tb := f.a.toolbar
	if tb.Hidden[widget.ButtonSignatures] || tb.ButtonRect(widget.ButtonSignatures).Empty() {
		t.Error("the Signatures control is hidden for a signed document")
	}
	if tb.Badges[widget.ButtonSignatures] != f.a.opts.Palette.Bad {
		t.Errorf("badge %v, want the Bad colour", tb.Badges[widget.ButtonSignatures])
	}
	if _, ok := d.view.SignatureRect(0); !ok {
		t.Error("the visible signature has no mark on the page")
	}
	if _, ok := d.view.SignatureRect(1); ok {
		t.Error("the invisible signature has a mark")
	}
}

func TestUnsignedDocumentsHideTheSignaturesControl(t *testing.T) {
	f := newFixture(t)
	f.signed(nil, nil)
	f.open(f.pdf("plain.pdf", 1))
	f.a.Handle(platform.FrameEvent{})
	if !f.a.toolbar.Hidden[widget.ButtonSignatures] || !f.a.sigPanel.Checking {
		t.Error("the control shows, or the panel does not say it is checking, while the check runs")
	}
	f.drain()
	f.a.Handle(platform.FrameEvent{})
	if !f.a.toolbar.Hidden[widget.ButtonSignatures] {
		t.Error("the Signatures control shows for an unsigned document")
	}
	if f.a.message != "" {
		t.Errorf("message %q for an unsigned document", f.a.message)
	}
	if f.a.sigPanel.Checking {
		t.Error("the panel still says it is checking")
	}
}

func TestASignatureReadErrorShowsInThePanel(t *testing.T) {
	f := newFixture(t)
	f.signed(nil, errors.New("bad form"))
	f.open(f.pdf("broken.pdf", 1))
	f.drain()
	f.a.setSide(sideSignatures)
	f.a.Handle(platform.FrameEvent{})
	if f.a.sigPanel.Error != "bad form" {
		t.Errorf("panel error %q", f.a.sigPanel.Error)
	}
}

func TestTheSignaturePanelTakesThePlaceOfThePDFAPanel(t *testing.T) {
	f := newFixture(t)
	f.openSigned()
	f.clickButton(widget.ButtonSignatures)
	f.a.Handle(platform.FrameEvent{})
	if f.a.side != sideSignatures || !f.a.toolbar.On[widget.ButtonSignatures] {
		t.Fatalf("side panel %v, button on %v", f.a.side, f.a.toolbar.On[widget.ButtonSignatures])
	}
	if r := f.a.panelRect(); r.Dx() != widget.PanelWidth {
		t.Errorf("panel at %v", r)
	}
	if got := f.a.sigPanel.Signatures; len(got) != 2 || f.a.sigPanel.Name != "signed.pdf" {
		t.Errorf("the panel shows %d signatures of %q", len(got), f.a.sigPanel.Name)
	}
	f.clickButton(widget.ButtonPDFA)
	if f.a.side != sidePDFA {
		t.Errorf("after PDF/A: side panel %v", f.a.side)
	}
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonSignatures)
	f.special(platform.KeyEscape, 0)
	if f.a.side == sideSignatures {
		t.Error("Escape did not close the signature panel")
	}
}

// panelPoint returns the window point in the middle of r, a rectangle of the
// panel's own coordinates.
func (f *fixture) panelPoint(r image.Rectangle) (x, y int) {
	r = r.Add(f.a.panelRect().Min).Sub(image.Pt(0, f.a.sigPanel.ScrollOffset()))
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
}

func TestClickingASignatureInThePanelShowsItsDetails(t *testing.T) {
	f := newFixture(t)
	f.openSigned()
	f.a.setSide(sideSignatures)
	f.a.Handle(platform.FrameEvent{})
	w := f.a.panelRect().Dx()
	f.click(f.panelPoint(f.a.sigPanel.RowRect(1, w)))
	if !f.a.certs.Open || f.a.certs.Signature.Field != "Review" {
		t.Fatalf("dialog open %v on %q", f.a.certs.Open, f.a.certs.Signature.Field)
	}
	// The dialog takes the keys: Escape closes it, and not the panel too.
	f.special(platform.KeyEscape, 0)
	if f.a.certs.Open || f.a.side != sideSignatures {
		t.Errorf("after Escape: dialog %v, side panel %v", f.a.certs.Open, f.a.side)
	}
	// The page link shows the signature on its page.
	d := f.a.current()
	d.view.GoToPage(1)
	f.click(f.panelPoint(f.a.sigPanel.PageLinkRect(0, w)))
	if d.view.Page() != 0 {
		t.Errorf("the page link went to page %d", d.view.Page())
	}
	f.click(f.panelPoint(f.a.sigPanel.CloseRect(w)))
	if f.a.side == sideSignatures {
		t.Error("the close button did not close the panel")
	}
}

func TestClickingASignatureOnThePageShowsItsDetails(t *testing.T) {
	f := newFixture(t)
	d := f.openSigned()
	r, _ := d.view.SignatureRect(0)
	r = r.Add(f.content().Min)
	x, y := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	f.pointer(platform.Move, platform.None, x, y)
	if f.win.Cursor() != platform.CursorPointer {
		t.Errorf("cursor %v over a signature, want the pointer", f.win.Cursor())
	}
	f.pointer(platform.Press, platform.Left, x, y)
	f.pointer(platform.Release, platform.Left, x, y)
	if !f.a.certs.Open || f.a.certs.Signature.Field != "Approval" {
		t.Fatalf("dialog open %v on %q", f.a.certs.Open, f.a.certs.Signature.Field)
	}
	// While it is open, the dialog takes the pointer and the wheel.
	f.a.Handle(platform.ScrollEvent{X: float64(x), Y: float64(y), DY: 3})
	f.pointer(platform.Press, platform.Left, 2, 2) // outside the card
	if f.a.certs.Open {
		t.Error("a press outside the dialog did not close it")
	}
	f.pointer(platform.Release, platform.Left, 2, 2)
	if f.a.certs.Open {
		t.Error("the release of the closing press reopened the dialog")
	}
}

func TestClosingATabStopsItsSignatureCheck(t *testing.T) {
	f := newFixture(t)
	started := make(chan struct{})
	f.a.opts.Signatures = func(ctx context.Context, _ *gopdfrab.Document) ([]gopdfrab.Signature, error) {
		close(started)
		<-ctx.Done()
		return twoSignatures, nil // too late: the document has closed
	}
	f.open(f.pdf("a.pdf", 1))
	<-started
	f.a.closeTab(0)
	select {
	case fn := <-f.a.inbox:
		t.Errorf("a closed document's check posted %p", fn)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSignatureOutcomeFollowsAMovedDocument(t *testing.T) {
	f := newFixture(t)
	f.signed(twoSignatures, nil)
	f.open(f.pdf("a.pdf", 1))
	d := f.a.current()
	// The outcome arrives while the document is on its way to the window,
	// not yet among its tabs: it is kept, and marked when the tab arrives.
	f.a.docs = nil
	f.a.signaturesRead(d, twoSignatures, nil)
	if !d.sigsReady || len(d.sigs) != 2 {
		t.Error("the outcome for a document on its way was lost")
	}
	d.view.SetSignatures(nil)
	f.a.adopt([]*document{d}, 0)
	if _, ok := d.view.SignatureRect(0); !ok {
		t.Error("the adopted document's signature has no mark")
	}
	f.drain()
}

func TestThemeChangesRecolourTheMarks(t *testing.T) {
	f := newFixture(t)
	d := f.openSigned()
	f.a.setTheme(true)
	if got := f.a.signatureMarks(d)[0].Color; got != f.a.opts.Palette.OK || !f.a.opts.Palette.Dark {
		t.Errorf("mark colour %v, want the dark palette's OK", got)
	}
	if f.a.sigPanel.Palette != f.a.opts.Palette || f.a.certs.Palette != f.a.opts.Palette {
		t.Error("the panel or the dialog kept the old palette")
	}
}

func TestTheDialogAndThePanelTakeTheWheel(t *testing.T) {
	f := newFixture(t)
	f.openSigned()
	f.a.setSide(sideSignatures)
	f.a.Handle(platform.FrameEvent{})
	r := f.a.panelRect()
	f.a.Handle(platform.ScrollEvent{X: float64(r.Min.X + 10), Y: float64(r.Min.Y + 10), DY: 1})
	f.a.openSignature(f.a.current(), 0)
	f.a.Handle(platform.PanEvent{X: 10, Y: 10, DY: 20})
	if !f.a.certs.Open {
		t.Error("a pan closed the dialog")
	}
	// A signature that is not there opens nothing.
	f.a.certs.Close()
	f.a.openSignature(f.a.current(), 9)
	if f.a.certs.Open {
		t.Error("a missing signature opened the dialog")
	}
}

func TestSignatureOutcomeGoesWhereTheDocumentWent(t *testing.T) {
	f, g := newFixture(t), newFixture(t)
	f.signed(nil, nil)
	f.open(f.pdf("a.pdf", 1))
	d := f.a.current()
	f.drain() // the check's own outcome
	d.sigsReady = false
	// The document now belongs to g: f passes the outcome on.
	d.owner.Store(g.a)
	g.a.docs = []*document{d}
	f.a.signaturesRead(d, twoSignatures, nil)
	if d.sigsReady {
		t.Error("the window the document left took its signatures")
	}
	g.drain()
	if !d.sigsReady || len(d.sigs) != 2 {
		t.Error("the window the document went to did not take its signatures")
	}
	// A document that belongs to no window takes nothing.
	d.sigsReady = false
	d.owner.Store(nil)
	f.a.signaturesRead(d, twoSignatures, nil)
	g.a.docs = nil
	d.owner.Store(f.a)
	if d.sigsReady {
		t.Error("an unowned document took its signatures")
	}
}
