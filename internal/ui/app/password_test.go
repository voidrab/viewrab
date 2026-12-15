package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/ui/pageview"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/widget"
)

// protect makes the file at path need the password "open sesame".
func (f *fixture) protect(path string) {
	open := f.a.opts.Open
	f.a.opts.Open = func(p string, password []byte) (*gopdfrab.Document, int64, error) {
		if p == path && string(password) != "open sesame" {
			return nil, 0, gopdfrab.ErrPasswordRequired
		}
		return open(p, nil)
	}
}

func (f *fixture) typeText(s string) {
	for _, r := range s {
		f.key(r, 0)
	}
}

func TestAProtectedFileAsksForItsPassword(t *testing.T) {
	f := newFixture(t)
	secret := f.pdf("secret.pdf", 2)
	f.protect(secret)
	f.open(f.pdf("a.pdf", 1))
	f.a.Open(secret)
	f.a.Handle(platform.FrameEvent{})
	if !f.a.password.Open || f.a.password.Name != "secret.pdf" || f.name() != "a.pdf" || f.a.message != "" {
		t.Fatalf("dialog open %v for %q, shows %q, message %q", f.a.password.Open, f.a.password.Name, f.name(), f.a.message)
	}
	// The keys go to the dialog; a wrong password keeps it open.
	f.typeText("open")
	f.special(platform.KeyEnter, 0)
	if !f.a.password.Open || !f.a.password.Wrong || f.name() != "a.pdf" {
		t.Errorf("after a wrong password: open %v, wrong %v", f.a.password.Open, f.a.password.Wrong)
	}
	// Ctrl+V pastes over it, and the button opens the file.
	f.key('v', platform.Ctrl)
	f.a.Handle(platform.PasteEvent{Text: "open sesame"})
	f.click(mid(f.a.password.OpenRect(f.a.bounds())))
	if f.a.password.Open || f.name() != "secret.pdf" || f.a.locked != "" {
		t.Fatalf("dialog open %v, shows %q", f.a.password.Open, f.name())
	}
}

func TestCancellingThePasswordLeavesTheDocument(t *testing.T) {
	f := newFixture(t)
	secret := f.pdf("secret.pdf", 2)
	f.protect(secret)
	f.open(secret)
	if f.a.doc != nil || !f.a.password.Open {
		t.Fatal("the protected file did not ask")
	}
	f.typeText("x")
	f.special(platform.KeyEscape, 0)
	if f.a.password.Open || f.a.doc != nil || f.a.message != "" || f.a.locked != "" {
		t.Errorf("after Escape: dialog %v, message %q", f.a.password.Open, f.a.message)
	}
	// Opening another file instead drops the question.
	f.a.Open(secret)
	f.a.show(f.pdf("b.pdf", 1))
	if f.a.password.Open || f.name() != "b.pdf" {
		t.Errorf("dialog %v, shows %q", f.a.password.Open, f.name())
	}
}

// memPlaces is a Places in memory.
type memPlaces map[string]pageview.Place

func (m memPlaces) Place(path string) (pageview.Place, bool) { p, ok := m[path]; return p, ok }
func (m memPlaces) SetPlace(path string, p pageview.Place)   { m[path] = p }

func TestAFileOpensWhereItWasLeft(t *testing.T) {
	f := newFixture(t)
	places := memPlaces{}
	f.a.opts.Places = places
	a, b := f.pdf("a.pdf", 9), f.pdf("b.pdf", 1)
	f.open(a)
	f.a.doc.view.GoToPage(5)
	f.a.doc.view.ZoomIn()
	page, zoom := f.a.doc.view.Page(), f.a.doc.view.ZoomLabel()
	f.a.Open(b)
	if len(places) != 1 {
		t.Fatalf("places %v", places)
	}
	f.a.show(a)
	if v := f.a.doc.view; v.Page() != page || v.ZoomLabel() != zoom {
		t.Errorf("opened at page %d zoom %s, left at %d zoom %s", v.Page(), v.ZoomLabel(), page, zoom)
	}
	// Closing the window keeps the place too.
	f.a.doc.view.GoToPage(2)
	f.a.closeAll()
	if places[a].Page != 2 && places[a].Page != 1 {
		t.Errorf("place kept on closing: %+v", places[a])
	}
}

func TestPrinting(t *testing.T) {
	f := newFixture(t)
	f.start()
	f.key('p', platform.Ctrl) // nothing to print
	path := f.pdf("a.pdf", 1)
	f.a.Open(path)
	f.key('p', platform.Ctrl)
	if f.a.messageKind != widget.MessageWarn || f.a.message == "" {
		t.Errorf("without a print dialog: %q", f.a.message)
	}
	f.a.message = ""
	printed := 0
	release := make(chan error)
	f.a.opts.Print = func(p string, password []byte) error {
		if p != path || password != nil {
			t.Errorf("asked to print %q with %q", p, password)
		}
		printed++
		return <-release
	}
	f.chooseItem("Print…")
	// The dialog may take seconds to open: until it has the focus, a message
	// says that it is on its way, for longer than others stay up.
	f.now = f.now.Add(2 * messageTime)
	f.a.Handle(platform.FrameEvent{})
	if f.a.message != printOpening {
		t.Errorf("while the dialog opens: message %q", f.a.message)
	}
	f.a.Handle(platform.FocusEvent{})
	if f.a.message != "" {
		t.Errorf("once the dialog opened: message %q", f.a.message)
	}
	f.key('p', platform.Ctrl) // while the dialog is open: ignored
	release <- nil
	f.drain()
	if f.a.message != "" || printed != 1 || f.a.printing {
		t.Errorf("printed %d times, message %q", printed, f.a.message)
	}
	// A dialog cancelled without the window noticing takes the message down.
	f.key('p', platform.Ctrl)
	release <- nil
	if f.drain(); f.a.message != "" {
		t.Errorf("after printing: message %q", f.a.message)
	}
	f.key('p', platform.Ctrl)
	release <- errors.New("out of paper")
	f.drain()
	f.a.Handle(platform.FocusEvent{}) // which leaves other messages up
	if f.a.message != "Could not print a.pdf: out of paper" || f.a.messageKind != widget.MessageBad {
		t.Errorf("message %q", f.a.message)
	}
}

func TestF3FindsAgain(t *testing.T) {
	f := textFixture(t)
	f.special(platform.KeyF3, 0)
	if !f.a.findBar.Open {
		t.Fatal("F3 did not open the find field")
	}
	f.typeText("a")
	settled(t, f)
	f.special(platform.KeyF3, 0)
	if cur, _ := settled(t, f); cur != 2 {
		t.Errorf("F3 went to match %d, want 2", cur)
	}
	f.special(platform.KeyF3, platform.Shift)
	if cur, _ := settled(t, f); cur != 1 {
		t.Errorf("Shift+F3 went to match %d, want 1", cur)
	}
}

func TestOpenFileReadsAProtectedFile(t *testing.T) {
	path := filepath.Join("..", "..", "pdfa", "testdata", "protected.pdf")
	if _, _, err := openFile(path, nil); !errors.Is(err, gopdfrab.ErrPasswordRequired) {
		t.Fatalf("without a password: %v", err)
	}
	doc, size, err := openFile(path, []byte("u"))
	if err != nil {
		t.Fatal(err)
	}
	doc.Close()
	if st, err := os.Stat(path); err != nil || st.Size() != size {
		t.Errorf("size %d, %v", size, err)
	}
}

// TestACheckOpensAProtectedFile verifies that a check, which reads the file
// again, has the password the user gave.
func TestACheckOpensAProtectedFile(t *testing.T) {
	f := newFixture(t)
	f.open(filepath.Join("..", "..", "pdfa", "testdata", "protected.pdf"))
	f.typeText("u")
	f.special(platform.KeyEnter, 0)
	if f.name() != "protected.pdf" {
		t.Fatalf("shows %q, message %q", f.name(), f.a.message)
	}
	f.a.verify()
	f.drain()
	if res := f.a.doc.result; res == nil || res.Error != "" || res.Report == nil {
		t.Errorf("result %+v", res)
	}
}
