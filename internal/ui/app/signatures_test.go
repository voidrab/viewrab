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
	if r := f.a.panelRect(); r.Dx() != cardWidth {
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

func TestReplacingTheDocumentStopsItsSignatureCheck(t *testing.T) {
	f := newFixture(t)
	started := make(chan struct{}, 2)
	f.a.opts.Signatures = func(ctx context.Context, _ *gopdfrab.Document) ([]gopdfrab.Signature, error) {
		started <- struct{}{}
		<-ctx.Done()
		return twoSignatures, nil // too late: the document has closed
	}
	f.open(f.pdf("a.pdf", 1))
	<-started
	f.a.opts.Signatures = func(context.Context, *gopdfrab.Document) ([]gopdfrab.Signature, error) { return nil, nil }
	f.a.Open(f.pdf("b.pdf", 1))
	f.drain() // the check of b
	select {
	case fn := <-f.a.inbox:
		t.Errorf("a closed document's check posted %p", fn)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestASignatureOutcomeForAReplacedDocumentIsDropped(t *testing.T) {
	f := newFixture(t)
	f.signed(nil, nil)
	f.open(f.pdf("a.pdf", 1))
	d := f.a.current()
	f.drain() // the check's own outcome
	f.a.Open(f.pdf("b.pdf", 1))
	f.drain()
	d.sigsReady = false
	f.a.signaturesRead(d, twoSignatures, nil)
	if d.sigsReady || len(f.a.doc.sigs) > 0 {
		t.Error("the outcome for a replaced document was taken")
	}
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

func TestSignatureDetailsOpenBesideWhatOpenedThem(t *testing.T) {
	f := newFixture(t)
	d := f.openSigned()
	// From its field on the page: beside the field, with no scrim.
	field, ok := d.view.SignatureRect(0)
	if !ok {
		t.Fatal("no field on the page")
	}
	field = field.Add(f.content().Min)
	f.a.openSignature(d, 0)
	if !f.a.certs.Open || f.a.certs.Anchor != field || f.a.certSig != 0 {
		t.Fatalf("open %v, anchored to %v, want the field %v", f.a.certs.Open, f.a.certs.Anchor, field)
	}
	if card := f.a.certs.CardRect(f.a.bounds()); card.Overlaps(field) {
		t.Errorf("the details at %v cover the field at %v", card, field)
	}
	f.a.certs.Close()
	// A signature with no field shows in the middle.
	f.a.openSignature(d, 1)
	if !f.a.certs.Anchor.Empty() {
		t.Errorf("a signature with no field anchored to %v", f.a.certs.Anchor)
	}
	f.a.certs.Close()
	// From its card: beside the card, left of it.
	f.a.setSide(sideSignatures)
	f.a.Handle(platform.FrameEvent{})
	f.a.sigPanelAction(widget.SignaturePanelAction{Kind: widget.SignaturePanelOpen, Index: 1})
	pr := f.a.panelRect()
	if card := f.a.certs.CardRect(f.a.bounds()); !f.a.certs.Open || card.Max.X > pr.Min.X {
		t.Errorf("the details at %v, the card at %v", card, pr)
	}
}

func TestTheScrubberMarksSignedPagesAndMakesRoomForTheCard(t *testing.T) {
	f := newFixture(t)
	f.openSigned()
	s := f.a.scrub
	if s.Pages != 2 || s.Marks[0] != f.a.opts.Palette.OK || s.Note(0) != "signed by Alice" {
		t.Errorf("pages %d, marks %v, note %q", s.Pages, s.Marks, s.Note(0))
	}
	if s.Rect().Max.X != winW-cardMargin {
		t.Errorf("scrubber at %v", s.Rect())
	}
	f.a.setSide(sideSignatures)
	f.a.Handle(platform.FrameEvent{})
	if s.Rect().Max.X > f.a.panelRect().Min.X {
		t.Errorf("scrubber at %v, card at %v", s.Rect(), f.a.panelRect())
	}
	// A window with no document has none.
	empty := newFixture(t)
	empty.start()
	empty.a.Handle(platform.FrameEvent{})
	if r := empty.a.scrub.Rect(); !r.Empty() {
		t.Errorf("a scrubber with no document at %v", r)
	}
}

// TestAnOpenPopoverLightsItsField verifies that a frame drawn while a
// signature's details are open lights its field, and one after they close
// does not.
func TestAnOpenPopoverLightsItsField(t *testing.T) {
	f := newFixture(t)
	d := f.openSigned()
	field, ok := d.view.SignatureRect(0)
	if !ok {
		t.Fatal("no field on the page")
	}
	field = field.Add(f.content().Min)
	halo := image.Pt(field.Min.X-3, (field.Min.Y+field.Max.Y)/2)
	f.a.Handle(platform.FrameEvent{})
	unlit := f.a.canvas.Img.RGBAAt(halo.X, halo.Y)
	f.a.openSignature(d, 0)
	f.a.Handle(platform.FrameEvent{})
	if lit := f.a.canvas.Img.RGBAAt(halo.X, halo.Y); lit == unlit {
		t.Errorf("the field of the open details is not lit: %v", lit)
	}
}
