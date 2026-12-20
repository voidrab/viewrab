// Package app is the viewer's window: it owns the document open in it, at most
// one, and wires the page view and the controls floating over it to one
// platform window.
package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/instance"
	"viewrab/internal/ui/pageview"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
	"viewrab/internal/ui/widget"
)

// messageTime is how long a message stays up.
const messageTime = 4 * time.Second

// Options configures an App. The zero value is usable; the function fields
// exist so tests can replace the parts that touch the system.
type Options struct {
	// Palette is the colour scheme to start with; the zero value means the
	// light one, or the dark one if Dark is set.
	Palette theme.Palette
	Dark    bool
	// SaveTheme, if not nil, is called when the user switches the theme,
	// with whether it is now dark, so that the choice can be kept.
	SaveTheme func(dark bool)
	// Themes, if not nil, delivers changes of the desktop's theme, true for
	// dark, which the window follows.
	Themes <-chan bool
	// PickFiles asks the user for files to open. Nil means the platform
	// provides no file dialog.
	PickFiles func() ([]string, error)
	// SaveFile asks the user where to save a converted copy, suggesting
	// suggested, and returns "" if they choose nowhere. Nil means the platform
	// provides no save dialog, and copies are saved at the suggested path.
	SaveFile func(suggested string) (string, error)
	// Print asks the user how to print the file at path, which password
	// opens if it is protected, and prints it. Nil means the platform cannot
	// print.
	Print func(path string, password []byte) error
	// Open opens the document at path with password, or nil, and returns it
	// with the file's size. Its error matches gopdfrab.ErrPasswordRequired
	// when the password does not open the document.
	// Nil means from the file system; a platform without one, such as the
	// browser, opens its files from where it keeps them.
	Open func(path string, password []byte) (doc *gopdfrab.Document, size int64, err error)
	// Places, if not nil, keeps where the user left each file.
	Places Places
	// Verify, Convert and Inspect default to the pdfa package's, which take
	// the document's password from the context.
	Verify  func(ctx context.Context, path, profile string) (pdfa.Report, error)
	Convert func(ctx context.Context, in, out, profile string) (pdfa.ConvertReport, error)
	Inspect func(doc *gopdfrab.Document) pdfa.Info
	// Signatures reads and checks a document's signatures; it defaults to
	// gopdfrab's, against the system's trusted roots.
	Signatures func(ctx context.Context, doc *gopdfrab.Document) ([]gopdfrab.Signature, error)
	// Now and AfterFunc default to the time package's.
	Now       func() time.Time
	AfterFunc func(d time.Duration, f func())
	// OpenURI opens the address of a link the user follows; nil means links
	// to addresses do nothing.
	OpenURI func(uri string)
	// Requests, if not nil, delivers requests from later launches of the
	// program to open files, each of which opens in a window of its own.
	Requests <-chan instance.Request
	// NewWindow opens another window, for Ctrl+N and for each file opened
	// beyond the first. Nil means the program has a single window.
	NewWindow func() (platform.Window, error)
	// Version is the program's version, shown in the About dialog; empty
	// means a development build.
	Version string
	// Render, if not nil, renders page, counted from zero, of the document at
	// path in place of the document's own rendering, with the semantics of
	// pageview.Options.Render. RenderWorkers is the number of renders that may
	// run at once, those of one document among them; zero means one. It is for
	// platforms that render in other workers, such as the browser.
	Render        func(ctx context.Context, path string, page int, scale float64, region image.Rectangle) (*image.RGBA, error)
	RenderWorkers int
	// Stamp, if not nil, returns what changes when the file at path does,
	// such as FileStamp, and the document shown is reloaded when it changes.
	Stamp func(path string) (string, error)
}

// Places keeps where in each file the user was when it was last closed. Its
// methods may be called from several goroutines.
type Places interface {
	// Place returns the place kept for the file at path, if there is one.
	Place(path string) (pageview.Place, bool)
	// SetPlace keeps p for the file at path.
	SetPlace(path string, p pageview.Place)
}

// withDefaults returns opts with the zero fields that have defaults set.
func (opts Options) withDefaults() Options {
	if opts.Palette == (theme.Palette{}) {
		opts.Palette = theme.Of(opts.Dark)
	}
	if opts.Open == nil {
		opts.Open = openFile
	}
	if opts.Verify == nil {
		opts.Verify = pdfa.Verify
	}
	if opts.Convert == nil {
		opts.Convert = pdfa.Convert
	}
	if opts.Inspect == nil {
		opts.Inspect = pdfa.Inspect
	}
	if opts.Signatures == nil {
		opts.Signatures = readSignatures
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.AfterFunc == nil {
		opts.AfterFunc = func(d time.Duration, f func()) { time.AfterFunc(d, f) }
	}
	return opts
}

// close releases the document's view and file.
func (d *document) close() {
	if d.unwatch != nil {
		close(d.unwatch)
	}
	d.stopSignatures()
	d.view.Close()
	d.doc.Close()
}

// newFace and newView are replaced by tests to force their failures. Each
// call makes its face from a family of its own: a face is not safe to draw
// with from two goroutines, and each window runs in one of its own.
var (
	newFace = func(size float64, bold bool) (*text.Face, error) { return text.Sans().Face(size, bold) }
	// newMonoFace makes the faces codes are set in.
	newMonoFace = func(size float64) (*text.Face, error) { return text.Mono().Face(size, false) }
	newView     = pageview.New
)

// document is one open PDF, shown in one window.
type document struct {
	path, name       string
	password         []byte // what opened it, or nil
	bytes            int64
	version, claimed string
	doc              *gopdfrab.Document
	view             *pageview.View
	// result is what the PDF/A panel shows for the document, or nil before
	// its first check.
	result *widget.PanelResult
	// sigs are the document's signatures once sigsReady is set, or sigErr
	// says why they could not be read. sigCheck is their check, which runs
	// from when the document opens.
	sigs      []gopdfrab.Signature
	sigsReady bool
	sigErr    string
	sigCheck  *sigCheck
	// unwatch, closed when the document closes, ends the watch of its file.
	unwatch chan struct{}
}

// section is the part of the window the pointer works on.
type section int

const (
	sectionNone    section = iota
	sectionToolbar         // the floating controls
	sectionContent
	sectionPanel
	sectionFrame // the window's edges, which resize it
)

// App is one of the viewer's windows.
type App struct {
	s    *session
	win  platform.Window
	opts Options

	face *text.Face

	// pool renders the pages of the documents of every window, under one
	// memory budget.
	pool *pageview.Pool

	toolbar  *widget.Toolbar
	toast    *widget.Toast
	certSig  int          // the signature the certificate popover shows, while it is open
	faces    widget.Faces // the faces of the cards and the empty state
	menu     *widget.Menu // the zoom, application or context menu
	menuKind menuKind     // which of them it is
	menuDo   []func()     // what each of its items does
	about    *widget.About
	certs    *widget.CertDialog // the details of a signature
	password *widget.PasswordDialog
	locked   string // the file password asks for, or ""

	doc *document // the document shown, or nil

	size   platform.Size
	scale  float64 // the window's device pixels per logical pixel
	canvas *paint.Canvas
	// whole asks the next frame to redraw the whole window, and dirty is
	// what else it must redraw. whole may be set from any goroutine, as the
	// page view's renders finish; dirty only from the window's.
	whole atomic.Bool
	dirty []image.Rectangle

	// dock is how far the dock has faded. dockDirty asks the next frame to
	// redraw it; it may be set from any goroutine.
	dock      dockState
	dockDirty atomic.Bool

	// glow is the backdrop behind the pages, made for the canvas's size and
	// the palette it was made in.
	glow    *image.RGBA
	glowPal theme.Palette
	pending []string // files to open once the window has a size
	// token, if set, is the activation token to bring the window forward with
	// once it has a size.
	token string

	capture section // the section a pressed pointer button belongs to
	hover   section

	title        string // the window title last set
	message      string
	messageKind  widget.MessageKind
	messageUntil time.Time

	findBar *widget.FindBar
	findDoc *document // the document searched while findBar.Open is set

	pageDoc   *document // the document whose page number is being typed
	hintHover bool      // the pointer is over the empty state's open button

	side sidePanel // the card wanted; it shows with a document

	panel    *widget.Panel
	panelDoc *document // the document it showed last
	profiles []pdfa.Profile
	job      *job // the verification or conversion running, or nil

	sigPanel    *widget.SignaturePanel
	sigPanelDoc *document // the document it showed last

	// The window as the compositor shows it: decorated by it, or with the
	// toolbar as its title bar; maximised or not.
	decorated, maximized, fullscreen bool
	cursor                           platform.Cursor // the cursor last set
	titlePress                       time.Time       // when the title bar was last pressed
	quitting                         bool            // the window's close control was clicked

	picking  bool          // a file dialog is open
	printing bool          // the print dialog is open
	inbox    chan func()   // work finished off the event loop, run on it
	done     chan struct{} // closed when the event loop has ended

	dropTint bool // whether a drop on the content area is wanted
}

// New returns an App for win, the only window of its own session.
func New(win platform.Window, opts Options) (*App, error) {
	return newSession(opts.withDefaults()).newApp(win)
}

// newApp returns an App for win in session s.
func newApp(s *session, win platform.Window) (*App, error) {
	opts := s.options()
	face, err := newFace(theme.FontSize, false)
	if err != nil {
		return nil, err
	}
	small, err := newFace(theme.SmallFontSize, false)
	if err != nil {
		return nil, err
	}
	bold, err := newFace(theme.FontSize+2, true)
	if err != nil {
		return nil, err
	}
	faces := widget.Faces{Text: face, Small: small}
	for _, f := range []struct {
		to   **text.Face
		size float64
	}{{&faces.Bold, theme.FontSize}, {&faces.Title, theme.TitleSize}, {&faces.Hero, theme.HeroSize}} {
		if *f.to, err = newFace(f.size, true); err != nil {
			return nil, err
		}
	}
	if faces.Mono, err = newMonoFace(theme.MonoSize); err != nil {
		return nil, err
	}
	a := &App{s: s, win: win, opts: opts, face: face, faces: faces, pool: s.pool, inbox: make(chan func(), 64), done: make(chan struct{})}
	a.toolbar = widget.NewToolbar(opts.Palette, face, small)
	a.menu = widget.NewMenu(opts.Palette, face)
	a.toast = widget.NewToast(opts.Palette, face)
	a.findBar = widget.NewFindBar(opts.Palette, face)
	a.profiles = pdfa.Profiles()
	var labels []string
	for _, p := range a.profiles {
		labels = append(labels, p.Label)
	}
	a.panel = widget.NewPanel(opts.Palette, faces, labels)
	a.about = widget.NewAbout(opts.Palette, face, small, bold)
	a.about.Version = opts.Version
	a.sigPanel = widget.NewSignaturePanel(opts.Palette, faces)
	a.certs = widget.NewCertDialog(opts.Palette, faces)
	a.password = widget.NewPasswordDialog(opts.Palette, faces)
	win.SetDark(opts.Palette.Dark)
	return a, nil
}

// Run shows paths in a new App on win and handles events until every window
// of the program has closed: win and those opened with opts.NewWindow. It
// returns after closing every document.
func Run(win platform.Window, paths []string, opts Options) error {
	s := newSession(opts.withDefaults())
	a, err := s.newApp(win)
	if err != nil {
		s.pool.Close()
		win.Close()
		return err
	}
	a.pending = append(a.pending, paths...)
	s.start(a)
	requests, themes := opts.Requests, opts.Themes
	for {
		select {
		case <-s.empty:
			s.wg.Wait()
			return nil
		case dark, ok := <-themes:
			if !ok {
				themes = nil // a closed channel would be ready for ever
				break
			}
			s.each(nil, func(a *App) { a.setTheme(dark) })
		case req, ok := <-requests:
			if !ok {
				requests = nil
				break
			}
			s.launch(req)
		}
	}
}

// loop handles the window's events, and the work posted to it, until the
// window closes, and then closes its documents.
func (a *App) loop() {
	defer close(a.done)
	defer a.closeAll()
	defer a.win.Close()
	events := a.win.Events()
	for {
		select {
		case ev, ok := <-events:
			if !ok || a.Handle(ev) {
				return
			}
		case f := <-a.inbox:
			f()
			if a.quitting {
				return
			}
			a.invalidate()
		}
	}
}

// post runs f on the window's event loop, and reports whether it will: not
// once the window has closed.
func (a *App) post(f func()) bool {
	select {
	case <-a.done:
		return false // the inbox may have room, but nothing reads it
	default:
	}
	select {
	case a.inbox <- f:
		return true
	case <-a.done:
		return false
	}
}

// bounds returns the whole window, in window coordinates.
// invalidate asks for a frame that redraws the whole window. It may be
// called from any goroutine.
func (a *App) invalidate() {
	a.whole.Store(true)
	a.win.Invalidate()
}

// invalidateIn asks for a frame that redraws the rectangles rs, leaving out
// the empty ones; none asks for nothing.
func (a *App) invalidateIn(rs ...image.Rectangle) {
	for _, r := range rs {
		if !r.Empty() {
			a.dirty = addDirty(a.dirty, r)
			a.win.Invalidate()
		}
	}
}

// maxDirty is how many rectangles a frame redraws apart, each in a pass of
// its own; beyond that they are merged.
const maxDirty = 4

// addDirty adds r to the rectangles to redraw, merging it with one it
// overlaps, and all of them into one when there are too many.
func addDirty(dirty []image.Rectangle, r image.Rectangle) []image.Rectangle {
	for i, d := range dirty {
		if d.Overlaps(r) || r.In(d) {
			dirty = slices.Delete(dirty, i, i+1)
			return addDirty(dirty, d.Union(r))
		}
	}
	if len(dirty) == maxDirty {
		for _, d := range dirty {
			r = r.Union(d)
		}
		return []image.Rectangle{r}
	}
	return append(dirty, r)
}

func (a *App) bounds() image.Rectangle { return image.Rect(0, 0, a.size.W, a.size.H) }

// noBar reports whether the window does without the bar along its top: when
// the desktop gives it a title bar, and in full screen.
func (a *App) noBar() bool { return a.decorated || a.fullscreen }

// barHeight returns the height of the bar along the top, if there is one.
func (a *App) barHeight() int {
	if a.noBar() {
		return 0
	}
	return widget.BarHeight
}

// content returns where the pages are: the window below the bar, if it has
// one, under the floating dock.
func (a *App) content() image.Rectangle {
	r := a.bounds()
	r.Min.Y = min(a.barHeight(), r.Max.Y)
	return r
}

// Card geometry, in pixels: the card's width, at most, and its margins from
// the window's edges, from the bar and from the dock.
const (
	cardWidth  = 380
	cardMargin = 16
)

// panelRect returns where the card is, which is empty when
// none shows: floating at the right, below the controls at the top, and above
// the dock when the dock reaches under it.
func (a *App) panelRect() image.Rectangle {
	if !a.showsPanel(a.doc != nil) {
		return image.Rectangle{}
	}
	w, h := a.size.W, a.size.H
	x1 := w - cardMargin
	x0 := max(x1-cardWidth, cardMargin)
	bottom := h - cardMargin
	if dock := a.toolbar.DockRect(); dock.Max.X+cardMargin > x0 {
		bottom = dock.Min.Y - cardMargin
	}
	top := min(a.barHeight()+cardMargin, h)
	return image.Rect(x0, top, x1, max(bottom, top))
}

// showsPanel reports whether a panel shows, the PDF/A or the signature
// panel, with documents open or not.
func (a *App) showsPanel(docs bool) bool { return a.side != sideNone && docs }

// Handle applies one event and reports whether the application should quit.
func (a *App) Handle(ev platform.Event) (quit bool) {
	switch ev := ev.(type) {
	case platform.CloseEvent:
		return true
	case platform.FocusEvent:
		if ev.Focused {
			a.s.focus(a)
		} else {
			a.printOpened() // the print dialog, if one is opening, has the focus
		}
	case platform.DragEvent:
		a.dragOver(ev)
	case platform.DropEvent:
		a.dropped(ev)
	case platform.ResizeEvent:
		a.scale = ev.Scale
		a.resize(ev.Size)
	case platform.FrameEvent:
		a.draw()
	case platform.PointerEvent:
		a.pointer(ev)
	case platform.StateEvent:
		a.decorated, a.maximized, a.fullscreen = ev.Decorated, ev.Maximized, ev.Fullscreen
		a.afterChange() // the bar, and with it the room of the pages, may change
	case platform.ScrollEvent:
		if a.scrollPanel(ev.X, ev.Y, ev.DY*panelScrollSpeed) {
			break
		}
		ev.X, ev.Y = a.inContent(ev.X, ev.Y)
		a.viewEvent(ev)
	case platform.PanEvent:
		if a.scrollPanel(ev.X, ev.Y, ev.DY) {
			break
		}
		ev.X, ev.Y = a.inContent(ev.X, ev.Y)
		a.viewEvent(ev)
	case platform.ZoomEvent:
		ev.X, ev.Y = a.inContent(ev.X, ev.Y)
		a.viewEvent(ev)
	case platform.KeyEvent:
		if a.key(ev) {
			return true
		}
	case platform.PasteEvent:
		switch {
		case a.password.Open:
			a.password.Paste(ev.Text)
		case a.findBar.Open:
			a.findAction(a.findBar.Paste(ev.Text))
		}
		a.invalidate()
	}
	return a.quitting
}

// scrollPanel scrolls the certificate dialog by dy pixels if it is open, or
// else the card if (x, y) is on it, and reports whether it scrolled
// either.
func (a *App) scrollPanel(x, y, dy float64) bool {
	r := a.panelRect()
	switch {
	case a.certs.Open:
		a.certs.Scroll(dy, a.bounds())
	case !image.Pt(int(x), int(y)).In(r):
		return false
	case a.side == sideSignatures:
		a.sigPanel.Scroll(dy, r.Size())
	default:
		a.panel.Scroll(dy, r.Size())
	}
	a.invalidate()
	return true
}

// inContent returns the window point (x, y) relative to the content.
func (a *App) inContent(x, y float64) (float64, float64) {
	o := a.origin(sectionContent)
	return x - float64(o.X), y - float64(o.Y)
}

// viewEvent hands ev to the document's view, and asks for a frame if it
// changed the view.
func (a *App) viewEvent(ev platform.Event) {
	if d := a.current(); d != nil && d.view.HandleEvent(ev) {
		a.invalidate()
	}
}

// current returns the document, or nil.
func (a *App) current() *document { return a.doc }

func (a *App) resize(size platform.Size) {
	// The canvas is made when drawing, at the size then, so that a burst of
	// resizes while the window is dragged allocates one canvas, not one each.
	a.size = size
	a.toolbar.Layout(image.Pt(size.W, size.H))
	if len(a.pending) > 0 {
		paths := a.pending
		a.pending = nil
		a.Open(paths...)
	}
	if a.token != "" {
		a.win.Activate(a.token)
		a.token = ""
	}
	a.afterChange()
}

// Open shows the first of paths in the window, in place of the document it
// shows, and each of the others in a window of its own, unless another window
// shows it already, which then comes forward. Files that cannot be opened are
// reported in a message.
func (a *App) Open(paths ...string) {
	if a.size == (platform.Size{}) {
		a.pending = append(a.pending, paths...)
		return
	}
	paths = absPaths(paths)
	if len(paths) == 0 {
		return
	}
	a.show(paths[0])
	if rest := paths[1:]; len(rest) > 0 {
		// It asks the other windows what they show, so it waits on their
		// event loops, not on this one.
		go a.s.openApart(rest, "", a, a)
	}
	a.afterChange()
}

// absPaths returns paths made absolute, each once, in order.
func absPaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		abs, _ := filepath.Abs(p)
		abs = cmp.Or(abs, p) // Abs fails only when the working directory is gone
		if !slices.Contains(out, abs) {
			out = append(out, abs)
		}
	}
	return out
}

// show opens path and shows it in place of the window's document, which is
// closed. It asks for the password of a file that needs one. A file that
// cannot be opened is reported in a message, and the document stays.
func (a *App) show(path string) {
	a.locked = ""
	a.password.Close()
	a.unlock(path, nil)
}

// unlock is show with password, or nil, to open the file with.
func (a *App) unlock(path string, password []byte) {
	// The file may be the one shown, opened again.
	a.keepPlace()
	d, err := a.load(path, password)
	switch {
	case errors.Is(err, gopdfrab.ErrPasswordRequired) && a.password.Open:
		a.password.Reject()
		return
	case errors.Is(err, gopdfrab.ErrPasswordRequired):
		a.askPassword(path)
		return
	}
	a.locked = ""
	a.password.Close()
	if err != nil {
		a.say(widget.MessageBad, fmt.Sprintf("Could not open %s: %v", filepath.Base(path), err))
		return
	}
	if old := a.doc; old != nil {
		// A search, or a page number being typed, belongs to the document.
		a.closeFind()
		a.endPageEdit(false)
		a.drop(old)
	}
	a.doc = d
	a.panel.Profile = a.claimedProfile(d)
	a.lingerDock(dockPeek) // so that the dock is seen
}

// keepPlace keeps where the document's view is, for when its file is next
// opened.
func (a *App) keepPlace() {
	if d := a.doc; d != nil && a.opts.Places != nil {
		a.opts.Places.SetPlace(d.path, d.view.Place())
	}
}

// shows reports whether the window shows path, or will once it has a size.
func (a *App) shows(path string) bool {
	return a.doc != nil && a.doc.path == path || path == a.locked && path != "" || slices.Contains(a.pending, path)
}

// empty reports whether the window shows no document, and none is on its way.
func (a *App) empty() bool { return a.doc == nil && a.locked == "" && len(a.pending) == 0 }

// openFile opens the document at path in the file system, for Options.Open.
// It reads the whole file first: a document mapped from its file would fault
// once the file is written over in place, as a program rebuilding it may do,
// while a copy stays whole until the document reloads.
func openFile(path string, password []byte) (*gopdfrab.Document, int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, errors.Unwrap(err)
	}
	doc, err := gopdfrab.OpenBytesWithPassword(data, password)
	if err != nil {
		return nil, 0, err
	}
	return doc, int64(len(data)), nil
}

// load opens path with password, or nil, and builds its view, at the place
// kept for it if there is one.
func (a *App) load(path string, password []byte) (*document, error) {
	doc, size, err := a.opts.Open(path, password)
	if err != nil {
		return nil, err
	}
	content := a.content()
	pal := a.opts.Palette
	d := &document{path: path, name: filepath.Base(path), bytes: size, doc: doc, password: password}
	// Inspect runs before newView, so the properties are read before any
	// render of doc starts.
	info := a.opts.Inspect(doc)
	d.version, d.claimed = info.Version, info.Claimed
	opts := pageview.Options{
		Pool: a.pool, OpenURI: a.opts.OpenURI, Gap: theme.PageGap, Margin: theme.PageMargin,
		// The view calls it on the window's event loop.
		OpenSignature: func(i int) { a.openSignature(d, i) },
		Background:    pal.Canvas, Selection: pal.Selection, Zoom: pageview.DefaultZoom,
		Backdrop: a.backdrop, Scrollbar: pal.Scrollbar,
	}
	opts.PageShadow, opts.ShadowDrop = pageShadow(pal)
	// Renderers elsewhere know only the file, not its password.
	if render := a.opts.Render; render != nil && password == nil {
		opts.Render = func(ctx context.Context, p *gopdfrab.Page, scale float64, region image.Rectangle) (*image.RGBA, error) {
			return render(ctx, path, p.Index(), scale, region)
		}
		opts.Parallel = a.opts.RenderWorkers
	}
	d.view, err = newView(doc, image.Pt(content.Dx(), content.Dy()), opts, a.invalidate)
	if err != nil {
		doc.Close()
		return nil, err
	}
	if a.opts.Places != nil {
		if p, ok := a.opts.Places.Place(path); ok {
			d.view.GoToPlace(p)
		}
	}
	// The first pages are rendered in the background, while the window
	// still shows what it showed.
	d.view.Prefetch()
	a.checkSignatures(d)
	a.watch(d)
	return d, nil
}

// drop closes d, stopping its check if one is running.
func (a *App) drop(d *document) {
	if a.ownsJob(d) {
		a.job.cancel()
		a.job = nil // what it finds later is dropped, and another may start
	}
	d.close()
}

// closeAll closes the document and takes the window out of its session.
func (a *App) closeAll() {
	a.keepPlace()
	if a.doc != nil {
		a.drop(a.doc)
		a.doc = nil
	}
	a.s.remove(a)
}

// afterChange relays out what a change of the document or the panel affects
// and asks for a frame.
func (a *App) afterChange() {
	content := a.content()
	if d := a.doc; d != nil {
		d.view.HandleEvent(platform.ResizeEvent{Size: platform.Size{W: content.Dx(), H: content.Dy()}, Scale: a.scale})
	}
	a.invalidate()
}

// say shows a message for a few seconds.
func (a *App) say(kind widget.MessageKind, msg string) { a.sayFor(messageTime, kind, msg) }

// sayFor is say for a message that stays up for d.
func (a *App) sayFor(d time.Duration, kind widget.MessageKind, msg string) {
	a.message, a.messageKind = msg, kind
	a.messageUntil = a.opts.Now().Add(d)
	a.opts.AfterFunc(d, a.invalidate)
	a.invalidate()
}

// pick asks for files to open and opens them.
func (a *App) pick() {
	if a.opts.PickFiles == nil {
		a.say(widget.MessageWarn, "No file dialog yet: give the files on the command line")
		return
	}
	if a.picking {
		return // a dialog is already open
	}
	a.picking = true
	// The dialog blocks until the user answers, so it runs off the event loop,
	// which keeps repainting meanwhile. The result is opened back on the event
	// loop through inbox.
	go func() {
		paths, err := a.opts.PickFiles()
		a.inbox <- func() {
			a.picking = false
			if err != nil {
				a.say(widget.MessageBad, err.Error())
				return
			}
			a.Open(paths...)
		}
	}()
}

// setTheme switches the window to the dark palette or the light one, which
// windows opened later start with too.
func (a *App) setTheme(dark bool) {
	p := theme.Of(dark)
	a.s.setPalette(p)
	a.opts.Palette = p
	a.toolbar.Palette, a.toast.Palette = p, p
	a.findBar.Palette, a.panel.Palette, a.menu.Palette, a.about.Palette = p, p, p, p
	a.sigPanel.Palette, a.certs.Palette, a.password.Palette = p, p, p
	a.win.SetDark(dark)
	if d := a.doc; d != nil {
		d.view.SetColors(p.Canvas, p.Selection, p.Scrollbar)
		d.view.SetPageShadow(pageShadow(p))
		d.view.SetSignatures(a.signatureMarks(d))
	}
	a.invalidate()
}

// toggleTheme switches every window between the light and the dark theme,
// and passes the new choice to SaveTheme if it is set.
func (a *App) toggleTheme() {
	dark := !a.opts.Palette.Dark
	a.setTheme(dark)
	a.s.each(a, func(b *App) { b.setTheme(dark) })
	if a.opts.SaveTheme != nil {
		a.opts.SaveTheme(dark)
	}
}
