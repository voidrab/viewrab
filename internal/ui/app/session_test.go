package app

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/pdfa"
	"viewrab/internal/testpdf"
	"viewrab/internal/ui/instance"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/widget"
)

// multi is a session of windows that run their own event loops on fake
// windows, as Run runs them.
type multi struct {
	t    *testing.T
	plat platform.Fake
	s    *session
	dir  string
	// newWindowErr, when set, makes NewWindow fail.
	newWindowErr error
}

func newMulti(t *testing.T) *multi {
	t.Helper()
	m := &multi{t: t, dir: t.TempDir()}
	m.s = newSession(Options{
		Inspect: func(*gopdfrab.Document) pdfa.Info { return pdfa.Info{} },
		NewWindow: func() (platform.Window, error) {
			if m.newWindowErr != nil {
				return nil, m.newWindowErr
			}
			return m.plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
		},
	}.withDefaults())
	t.Cleanup(func() {
		for _, a := range m.s.windows() {
			a.post(func() { a.quitting = true })
		}
		m.s.wg.Wait()
	})
	return m
}

// window opens a window showing path, if there is one, and runs it.
func (m *multi) window(path ...string) (*App, *platform.FakeWindow) {
	m.t.Helper()
	w, _ := m.plat.NewWindow(platform.WindowOptions{Size: platform.Size{W: winW, H: winH}})
	a, err := m.s.newApp(w)
	if err != nil {
		m.t.Fatal(err)
	}
	a.pending = path
	m.s.start(a)
	name := ""
	if len(path) > 0 {
		name = filepath.Base(path[0])
	}
	m.waitName(a, name)
	return a, w.(*platform.FakeWindow)
}

func (m *multi) pdf(name string) string {
	return testpdf.Write(m.t, m.dir, name, testpdf.BuildPages([][2]int{{200, 300}}))
}

// on runs f on a's event loop and returns its result.
func on[T any](t *testing.T, a *App, f func() T) T {
	t.Helper()
	got := make(chan T, 1)
	if !a.post(func() { got <- f() }) {
		t.Fatal("the window has closed")
	}
	return <-got
}

// onPoint draws a so that its widgets are laid out, then returns the point
// that at returns, both on a's event loop.
func onPoint(t *testing.T, a *App, at func() (int, int)) (int, int) {
	t.Helper()
	p := on(t, a, func() [2]int {
		a.draw()
		x, y := at()
		return [2]int{x, y}
	})
	return p[0], p[1]
}

// docName returns the name of the document a shows, or "" for none.
func (m *multi) docName(a *App) string {
	return on(m.t, a, func() string {
		if a.doc == nil {
			return ""
		}
		return a.doc.name
	})
}

// waitName waits until a shows the document named, or none for "".
func (m *multi) waitName(a *App, want string) {
	m.t.Helper()
	waitFor(m.t, "the document "+want, func() bool { return m.docName(a) == want })
}

// opened waits until the program has opened n windows, and returns the last
// of them and its App.
func (m *multi) opened(n int) (*App, *platform.FakeWindow) {
	m.t.Helper()
	var a *App
	var w *platform.FakeWindow
	waitFor(m.t, "a new window", func() bool {
		ws := m.plat.Windows()
		if len(ws) < n {
			return false
		}
		w = ws[n-1]
		for _, x := range m.s.windows() {
			if x.win == platform.Window(w) {
				a = x
			}
		}
		return a != nil
	})
	return a, w
}

// closed returns how many of the fake windows have closed.
func (m *multi) closed() int {
	n := 0
	for _, w := range m.plat.Windows() {
		if w.Closed() {
			n++
		}
	}
	return n
}

func TestCtrlNOpensAnotherWindowAndLaunchesOpenAWindowAFile(t *testing.T) {
	m := newMulti(t)
	first, fw := m.window(m.pdf("a.pdf"))
	fw.Send(platform.KeyEvent{Rune: 'n', Down: true, Mods: platform.Ctrl})
	second, sw := m.opened(2)
	// A launch goes to the window opened last, while it shows nothing.
	b := m.pdf("b.pdf")
	m.s.launch(instance.Request{Paths: []string{b}, Token: "t1"})
	m.waitName(second, "b.pdf")
	waitFor(t, "the window to come forward", func() bool { return slices.Contains(sw.Activations(), "t1") })
	// A window that shows a document keeps it: a launch opens a window of its
	// own, which comes forward.
	fw.Send(platform.FocusEvent{Focused: true})
	sw.Send(platform.FocusEvent{}) // losing the focus changes nothing
	waitFor(t, "the focus", func() bool { return m.s.target() == first })
	c := m.pdf("c.pdf")
	m.s.launch(instance.Request{Paths: []string{c}, Token: "t2"})
	third, tw := m.opened(3)
	m.waitName(third, "c.pdf")
	waitFor(t, "the new window to come forward", func() bool { return slices.Contains(tw.Activations(), "t2") })
	m.waitName(first, "a.pdf")
	// A file already open brings its window forward, while the others open in
	// windows of their own.
	d := m.pdf("d.pdf")
	m.s.launch(instance.Request{Paths: []string{b, d}, Token: "t3"})
	fourth, ow := m.opened(4)
	m.waitName(fourth, "d.pdf")
	waitFor(t, "both windows to come forward", func() bool {
		return slices.Contains(sw.Activations(), "t3") && slices.Contains(ow.Activations(), "t3")
	})
	// A launch without files brings the window launches go to forward: the
	// one opened last.
	m.s.launch(instance.Request{Token: "t4"})
	waitFor(t, "the window to come forward", func() bool { return slices.Contains(ow.Activations(), "t4") })
	if len(fw.Activations()) != 0 {
		t.Errorf("the first window came forward: %v", fw.Activations())
	}

	// Ctrl+Q closes every window.
	sw.Send(platform.KeyEvent{Rune: 'q', Down: true, Mods: platform.Ctrl})
	select {
	case <-m.s.empty:
	case <-time.After(5 * time.Second):
		t.Fatal("Ctrl+Q left windows open")
	}
	if !fw.Closed() || !sw.Closed() || !tw.Closed() || !ow.Closed() || m.s.target() != nil {
		t.Error("a window is still open")
	}
	// With every window closed, a launch has nowhere to go.
	m.s.launch(instance.Request{Paths: []string{b}})
}

func TestWindowsThatCannotOpenAreReported(t *testing.T) {
	m := newMulti(t)
	f := &fixture{t: t}
	m.newWindowErr = errors.New("no compositor")
	a, err := m.s.newApp(func() platform.Window { w, _ := m.plat.NewWindow(platform.WindowOptions{}); return w }())
	if err != nil {
		t.Fatal(err)
	}
	f.a = a
	f.key('n', platform.Ctrl)
	if !strings.Contains(a.message, "no compositor") {
		t.Errorf("message %q", a.message)
	}
	// A window whose App cannot be made is closed again.
	m.newWindowErr = nil
	orig := newFace
	defer func() { newFace = orig }()
	newFace = func(float64, bool) (*text.Face, error) { return nil, errors.New("no font") }
	if err := m.s.openWindow(nil, ""); err == nil {
		t.Error("openWindow succeeded without a font")
	}
	ws := m.plat.Windows()
	if !ws[len(ws)-1].Closed() {
		t.Error("the window was left open")
	}
	a.closeAll()
}

func TestALaunchWithoutAWindowForItIsReported(t *testing.T) {
	m := newMulti(t)
	first, _ := m.window(m.pdf("a.pdf"))
	m.newWindowErr = errors.New("no compositor")
	m.s.launch(instance.Request{Paths: []string{m.pdf("b.pdf")}})
	waitFor(t, "the failure in the status line", func() bool {
		return on(t, first, func() bool { return strings.Contains(first.message, "Could not open b.pdf: no compositor") })
	})
	m.waitName(first, "a.pdf")
}

func TestAClosedWindowIsNoLongerAsked(t *testing.T) {
	m := newMulti(t)
	first, _ := m.window(m.pdf("a.pdf"))
	if got := m.s.showing("/nowhere.pdf", nil); got != nil {
		t.Errorf("showing = %v", got)
	}
	on(t, first, func() bool { first.quitting = true; return true })
	<-first.done
	if m.s.showing("/nowhere.pdf", nil) != nil || m.s.ask(first, func() bool { return true }) {
		t.Error("the closed window is still asked")
	}
	if first.post(func() {}) {
		t.Error("a closed window took work")
	}
}

func TestShowingAsksEveryWindow(t *testing.T) {
	m := newMulti(t)
	a := m.pdf("a.pdf")
	first, _ := m.window(a)
	second, _ := m.window()
	if got := m.s.showing(a, nil); got != first {
		t.Errorf("showing = %v, want the first window", got)
	}
	m.s.focus(second)
	m.s.remove(second) // as if it closed: the window launches go to falls back
	m.s.remove(second)
	if m.s.target() != first {
		t.Error("launches go to a closed window")
	}
	m.s.focus(second) // a closed window is not focused
	if m.s.target() != first {
		t.Error("a closed window took the focus")
	}
	m.s.apps = append(m.s.apps, second) // so that the cleanup closes it
}

func TestTheThemeSwitchesEveryWindow(t *testing.T) {
	m := newMulti(t)
	first, fw := m.window(m.pdf("a.pdf"))
	second, _ := m.window()
	x, y := onPoint(t, first, func() (int, int) { return mid(first.toolbar.ButtonRect(widget.ButtonTheme)) })
	fw.Send(platform.PointerEvent{Kind: platform.Move, X: float64(x), Y: float64(y)})
	fw.Send(platform.PointerEvent{Kind: platform.Press, Button: platform.Left, X: float64(x), Y: float64(y)})
	fw.Send(platform.PointerEvent{Kind: platform.Release, Button: platform.Left, X: float64(x), Y: float64(y)})
	waitFor(t, "the other window to turn dark", func() bool {
		return on(t, second, func() bool { return second.opts.Palette.Dark })
	})
	if !m.s.options().Palette.Dark {
		t.Error("a window opened now would not start dark")
	}
}

func TestPostGivesUpWhenTheWindowClosesMeanwhile(t *testing.T) {
	f := newFixture(t)
	// Nothing runs the window's loop, so its inbox fills; work posted then
	// waits until the window closes.
	for f.a.post(func() {}) && len(f.a.inbox) < cap(f.a.inbox) {
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		close(f.a.done)
	}()
	if f.a.post(func() {}) {
		t.Error("work was taken by a window that closed")
	}
}

func TestShowingSkipsAWindowThatClosesBeforeAnswering(t *testing.T) {
	f := newFixture(t)
	// The window takes the question but closes without running it.
	go func() {
		for len(f.a.inbox) == 0 {
			time.Sleep(time.Millisecond)
		}
		close(f.a.done)
	}()
	if got := f.a.s.showing("/a.pdf", nil); got != nil {
		t.Errorf("showing = %v", got)
	}
	// Once closed, it is not asked.
	if got := f.a.s.showing("/a.pdf", nil); got != nil {
		t.Errorf("showing = %v", got)
	}
}
