package app

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/pdfa"
	"viewrab/internal/testpdf"
	"viewrab/internal/ui/instance"
	"viewrab/internal/ui/pageview"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
	"viewrab/internal/ui/widget"
)

// fixture wraps an App on a fake window of a known size, with its time and
// system dependencies replaced.
type fixture struct {
	t      *testing.T
	a      *App
	plat   *platform.Fake
	win    *platform.FakeWindow
	dir    string
	now    time.Time
	timers []func()
	picks  [][]string
	seen   int // the window management calls already looked at
}

const winW, winH = 900, 600

func newFixture(t *testing.T) *fixture {
	t.Helper()
	plat := new(platform.Fake)
	w, err := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, plat: plat, win: w.(*platform.FakeWindow), dir: t.TempDir(), now: time.Unix(1000, 0)}
	a, err := New(w, Options{
		// Further windows run their own event loops, as Run runs them.
		NewWindow: func() (platform.Window, error) {
			return plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
		},
		Now:       func() time.Time { return f.now },
		AfterFunc: func(d time.Duration, fn func()) { f.timers = append(f.timers, fn) },
		Inspect:   func(*gopdfrab.Document) pdfa.Info { return pdfa.Info{Claimed: "PDF/A-1b"} },
		// The check of a document's signatures waits until the document
		// closes, so that it posts nothing a test does not expect; the
		// signature tests set their own.
		Signatures: func(ctx context.Context, _ *gopdfrab.Document) ([]gopdfrab.Signature, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.a = a
	t.Cleanup(func() {
		a.closeAll()
		for _, b := range a.s.windows() {
			b.post(func() { b.quitting = true })
		}
		a.s.wg.Wait()
	})
	return f
}

// others waits until the program has opened n windows besides the fixture's,
// and returns their titles once each shows a document.
func (f *fixture) others(n int) []string {
	f.t.Helper()
	var titles []string
	waitFor(f.t, "the other windows", func() bool {
		ws := f.plat.Windows()[1:]
		titles = titles[:0]
		for _, w := range ws {
			if w.Title() != "" && w.Title() != "Viewrab" {
				titles = append(titles, w.Title())
			}
		}
		return len(ws) == n && len(titles) == n
	})
	return titles
}

// pdf writes a PDF of n pages and returns its path.
func (f *fixture) pdf(name string, pages int) string {
	f.t.Helper()
	sizes := make([][2]int, pages)
	for i := range sizes {
		sizes[i] = [2]int{200, 300}
	}
	return testpdf.Write(f.t, f.dir, name, testpdf.BuildPages(sizes))
}

// start sizes the window, which opens anything that was waiting for it.
func (f *fixture) start() {
	f.a.Handle(platform.ResizeEvent{Size: platform.Size{W: winW, H: winH}, Scale: 1})
}

// open starts the app and opens the files.
func (f *fixture) open(paths ...string) {
	f.t.Helper()
	f.start()
	f.a.Open(paths...)
}

// name returns the name of the document shown, or "" when there is none.
func (f *fixture) name() string {
	if f.a.doc == nil {
		return ""
	}
	return f.a.doc.name
}

func (f *fixture) key(r rune, mods platform.Modifiers) {
	f.a.Handle(platform.KeyEvent{Rune: r, Down: true, Mods: mods})
}

func (f *fixture) special(k platform.Key, mods platform.Modifiers) {
	f.a.Handle(platform.KeyEvent{Key: k, Down: true, Mods: mods})
}

func (f *fixture) pointer(kind platform.PointerKind, b platform.Button, x, y int) {
	f.a.Handle(platform.PointerEvent{Kind: kind, Button: b, X: float64(x), Y: float64(y)})
}

func (f *fixture) click(x, y int) {
	f.pointer(platform.Move, platform.None, x, y)
	f.pointer(platform.Press, platform.Left, x, y)
	f.pointer(platform.Release, platform.Left, x, y)
}

// clickButton clicks a toolbar button.
func (f *fixture) clickButton(id widget.ButtonID) {
	r := f.a.toolbar.ButtonRect(id)
	f.click((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
}

// chooseItem opens the application menu and clicks its item label.
func (f *fixture) chooseItem(label string) {
	f.t.Helper()
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonMenu)
	f.a.Handle(platform.FrameEvent{})
	i := slices.Index(f.a.menu.Items, label)
	if i < 0 || f.a.menu.Disabled[i] {
		f.t.Fatalf("the menu does not offer %q: %q, disabled %v", label, f.a.menu.Items, f.a.menu.Disabled)
	}
	f.click(mid(f.a.menu.ItemRect(i)))
}

func TestFilesGivenBeforeTheWindowHasASizeOpenWhenItGetsOne(t *testing.T) {
	f := newFixture(t)
	f.a.Open(f.pdf("a.pdf", 2)) // no size yet: waits
	if f.a.doc != nil || len(f.a.pending) != 1 {
		t.Fatalf("doc %v, pending %d", f.a.doc, len(f.a.pending))
	}
	f.start()
	if got := f.name(); got != "a.pdf" || len(f.a.pending) != 0 {
		t.Errorf("after the first resize: %q, pending %d", got, len(f.a.pending))
	}
	// A view sized to the window below the bar, under the floating dock.
	content := f.a.content()
	if vp := f.a.doc.view.Layout().Viewport(); vp != image.Pt(content.Dx(), content.Dy()) || content != image.Rect(0, widget.BarHeight, winW, winH) {
		t.Errorf("viewport %v for content %v", vp, content)
	}
}

func TestOpenShowsOneFileAndOpensTheOthersInWindowsOfTheirOwn(t *testing.T) {
	f := newFixture(t)
	a := f.pdf("a.pdf", 1)
	b := f.pdf("b.pdf", 1)
	c := f.pdf("c.pdf", 1)
	f.open(a, b, a, c) // a file given twice opens once
	if got := f.name(); got != "a.pdf" {
		t.Fatalf("shows %q", got)
	}
	if got := f.others(2); !slices.Equal(got, []string{"b.pdf — Viewrab", "c.pdf — Viewrab"}) {
		t.Errorf("other windows %v", got)
	}
	// A file opened in a window takes the place of its document.
	first := f.a.doc
	f.a.Open(b)
	if got := f.name(); got != "b.pdf" || f.a.doc == first {
		t.Errorf("after opening b: %q", got)
	}
	// A relative path resolves against the working directory.
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	os.Chdir(f.dir)
	f.a.Open("c.pdf")
	if f.a.doc.path != c {
		t.Errorf("a relative path opened %q", f.a.doc.path)
	}
	// A file another window shows brings that window forward instead.
	d := f.pdf("d.pdf", 1)
	f.a.Open(c, b, d)
	if got := f.others(3); !slices.Equal(got, []string{"b.pdf — Viewrab", "c.pdf — Viewrab", "d.pdf — Viewrab"}) {
		t.Errorf("other windows %v", got)
	}
	waitFor(t, "the window showing b to come forward", func() bool { return len(f.plat.Windows()[1].Activations()) == 1 })
	// Where there is a single window, the files beyond the first are reported.
	f.a.s.opts.NewWindow = nil
	f.a.Open(a, f.pdf("e.pdf", 1))
	f.drain()
	if f.name() != "a.pdf" || f.a.message != "Could not open e.pdf: "+errNoWindows.Error() {
		t.Errorf("shows %q, message %q", f.name(), f.a.message)
	}
}

func TestOpenReportsFailuresAndKeepsTheDocument(t *testing.T) {
	f := newFixture(t)
	notPDF := testpdf.Write(t, f.dir, "notes.pdf", []byte("this is not a PDF"))
	f.open(filepath.Join(f.dir, "missing.pdf"))
	if f.a.doc != nil || f.a.messageKind != widget.MessageBad || f.a.message == "" {
		t.Errorf("doc %v, message %q kind %d, want a failure", f.a.doc, f.a.message, f.a.messageKind)
	}
	f.a.Open(f.pdf("a.pdf", 1))
	f.a.message = ""
	f.a.Open(notPDF)
	if f.name() != "a.pdf" || f.a.messageKind != widget.MessageBad || f.a.message == "" {
		t.Errorf("shows %q, message %q", f.name(), f.a.message)
	}
	// Opening nothing changes nothing.
	f.a.Open()
	if f.name() != "a.pdf" {
		t.Errorf("shows %q", f.name())
	}
}

func TestOpenUsesTheOpenOption(t *testing.T) {
	f := newFixture(t)
	data := testpdf.BuildPages([][2]int{{200, 300}, {200, 300}})
	var asked []string
	f.a.opts.Open = func(path string, _ []byte) (*gopdfrab.Document, int64, error) {
		asked = append(asked, path)
		if path != "/files/1/kept.pdf" {
			return nil, 0, os.ErrNotExist
		}
		doc, err := gopdfrab.OpenBytes(data)
		return doc, int64(len(data)), err
	}
	f.open("/files/2/gone.pdf")
	f.a.Open("/files/1/kept.pdf")
	if got := f.name(); got != "kept.pdf" {
		t.Fatalf("opened %q, want kept.pdf", got)
	}
	if d := f.a.doc; d.bytes != int64(len(data)) || d.view.Pages() != 2 {
		t.Errorf("bytes %d, pages %d; want %d, 2", d.bytes, d.view.Pages(), len(data))
	}
	if len(asked) != 2 {
		t.Errorf("Open was asked for %v, want both paths", asked)
	}
	if f.a.messageKind != widget.MessageBad {
		t.Errorf("message %q kind %d, want the failure reported", f.a.message, f.a.messageKind)
	}
}

func TestDrawPresentsTheWholeWindow(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("doc.pdf", 3))
	f.a.Handle(platform.FrameEvent{})
	shots := f.win.Presented()
	if len(shots) == 0 {
		t.Fatal("nothing was presented")
	}
	img := shots[len(shots)-1]
	if img.Rect.Dx() != winW || img.Rect.Dy() != winH {
		t.Fatalf("presented %v", img.Rect)
	}
	// The backdrop shows in the corners, round the floating controls.
	for _, p := range []image.Point{{2, 2}, {winW - 3, 2}, {2, winH - 3}, {winW - 3, winH - 3}} {
		if got := img.RGBAAt(p.X, p.Y); !isLight(got) {
			t.Errorf("backdrop at %v = %v", p, got)
		}
	}
	// The dock is drawn over it.
	if dock := f.a.toolbar.DockRect(); dock.Empty() || img.RGBAAt(dock.Min.X+dock.Dx()/2, dock.Max.Y-3) == img.RGBAAt(2, winH-3) {
		t.Errorf("no dock at %v", dock)
	}
	if f.win.Title() != "doc.pdf — Viewrab" {
		t.Errorf("title = %q", f.win.Title())
	}
	// The title shows the file's name, pages and size; the dock
	// shows the zoom.
	tb := f.a.toolbar
	if tb.Title != "doc.pdf" || !strings.HasPrefix(tb.Facts, "3 pages · ") || !strings.HasSuffix(tb.ZoomText, "%") {
		t.Errorf("title %q facts %q zoom %q", tb.Title, tb.Facts, tb.ZoomText)
	}
	if tb := f.a.toolbar; tb.Page != 1 || tb.Pages != 3 || tb.ZoomText != "150%" || tb.NoDocument {
		t.Errorf("toolbar page %d / %d zoom %q", tb.Page, tb.Pages, tb.ZoomText)
	}
	// A second frame does not change the title.
	f.a.Handle(platform.FrameEvent{})
	// Before the window has a size, a frame draws nothing.
	g := newFixture(t)
	g.a.Handle(platform.FrameEvent{})
	if len(g.win.Presented()) != 0 {
		t.Error("a frame was presented before the window had a size")
	}
}

func TestNoDocumentShowsAHintAndDisablesTheToolbar(t *testing.T) {
	f := newFixture(t)
	f.start()
	f.a.Handle(platform.FrameEvent{})
	shots := f.win.Presented()
	img := shots[len(shots)-1]
	// The hint is drawn as ink in the middle of the empty content area.
	ink := false
	for y := winH/2 - 30; y < winH/2+30 && !ink; y++ {
		for x := winW/2 - 150; x < winW/2+150; x++ {
			if c := img.RGBAAt(x, y); c != img.RGBAAt(5, y) {
				ink = true
				break
			}
		}
	}
	if !ink {
		t.Error("the empty window shows no hint")
	}
	if !f.a.toolbar.NoDocument {
		t.Error("the toolbar shows the document controls with nothing open")
	}
	if f.win.Title() != "Viewrab" {
		t.Errorf("title = %q", f.win.Title())
	}
	// Buttons that need a document do nothing without one.
	for _, id := range []widget.ButtonID{widget.ButtonPrev, widget.ButtonNext, widget.ButtonZoomOut, widget.ButtonZoomIn, widget.ButtonZoomMode} {
		f.a.toolbarAction(widget.Action{Kind: widget.ActionButton, Index: int(id)})
	}
	f.key('x', 0) // a key with no document to receive it
	f.a.Handle(platform.ScrollEvent{DY: 5})
}

func TestCtrlWClosesTheWindow(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 1))
	if !f.a.Handle(platform.KeyEvent{Rune: 'w', Down: true, Mods: platform.Ctrl}) {
		t.Error("Ctrl+W did not close the window")
	}
	// The shortcuts of tabs are gone: Ctrl+T and Ctrl+1 do nothing.
	g := newFixture(t)
	g.open(g.pdf("a.pdf", 1))
	g.key('t', platform.Ctrl)
	g.key('1', platform.Ctrl)
	if g.a.quitting || g.name() != "a.pdf" {
		t.Error("a former tab shortcut acted")
	}
}

func TestToolbarButtonsDriveTheDocument(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 4))
	view := f.a.doc.view
	f.a.Handle(platform.FrameEvent{}) // brings the toolbar state up to date

	if !f.a.toolbar.Disabled[widget.ButtonPrev] || f.a.toolbar.Disabled[widget.ButtonNext] {
		t.Errorf("on the first page: prev disabled %v, next disabled %v", f.a.toolbar.Disabled[widget.ButtonPrev], f.a.toolbar.Disabled[widget.ButtonNext])
	}
	f.clickButton(widget.ButtonNext)
	if view.Page() != 1 {
		t.Errorf("Next -> page %d", view.Page())
	}
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonPrev)
	if view.Page() != 0 {
		t.Errorf("Prev -> page %d", view.Page())
	}
	f.a.Handle(platform.FrameEvent{})
	// On the last page Next is disabled.
	view.GoToPage(3)
	f.a.Handle(platform.FrameEvent{})
	if !f.a.toolbar.Disabled[widget.ButtonNext] {
		t.Error("Next is enabled on the last page")
	}

	before := view.Layout().Scale()
	f.clickButton(widget.ButtonZoomIn)
	if view.Layout().Scale() <= before {
		t.Error("Zoom in did not zoom in")
	}
	f.clickButton(widget.ButtonZoomOut)
	f.clickButton(widget.ButtonZoomOut)
	if view.Layout().Scale() >= before {
		t.Error("Zoom out did not zoom out")
	}
	view.Layout().SetMode(0)
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonZoomMode)
	if view.ZoomLabel() == "100%" || view.ZoomLabel() == "" {
		t.Errorf("zoom label %q", view.ZoomLabel())
	}
}

func TestToolbarOpenFindAndPDFA(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 1))
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonOpen)
	if f.a.messageKind != widget.MessageWarn { // no PickFiles option is set
		t.Errorf("Open without a dialog: kind %d message %q", f.a.messageKind, f.a.message)
	}
	f.clickButton(widget.ButtonFind)
	if !f.a.findBar.Open {
		t.Error("the Find button did not open the find bar")
	}
	f.a.s.opts.NewWindow = nil // as on a platform with a single window
	f.key('n', platform.Ctrl)
	if f.a.message != "Could not open a window: "+errNoWindows.Error() {
		t.Errorf("Ctrl+N message %q", f.a.message)
	}
}

// drain runs the next function that a background goroutine handed back through
// inbox. It fails the test if none arrives within five seconds.
func (f *fixture) drain() {
	f.t.Helper()
	select {
	case fn := <-f.a.inbox:
		fn()
	case <-time.After(5 * time.Second):
		f.t.Fatal("no background work came back")
	}
}

func TestPickOpensWhatTheDialogReturns(t *testing.T) {
	f := newFixture(t)
	b := f.pdf("picked.pdf", 1)
	f.a.opts.PickFiles = func() ([]string, error) { return []string{b}, nil }
	f.open(f.pdf("a.pdf", 1))
	f.key('o', platform.Ctrl)
	f.drain()
	if got := f.name(); got != "picked.pdf" {
		t.Errorf("after Ctrl+O: %q", got)
	}
	f.a.opts.PickFiles = func() ([]string, error) { return nil, errors.New("dialog failed") }
	f.key('o', platform.Ctrl)
	f.drain()
	if f.a.message != "dialog failed" || f.a.messageKind != widget.MessageBad {
		t.Errorf("message %q kind %d", f.a.message, f.a.messageKind)
	}
}

func TestOnlyOneFileDialogIsOpenAtATime(t *testing.T) {
	f := newFixture(t)
	release := make(chan struct{})
	calls := make(chan struct{}, 4)
	f.a.opts.PickFiles = func() ([]string, error) {
		calls <- struct{}{}
		<-release
		return nil, nil // the user cancelled
	}
	f.start()
	f.key('o', platform.Ctrl)
	f.key('o', platform.Ctrl) // while the first is still open
	f.a.toolbarAction(widget.Action{Kind: widget.ActionButton, Index: int(widget.ButtonOpen)})
	<-calls
	close(release)
	f.drain()
	select {
	case <-calls:
		t.Error("a second dialog was opened while the first was open")
	default:
	}
	// Once it has closed, another can be opened.
	f.a.opts.PickFiles = func() ([]string, error) { return nil, nil }
	f.key('o', platform.Ctrl)
	f.drain()
}

func TestControlQQuits(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 1))
	if !f.a.Handle(platform.KeyEvent{Rune: 'q', Down: true, Mods: platform.Ctrl}) {
		t.Error("Ctrl+Q did not quit")
	}
	if f.a.Handle(platform.KeyEvent{Rune: 'q', Down: true}) {
		t.Error("a plain q quit")
	}
	if f.a.Handle(platform.KeyEvent{Rune: 'q', Mods: platform.Ctrl}) {
		t.Error("releasing Ctrl+Q quit")
	}
}

func TestMessagesExpire(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 1))
	before := len(f.timers) // the dock's, as the document opens
	f.a.say(widget.MessageOK, "hello")
	if len(f.timers) != before+1 {
		t.Fatalf("%d timers scheduled", len(f.timers)-before)
	}
	f.a.Handle(platform.FrameEvent{})
	if f.a.toast.Message != "hello" {
		t.Errorf("message not shown: %q", f.a.toast.Message)
	}
	f.now = f.now.Add(messageTime + time.Second)
	f.timers[before]() // the timer asks for a redraw
	f.a.Handle(platform.FrameEvent{})
	if f.a.toast.Message != "" || f.a.message != "" {
		t.Errorf("message still shown: %q", f.a.toast.Message)
	}
}

func TestPointerRoutingAndHover(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 2))
	f.a.Handle(platform.FrameEvent{})
	r := f.a.toolbar.ButtonRect(widget.ButtonOpen)
	// Moving the pointer from the toolbar onto the page leaves the toolbar.
	f.pointer(platform.Move, platform.None, r.Min.X+3, r.Min.Y+3)
	if f.a.hover != sectionToolbar {
		t.Errorf("hover = %d", f.a.hover)
	}
	f.pointer(platform.Move, platform.None, 400, 300)
	if f.a.hover != sectionContent {
		t.Errorf("hover = %d", f.a.hover)
	}
	// A press on the page, or on the status line, belongs to no widget.
	f.pointer(platform.Press, platform.Left, 400, 300)
	f.pointer(platform.Release, platform.Left, 400, 300)
	f.click(400, winH-5)
	// The pointer leaving the window ends the hover.
	f.pointer(platform.Leave, platform.None, 0, 0)
	if f.a.hover != sectionNone {
		t.Errorf("hover after leaving = %d", f.a.hover)
	}
	// Events with no section under them, such as beyond the window, are harmless.
	f.pointer(platform.Move, platform.None, winW+50, -20)
	if s := f.a.hit(image.Pt(-1, -1)); s != sectionNone {
		t.Errorf("section outside the window = %d", s)
	}
	if o := f.a.origin(sectionNone); o != (image.Point{}) {
		t.Errorf("origin of nothing = %v", o)
	}
}

func TestScrollAndKeysReachTheView(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 5))
	view := f.a.doc.view
	f.a.Handle(platform.ScrollEvent{DY: 10})
	if view.Layout().Scroll().Y == 0 {
		t.Error("the wheel did not scroll")
	}
	y := view.Layout().Scroll().Y
	f.special(platform.KeyPageDown, 0)
	if view.Layout().Scroll().Y <= y {
		t.Error("Page Down did not scroll")
	}
	// A key release is ignored, and so is a key the view does not use.
	f.a.Handle(platform.KeyEvent{Key: platform.KeyDown})
	f.special(platform.KeyTab, 0)
	f.a.Handle(platform.FocusEvent{Focused: true})
	// Ctrl+0 is not an app shortcut, so the view handles it.
	f.key('+', platform.Ctrl)
	f.key('0', platform.Ctrl)
	if view.ZoomLabel() != pageview.DefaultZoom.Label {
		t.Errorf("Ctrl+0 left zoom %q", view.ZoomLabel())
	}
}

func TestResizeRelaysOutTheDocument(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 1))
	f.a.Handle(platform.ResizeEvent{Size: platform.Size{W: 500, H: 400}, Scale: 1})
	content := f.a.content()
	if vp := f.a.doc.view.Layout().Viewport(); vp != image.Pt(content.Dx(), content.Dy()) || content.Dx() != 500 {
		t.Errorf("viewport %v, content %v", vp, content)
	}
	// A window too small for the bar still draws, with no room for the
	// pages.
	f.a.Handle(platform.ResizeEvent{Size: platform.Size{W: 40, H: 30}, Scale: 1})
	f.a.Handle(platform.FrameEvent{})
	if tiny := f.a.content(); !tiny.Empty() || tiny.Max != image.Pt(40, 30) {
		t.Errorf("tiny layout: content %v", tiny)
	}
}

func TestHandleReportsQuit(t *testing.T) {
	f := newFixture(t)
	if f.a.Handle(platform.CloseEvent{}) != true {
		t.Error("a close request did not quit")
	}
	if f.a.Handle(platform.FrameEvent{}) {
		t.Error("a frame quit the app")
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 281927: "275 KB", 5 << 20: "5.0 MB", 3 << 30: "3.0 GB", 5 << 40: "5120 GB",
	} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestNewReportsFaceFailures(t *testing.T) {
	boom := errors.New("boom")
	orig := newFace
	defer func() { newFace = orig }()
	var plat platform.Fake
	w, _ := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: 100, H: 100}})
	// Every face of the interface is made in turn: the text, small and bold
	// ones, then the card's bold, title and hero ones.
	for fail := 1; fail <= 6; fail++ {
		calls := 0
		newFace = func(size float64, bold bool) (*text.Face, error) {
			calls++
			if calls == fail {
				return nil, boom
			}
			return orig(size, bold)
		}
		if _, err := New(w, Options{}); !errors.Is(err, boom) {
			t.Errorf("failure of face %d: %v", fail, err)
		}
	}
	newFace = orig
	origMono := newMonoFace
	defer func() { newMonoFace = origMono }()
	newMonoFace = func(float64) (*text.Face, error) { return nil, boom }
	if _, err := New(w, Options{}); !errors.Is(err, boom) {
		t.Errorf("failure of the monospace face: %v", err)
	}
}

func TestOpenReportsAViewThatCannotBeBuilt(t *testing.T) {
	f := newFixture(t)
	f.start()
	boom := errors.New("view failed")
	orig := newView
	defer func() { newView = orig }()
	newView = func(pageview.Document, image.Point, pageview.Options, func()) (*pageview.View, error) {
		return nil, boom
	}
	f.a.Open(f.pdf("a.pdf", 1))
	if f.a.doc != nil || f.a.messageKind != widget.MessageBad {
		t.Errorf("doc %v, message %q", f.a.doc, f.a.message)
	}
}

func TestNewAppliesDefaults(t *testing.T) {
	var plat platform.Fake
	w, _ := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: 400, H: 300}})
	a, err := New(w, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if a.opts.Palette != theme.Light() || a.opts.Verify == nil || a.opts.Inspect == nil || a.opts.Now == nil || a.opts.AfterFunc == nil {
		t.Error("defaults were not applied")
	}
	// The default AfterFunc runs its function after the delay.
	fired := make(chan struct{})
	a.opts.AfterFunc(time.Millisecond, func() { close(fired) })
	select {
	case <-fired:
	case <-time.After(5 * time.Second):
		t.Fatal("the default AfterFunc never fired")
	}
	if a.opts.Now().IsZero() {
		t.Error("the default clock is zero")
	}
}

// waitFor polls until cond holds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestRunDrivesTheWindow(t *testing.T) {
	var plat platform.Fake
	w, _ := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
	fw := w.(*platform.FakeWindow)
	dir := t.TempDir()
	path := testpdf.Write(t, dir, "run.pdf", testpdf.BuildPages([][2]int{{200, 300}, {200, 300}}))

	// A fixture with the same document gives the position of the menu's button,
	// of its item that checks the document, and of the panel that opens.
	ref := newFixture(t)
	ref.open(path)
	ref.a.Handle(platform.FrameEvent{})
	bx, by := mid(ref.a.toolbar.ButtonRect(widget.ButtonMenu))
	ref.clickButton(widget.ButtonMenu)
	ref.a.Handle(platform.FrameEvent{})
	// Without a print dialog or further windows, the items are the same.
	ix, iy := mid(ref.a.menu.ItemRect(slices.Index(ref.a.menu.Items, "Check PDF/A…")))
	ref.special(platform.KeyEscape, 0)
	ref.a.setSide(sidePDFA)
	ref.a.Handle(platform.FrameEvent{})
	panel := ref.a.panelRect()

	errc := make(chan error, 1)
	go func() {
		errc <- Run(w, []string{path}, Options{
			Verify: func(context.Context, string, string) (pdfa.Report, error) {
				return pdfa.Report{Valid: true}, nil
			},
		})
	}()
	// The fake window starts with a resize and a frame: the file opens and is drawn.
	waitFor(t, "the first page to be rendered and presented", func() bool {
		for _, img := range fw.Presented() {
			if img.RGBAAt(winW/2, 200) == (color.RGBA{255, 0, 0, 255}) { // the page, rendered
				return true
			}
		}
		return false
	})
	if fw.Title() != "run.pdf — Viewrab" {
		t.Errorf("title = %q", fw.Title())
	}

	// The menu's item opens the panel and checks in the background; the result comes back through the event loop and shows in
	// the panel in the OK colour.
	ok := theme.Light().OK
	okPixel := color.RGBA{ok.R, ok.G, ok.B, 255}
	click := func(x, y int) {
		fw.Send(platform.PointerEvent{Kind: platform.Move, X: float64(x), Y: float64(y)})
		fw.Send(platform.PointerEvent{Kind: platform.Press, Button: platform.Left, X: float64(x), Y: float64(y)})
		fw.Send(platform.PointerEvent{Kind: platform.Release, Button: platform.Left, X: float64(x), Y: float64(y)})
	}
	click(bx, by)
	click(ix, iy)
	waitFor(t, "the verification result in the panel", func() bool {
		shots := fw.Presented()
		if len(shots) == 0 {
			return false
		}
		img := shots[len(shots)-1]
		for y := panel.Min.Y; y < panel.Max.Y; y++ {
			for x := panel.Min.X; x < panel.Max.X; x++ {
				if img.RGBAAt(x, y) == okPixel {
					return true
				}
			}
		}
		return false
	})

	fw.Send(platform.CloseEvent{})
	select {
	case err := <-errc:
		if err != nil {
			t.Errorf("Run = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after the window closed")
	}
	if !fw.Closed() {
		t.Error("the window was left open")
	}
}

func TestRunEndsWhenTheEventStreamEnds(t *testing.T) {
	var plat platform.Fake
	w, _ := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: 300, H: 200}})
	errc := make(chan error, 1)
	go func() { errc <- Run(w, nil, Options{}) }()
	w.(*platform.FakeWindow).Close()
	select {
	case err := <-errc:
		if err != nil {
			t.Errorf("Run = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return when the stream ended")
	}
}

func TestRunReportsFailuresToCreateTheApp(t *testing.T) {
	orig := newFace
	defer func() { newFace = orig }()
	boom := errors.New("no font")
	newFace = func(float64, bool) (*text.Face, error) { return nil, boom }
	var plat platform.Fake
	w, _ := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: 300, H: 200}})
	if err := Run(w, nil, Options{}); !errors.Is(err, boom) {
		t.Errorf("Run = %v", err)
	}
	if !w.(*platform.FakeWindow).Closed() {
		t.Error("the window was left open")
	}
}

// content returns the content area, the page view's place in the window.
func (f *fixture) content() image.Rectangle {
	return f.a.content()
}

func TestDraggingThePageScrollsIt(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 6))
	c := f.content()
	view := f.a.current().view
	x, y := c.Min.X+c.Dx()/2, c.Min.Y+c.Dy()/2
	f.pointer(platform.Move, platform.None, x, y)
	if s := view.Layout().Scroll(); s != (image.Point{}) {
		t.Fatalf("a new document opened scrolled to %v", s)
	}
	if got := view.ZoomLabel(); got != "150%" {
		t.Fatalf("a new document opened at zoom %q", got)
	}
	f.pointer(platform.Press, platform.Middle, x, y)
	f.pointer(platform.Move, platform.None, x, y-60)
	if got := view.Layout().Scroll().Y; got != 60 {
		t.Fatalf("dragging up by 60 scrolled to %d", got)
	}
	// The drag goes on beyond the content area, into the toolbar.
	f.pointer(platform.Move, platform.None, x, 2)
	if got := view.Layout().Scroll().Y; got <= 60 {
		t.Errorf("dragging out of the content area stopped the drag: scroll %d", got)
	}
	f.pointer(platform.Release, platform.Middle, x, 2)
	at := view.Layout().Scroll()
	f.pointer(platform.Move, platform.None, x, y+100)
	if view.Layout().Scroll() != at {
		t.Error("the page followed the pointer after the button was released")
	}
}

func TestPointerOverContentWithNoDocumentIsIgnored(t *testing.T) {
	f := newFixture(t)
	f.start()
	c := f.content()
	f.pointer(platform.Press, platform.Left, c.Min.X+10, c.Min.Y+10)
	f.pointer(platform.Release, platform.Left, c.Min.X+10, c.Min.Y+10)
}

// TestTheScrollbarDragsThroughThePages verifies that the thumb at the right
// edge scrolls the pages, with the page it is at beside it.
func TestTheScrollbarDragsThroughThePages(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 12))
	c := f.content()
	view := f.a.current().view
	// The last few pixels are the window's frame, which resizes it.
	x, tip := c.Max.X-10, image.Rect(c.Max.X-120, c.Max.Y-60, c.Max.X-20, c.Max.Y)
	shot := func() *image.RGBA {
		f.a.Handle(platform.FrameEvent{})
		shots := f.win.Presented()
		return shots[len(shots)-1]
	}
	f.pointer(platform.Move, platform.None, x, c.Min.Y+5)
	f.pointer(platform.Press, platform.Left, x, c.Min.Y+5)
	if view.Page() != 0 {
		t.Errorf("pressing the thumb went to page %d", view.Page()+1)
	}
	f.pointer(platform.Move, platform.None, x, c.Max.Y+200) // past its end
	if view.Page() != 11 {
		t.Errorf("dragging to the bottom went to page %d of 12", view.Page()+1)
	}
	held := shot()
	f.pointer(platform.Release, platform.Left, x, c.Max.Y)
	released := shot()
	differs := false
	for y := tip.Min.Y; y < tip.Max.Y; y++ {
		for x := tip.Min.X; x < tip.Max.X; x++ {
			differs = differs || held.RGBAAt(x, y) != released.RGBAAt(x, y)
		}
	}
	if !differs {
		t.Error("no page number beside the dragged thumb")
	}
}

func TestWheelZoomUsesPointerPositionRelativeToTheContent(t *testing.T) {
	for name, zoom := range map[string]func(x, y float64) platform.Event{
		"ctrl+wheel": func(x, y float64) platform.Event {
			return platform.ScrollEvent{DY: -10, X: x, Y: y, Mods: platform.Ctrl}
		},
		"pinch": func(x, y float64) platform.Event { return platform.ZoomEvent{Factor: 1.25, X: x, Y: y} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.open(f.pdf("a.pdf", 6))
			c := f.content()
			view := f.a.current().view
			view.Layout().ScrollTo(image.Pt(0, 500))
			at := image.Pt(c.Dx()/2, c.Dy()/2) // in content coordinates, on a page
			page, pt, ok := view.Layout().HitPage(at)
			if !ok {
				t.Fatal("no page under the pointer")
			}
			scale := view.Layout().Scale()
			f.a.Handle(zoom(float64(c.Min.X+at.X), float64(c.Min.Y+at.Y)))
			if view.Layout().Scale() == scale {
				t.Error("the zoom did not change")
			}
			got, gpt, ok := view.Layout().HitPage(at)
			if !ok || got != page || gpt.H-pt.H > 1 || pt.H-gpt.H > 1 {
				t.Errorf("under the pointer: page %d at %.1f, was page %d at %.1f", got, gpt.H, page, pt.H)
			}
		})
	}
}

func TestLaterLaunchesOpenInWindowsOfTheirOwn(t *testing.T) {
	var plat platform.Fake
	newWindow := func() (platform.Window, error) {
		return plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
	}
	w, _ := newWindow()
	fw := w.(*platform.FakeWindow)
	dir := t.TempDir()
	first := testpdf.Write(t, dir, "first.pdf", testpdf.BuildPages([][2]int{{200, 300}}))
	second := testpdf.Write(t, dir, "second.pdf", testpdf.BuildPages([][2]int{{200, 300}}))
	requests := make(chan instance.Request)
	done := make(chan error, 1)
	go func() { done <- Run(w, []string{first}, Options{Requests: requests, NewWindow: newWindow}) }()
	waitFor(t, "the first file", func() bool { return fw.Title() == "first.pdf — Viewrab" })

	// The file opens in a new window, which comes forward with the
	// launcher's token.
	requests <- instance.Request{Paths: []string{second}, Token: "launcher-token"}
	waitFor(t, "a second window", func() bool { return len(plat.Windows()) == 2 })
	sw := plat.Windows()[1]
	waitFor(t, "the second file", func() bool { return sw.Title() == "second.pdf — Viewrab" })
	waitFor(t, "the window to be activated", func() bool { return slices.Equal(sw.Activations(), []string{"launcher-token"}) })
	if fw.Title() != "first.pdf — Viewrab" || len(fw.Activations()) != 0 {
		t.Errorf("the first window changed: %q, activations %v", fw.Title(), fw.Activations())
	}
	// The window keeps working after the request channel is closed.
	close(requests)
	fw.Send(platform.CloseEvent{})
	sw.Send(platform.CloseEvent{})
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the close events")
	}
}

// pump hands the app the window's queued events until done reports one.
func (f *fixture) pump(done func(platform.Event) bool) {
	f.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case ev := <-f.win.Events():
			f.a.Handle(ev)
			if done(ev) {
				return
			}
		case <-timeout:
			f.t.Fatal("the awaited window event never came")
		}
	}
}

// textFixture opens a document whose two pages read "alpha beta" and "beta
// gamma", and returns the fixture.
func textFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	path := testpdf.Write(t, f.dir, "text.pdf", testpdf.BuildText([]string{"alpha beta", "beta gamma"}))
	f.open(path)
	return f
}

// settled waits until the active view's search has finished and returns its
// status.
func settled(t *testing.T, f *fixture) (current, total int) {
	t.Helper()
	view := f.a.current().view
	var searching bool
	waitFor(t, "the search to finish", func() bool {
		current, total, searching = view.FindStatus()
		return !searching
	})
	return current, total
}

func TestCtrlFOpensTheFindBarAndSearches(t *testing.T) {
	f := textFixture(t)
	if f.a.findBar.Open {
		t.Fatal("the find bar starts open")
	}
	f.key('f', platform.Ctrl)
	if !f.a.findBar.Open || f.a.findDoc != f.a.current() {
		t.Fatal("Ctrl+F did not open the find bar")
	}
	for _, r := range "beta" {
		f.key(r, 0)
	}
	if string(f.a.findBar.Text) != "beta" {
		t.Fatalf("typed %q", string(f.a.findBar.Text))
	}
	if cur, total := settled(t, f); cur != 1 || total != 2 {
		t.Fatalf("match %d of %d, want 1 of 2", cur, total)
	}
	f.a.Handle(platform.FrameEvent{}) // the bar shows the count
	if f.a.findBar.Current != 1 || f.a.findBar.Total != 2 {
		t.Errorf("bar shows %d of %d", f.a.findBar.Current, f.a.findBar.Total)
	}
	f.special(platform.KeyEnter, 0)
	if cur, _, _ := f.a.current().view.FindStatus(); cur != 2 {
		t.Errorf("Enter went to match %d, want 2", cur)
	}
	f.special(platform.KeyEnter, platform.Shift)
	if cur, _, _ := f.a.current().view.FindStatus(); cur != 1 {
		t.Errorf("Shift+Enter went to match %d, want 1", cur)
	}
	f.special(platform.KeyBackspace, 0)
	if cur, total := settled(t, f); total != 2 || cur < 1 { // "bet" still matches twice
		t.Errorf("after backspace: %d of %d", cur, total)
	}
	// Escape closes the bar and clears the search.
	f.special(platform.KeyEscape, 0)
	if f.a.findBar.Open {
		t.Error("Escape left the find bar open")
	}
	if _, total, _ := f.a.current().view.FindStatus(); total != 0 {
		t.Errorf("%d matches remain after closing", total)
	}
}

func TestClickingTheFindFieldStartsASearch(t *testing.T) {
	f := textFixture(t)
	f.clickButton(widget.ButtonFind)
	if !f.a.findBar.Open {
		t.Fatal("clicking the find field did not start a search")
	}
	f.a.Handle(platform.FrameEvent{})
	if !f.a.findBar.Open {
		t.Error("the find field does not show that it has the keys")
	}
	// The field has the keys; Escape ends the search and clears it.
	f.key('x', 0)
	if !f.a.findBar.Open || string(f.a.findBar.Text) != "x" {
		t.Errorf("typing: open %v text %q", f.a.findBar.Open, string(f.a.findBar.Text))
	}
	f.special(platform.KeyEscape, 0)
	if f.a.findBar.Open || len(f.a.findBar.Text) != 0 {
		t.Error("Escape did not end the search")
	}
	// The find button, lit while a search is open, ends it too.
	f.clickButton(widget.ButtonFind)
	f.a.Handle(platform.FrameEvent{})
	if !f.a.toolbar.On[widget.ButtonFind] {
		t.Error("the find button is not lit during a search")
	}
	f.clickButton(widget.ButtonFind)
	if f.a.findBar.Open {
		t.Error("the find button did not end the search")
	}
	// The toolbar's own handling of the field, which the find field normally
	// takes first, starts a search too.
	f.a.toolbarAction(widget.Action{Kind: widget.ActionButton, Index: int(widget.ButtonFind)})
	if !f.a.findBar.Open {
		t.Error("the toolbar's find button did not start a search")
	}
	f.special(platform.KeyEscape, 0)
	// Opening an open bar keeps its text. With no document the bar stays
	// closed.
	f.key('f', platform.Ctrl)
	f.a.findBar.SetText("kept")
	f.key('f', platform.Ctrl)
	if string(f.a.findBar.Text) != "kept" {
		t.Errorf("opening the bar again reset its text to %q", string(f.a.findBar.Text))
	}
	empty := newFixture(t)
	empty.start()
	empty.key('f', platform.Ctrl)
	if empty.a.findBar.Open {
		t.Error("the find bar opened with no document")
	}
}

func TestFindStartsFromTheSelectedText(t *testing.T) {
	f := textFixture(t)
	view := f.a.current().view
	c := f.content()
	waitFor(t, "the page's text", func() bool {
		f.a.Handle(platform.FrameEvent{})
		return view.Layout().Pages() > 0 && selectWord(f, view, c)
	})
	f.key('f', platform.Ctrl)
	if got := string(f.a.findBar.Text); got != "alpha" {
		t.Fatalf("the bar starts with %q, want the selected word", got)
	}
	if _, total := settled(t, f); total != 1 {
		t.Errorf("%d matches of the selected word, want 1", total)
	}
}

// selectWord double-clicks the first word of the first page, reporting whether
// anything came to be selected.
func selectWord(f *fixture, view interface{ HasSelection() bool }, c image.Rectangle) bool {
	f.a.current().view.ClearSelection()
	// The page is centred; "alpha" starts 20 points from its left and 100 from
	// its bottom (82 from its top in a 200 point page), at the page's scale.
	vr := f.a.current().view.Layout().ViewRect(0)
	scale := float64(vr.Dx()) / 200
	p := image.Pt(c.Min.X+vr.Min.X+int(30*scale), c.Min.Y+vr.Min.Y+int(90*scale))
	for range 2 {
		f.pointer(platform.Press, platform.Left, p.X, p.Y)
		f.pointer(platform.Release, platform.Left, p.X, p.Y)
	}
	return view.HasSelection()
}

func TestCopyTakesTheSelectionToTheClipboard(t *testing.T) {
	f := textFixture(t)
	f.key('c', platform.Ctrl)
	if f.a.message != "Nothing is selected" || f.win.Clipboard() != "" {
		t.Errorf("copying nothing: message %q, clipboard %q", f.a.message, f.win.Clipboard())
	}
	view := f.a.current().view
	waitFor(t, "a selection", func() bool {
		f.a.Handle(platform.FrameEvent{})
		return selectWord(f, view, f.content())
	})
	f.key('c', platform.Ctrl)
	if f.win.Clipboard() != "alpha" || f.a.messageKind != widget.MessageOK {
		t.Errorf("clipboard %q, message %q", f.win.Clipboard(), f.a.message)
	}
	// With no document, Ctrl+C does nothing.
	empty := newFixture(t)
	empty.start()
	empty.key('c', platform.Ctrl)
	if empty.win.Clipboard() != "" {
		t.Error("copy with no document set the clipboard")
	}
}

func TestPasteGoesIntoTheFindBar(t *testing.T) {
	f := textFixture(t)
	f.key('v', platform.Ctrl) // no bar: nothing is asked
	f.win.SetClipboard("gamma")
	f.key('f', platform.Ctrl)
	f.key('v', platform.Ctrl)
	f.pump(func(ev platform.Event) bool { _, ok := ev.(platform.PasteEvent); return ok })
	if string(f.a.findBar.Text) != "gamma" {
		t.Fatalf("pasted %q", string(f.a.findBar.Text))
	}
	if _, total := settled(t, f); total != 1 {
		t.Errorf("%d matches of the pasted text, want 1", total)
	}
	// A paste with the bar closed is ignored.
	f.special(platform.KeyEscape, 0)
	f.a.Handle(platform.PasteEvent{Text: "ignored"})
	if string(f.a.findBar.Text) == "gammaignored" {
		t.Error("a paste with the bar closed changed its text")
	}
}

func TestFindBarTakesKeysAndPointerButNotNavigation(t *testing.T) {
	f := textFixture(t)
	f.key('f', platform.Ctrl)
	view := f.a.current().view
	// Keys that move through the document still do.
	f.special(platform.KeyPageDown, 0)
	if view.Layout().Scroll().Y == 0 {
		t.Error("PageDown with the bar open did not scroll")
	}
	// Other keys, such as the arrows that move the caret, do not reach the view.
	before := view.Layout().Scroll()
	f.special(platform.KeyLeft, 0)
	f.special(platform.KeyHome, 0)
	if view.Layout().Scroll() != before {
		t.Error("a caret key scrolled the document")
	}
	// A click on the field's next button steps to the next match, and does
	// not reach the toolbar.
	for _, r := range "a" {
		f.key(r, 0)
	}
	settled(t, f)
	f.a.Handle(platform.FrameEvent{}) // which lays the dock out round the field
	f.click(mid(f.a.findBar.NextRect(f.a.findRect())))
	if cur, total := settled(t, f); total < 2 || cur != 2 {
		t.Errorf("after clicking next: match %d of %d, want 2", cur, total)
	}
	// A click in the content is for the page, and the search goes on.
	c := f.content()
	f.pointer(platform.Press, platform.Left, c.Min.X+5, c.Min.Y+c.Dy()/2)
	f.pointer(platform.Move, platform.None, c.Min.X+5, c.Min.Y+c.Dy()/2-30)
	f.pointer(platform.Release, platform.Left, c.Min.X+5, c.Min.Y+c.Dy()/2-30)
	if view.Layout().Scroll().Y == before.Y || !f.a.findBar.Open {
		t.Errorf("dragging the page: scrolled %v, find open %v", view.Layout().Scroll().Y != before.Y, f.a.findBar.Open)
	}
}

func TestReplacingTheDocumentClosesTheFindBar(t *testing.T) {
	f := textFixture(t)
	f.key('f', platform.Ctrl)
	f.a.Open(f.pdf("other.pdf", 1))
	f.a.Handle(platform.FrameEvent{})
	if f.a.findBar.Open || f.a.findDoc != nil {
		t.Error("the find bar stayed open on another document")
	}
}

func TestFirstLineOfASelection(t *testing.T) {
	long := strings.Repeat("é", 150)
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"one line", "one line"},
		{"  padded \nsecond", "padded"},
		{long, strings.Repeat("é", 100)},
	} {
		if got := firstLine(tc.in); got != tc.want {
			t.Errorf("firstLine(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFindActionsWithoutADocumentAreIgnored(t *testing.T) {
	f := newFixture(t)
	f.start()
	f.a.findAction(widget.FindEdited)
	f.a.findAction(widget.FindNext)
	f.a.closeFind()
}

func TestSelectAllSeedsTheFindBarWithItsFirstLine(t *testing.T) {
	f := textFixture(t)
	f.key('a', platform.Ctrl)
	f.key('f', platform.Ctrl)
	if got := string(f.a.findBar.Text); got != "alpha beta" {
		t.Errorf("the bar starts with %q, want the first line of the selection", got)
	}
}

func TestRenderOptionRendersThePagesOfEachPath(t *testing.T) {
	var plat platform.Fake
	w, _ := plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
	type call struct {
		path string
		page int
	}
	calls := make(chan call, 64)
	a, err := New(w, Options{
		Inspect: func(*gopdfrab.Document) pdfa.Info { return pdfa.Info{} },
		Render: func(_ context.Context, path string, page int, _ float64, region image.Rectangle) (*image.RGBA, error) {
			calls <- call{path, page}
			return image.NewRGBA(image.Rect(0, 0, region.Dx(), region.Dy())), nil
		},
		RenderWorkers: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.closeAll)
	path := testpdf.Write(t, t.TempDir(), "a.pdf", testpdf.BuildPages([][2]int{{200, 300}}))
	a.Handle(platform.ResizeEvent{Size: platform.Size{W: winW, H: winH}, Scale: 1})
	a.Open(path)
	a.Handle(platform.FrameEvent{})
	select {
	case c := <-calls:
		if c.path != a.doc.path || c.page != 0 {
			t.Errorf("rendered page %d of %q, want page 0 of %q", c.page, c.path, a.doc.path)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no page rendered through Options.Render")
	}
}

func TestPoolOptions(t *testing.T) {
	render := func(context.Context, string, int, float64, image.Rectangle) (*image.RGBA, error) { return nil, nil }
	for _, tc := range []struct {
		opts Options
		want pageview.PoolOptions
	}{
		{Options{}, pageview.PoolOptions{}},
		{Options{RenderWorkers: 3}, pageview.PoolOptions{}},
		{Options{Render: render}, pageview.PoolOptions{Workers: 1}},
		{Options{Render: render, RenderWorkers: 3}, pageview.PoolOptions{Workers: 3}},
	} {
		if got := poolOptions(tc.opts); got != tc.want {
			t.Errorf("poolOptions(Render set %v, RenderWorkers %d) = %+v, want %+v",
				tc.opts.Render != nil, tc.opts.RenderWorkers, got, tc.want)
		}
	}
}

// wordAt returns the window point over the word "alpha" of the text fixture.
func wordAt(f *fixture) image.Point {
	c := f.content()
	vr := f.a.current().view.Layout().ViewRect(0)
	scale := float64(vr.Dx()) / 200
	return image.Pt(c.Min.X+vr.Min.X+int(30*scale), c.Min.Y+vr.Min.Y+int(90*scale))
}

func TestATextCursorShowsOverText(t *testing.T) {
	f := textFixture(t)
	p := wordAt(f)
	waitFor(t, "the text cursor over text", func() bool {
		f.a.Handle(platform.FrameEvent{})
		f.pointer(platform.Move, platform.None, p.X, p.Y)
		return f.win.Cursor() == platform.CursorText
	})
	// Off the text, on the page's blank part, the cursor is the default one.
	vr := f.a.current().view.Layout().ViewRect(0).Add(f.content().Min)
	f.pointer(platform.Move, platform.None, vr.Min.X+5, vr.Min.Y+5)
	if f.win.Cursor() != platform.CursorDefault {
		t.Errorf("cursor off the text = %d", f.win.Cursor())
	}
}

func TestTheContextMenuCopiesAndSelectsAll(t *testing.T) {
	f := textFixture(t)
	view := f.a.current().view
	p := wordAt(f)
	waitFor(t, "the text read", func() bool {
		f.a.Handle(platform.FrameEvent{})
		return selectWord(f, view, f.content())
	})
	view.ClearSelection()
	// A right press opens the menu at the pointer, with Copy disabled while
	// nothing is selected, and leaves no section holding the pointer.
	f.pointer(platform.Press, platform.Right, p.X, p.Y)
	if !f.a.menu.Open || f.a.menuKind != menuContext || f.a.capture != sectionNone {
		t.Fatalf("menu open %v, kind %d, capture %d", f.a.menu.Open, f.a.menuKind, f.a.capture)
	}
	if r := f.a.menu.Rect(); r.Min != p {
		t.Errorf("menu at %v, want its corner at %v", r.Min, p)
	}
	const contextCopy, contextSelectAll = 0, 1
	if d := f.a.menu.Disabled; !d[contextCopy] || d[contextSelectAll] {
		t.Errorf("disabled = %v", f.a.menu.Disabled)
	}
	if f.win.Cursor() != platform.CursorDefault {
		t.Errorf("cursor over the menu = %d", f.win.Cursor())
	}
	f.pointer(platform.Release, platform.Right, p.X, p.Y)
	if !f.a.menu.Open {
		t.Fatal("the release of the right press closed the menu")
	}
	// Select All selects the document's text.
	r := f.a.menu.Rect()
	row := func(i int) image.Point {
		return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+4+i*26+13)
	}
	sel := row(contextSelectAll)
	f.click(sel.X, sel.Y)
	if f.a.menu.Open || !view.HasSelection() {
		t.Fatalf("after Select All: open %v, selection %v", f.a.menu.Open, view.HasSelection())
	}
	// Copy, now enabled, takes it to the clipboard.
	f.pointer(platform.Press, platform.Right, p.X, p.Y)
	f.pointer(platform.Release, platform.Right, p.X, p.Y)
	if f.a.menu.Disabled[contextCopy] {
		t.Error("Copy is disabled with text selected")
	}
	r = f.a.menu.Rect()
	cp := row(contextCopy)
	f.click(cp.X, cp.Y)
	if f.win.Clipboard() == "" || f.a.messageKind != widget.MessageOK {
		t.Errorf("clipboard %q, message %q", f.win.Clipboard(), f.a.message)
	}
	// Other menus show no shortcuts and nothing disabled.
	f.a.openZoomMenu()
	if slices.ContainsFunc(f.a.menu.Shortcuts, func(s string) bool { return s != "" }) || slices.Contains(f.a.menu.Disabled, true) {
		t.Error("the zoom menu kept the context menu's shortcuts")
	}
}

// TestDrawAtTheWindowScale verifies that a window of a dense display is
// presented at its device size, and made again when its scale changes.
func TestDrawAtTheWindowScale(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("doc.pdf", 1))
	for _, scale := range []float64{2, 1.5} {
		f.a.Handle(platform.ResizeEvent{Size: platform.Size{W: winW, H: winH}, Scale: scale})
		f.a.Handle(platform.FrameEvent{})
		shots := f.win.Presented()
		img := shots[len(shots)-1]
		if want := image.Rect(0, 0, int(winW*scale), int(winH*scale)); img.Rect != want {
			t.Errorf("scale %v: presented %v, want %v", scale, img.Rect, want)
		}
	}
}

// TestMovesRedrawOnlyWhatTheyChange verifies that a frame after the pointer
// moves redraws only what the move changed, and one after anything else the
// whole window: a mark left on the canvas, which a redraw paints over, shows
// what was redrawn.
func TestMovesRedrawOnlyWhatTheyChange(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 2))
	f.a.Handle(platform.FrameEvent{})
	magenta := color.RGBA{255, 0, 255, 255}
	marks := func() (onPages, onBar bool) {
		img := f.a.canvas.Img
		return img.RGBAAt(5, winH/2) == magenta, img.RGBAAt(winW/2, widget.BarHeight/2) == magenta
	}
	mark := func() {
		f.a.canvas.Img.SetRGBA(5, winH/2, magenta)
		f.a.canvas.Img.SetRGBA(winW/2, widget.BarHeight/2, magenta)
	}
	// Moving over the pages, where nothing changes, redraws nothing.
	f.pointer(platform.Move, platform.None, winW/2, winH/2)
	f.a.Handle(platform.FrameEvent{})
	mark()
	f.pointer(platform.Move, platform.None, winW/2+20, winH/2)
	f.a.Handle(platform.FrameEvent{})
	if pages, bar := marks(); !pages || !bar {
		t.Errorf("a move over the pages redrew: pages %v, bar %v", !pages, !bar)
	}
	// Moving onto a control redraws the controls and leaves the pages.
	x, y := mid(f.a.toolbar.ButtonRect(widget.ButtonMenu))
	f.pointer(platform.Move, platform.None, x, y)
	f.a.Handle(platform.FrameEvent{})
	if pages, bar := marks(); !pages || bar {
		t.Errorf("a move onto a control redrew: pages %v, bar %v", !pages, !bar)
	}
	// A key redraws everything.
	mark()
	f.key('+', platform.Ctrl)
	f.a.Handle(platform.FrameEvent{})
	if pages, bar := marks(); pages || bar {
		t.Errorf("a key left the marks: pages %v, bar %v", pages, bar)
	}
}

// TestDirtyRectanglesMerge verifies that rectangles to redraw that overlap
// are merged, and that too many are merged into one.
func TestDirtyRectanglesMerge(t *testing.T) {
	var d []image.Rectangle
	d = addDirty(d, image.Rect(0, 0, 10, 10))
	d = addDirty(d, image.Rect(5, 5, 20, 20)) // overlaps the first
	d = addDirty(d, image.Rect(2, 2, 4, 4))   // inside it
	if len(d) != 1 || d[0] != image.Rect(0, 0, 20, 20) {
		t.Errorf("overlapping rectangles gave %v", d)
	}
	for i := 1; i <= maxDirty; i++ {
		d = addDirty(d, image.Rect(100*i, 0, 100*i+10, 10))
	}
	if len(d) != 1 || d[0] != image.Rect(0, 0, 100*maxDirty+10, 20) {
		t.Errorf("too many rectangles gave %v", d)
	}
}

// TestFitSwitchesBetweenThePageAndItsWidth verifies that the fit control
// fits the whole page, and then the page's width.
func TestFitSwitchesBetweenThePageAndItsWidth(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 2))
	view := f.a.doc.view
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonFit)
	if got := view.ZoomPresetIndex(); got < 0 || pageview.ZoomPresets[got] != pageview.ZoomPresets[1] {
		t.Errorf("fit chose preset %d, want the whole page", got)
	}
	f.a.Handle(platform.FrameEvent{})
	f.clickButton(widget.ButtonFit)
	if got := view.ZoomPresetIndex(); got < 0 || pageview.ZoomPresets[got] != pageview.ZoomPresets[0] {
		t.Errorf("fit again chose preset %d, want the width", got)
	}
}
