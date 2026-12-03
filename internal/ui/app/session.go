package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"viewrab/internal/ui/instance"
	"viewrab/internal/ui/pageview"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/theme"
	"viewrab/internal/ui/widget"
)

// errNoWindows is reported when the platform cannot open another window.
var errNoWindows = errors.New("several windows are not available here")

// session is what the windows of one run share: the options, the render pool
// and which window launches go to. Each window runs its own event loop; they
// reach one another by posting work to each other's loop.
type session struct {
	opts Options
	pool *pageview.Pool

	mu     sync.Mutex
	apps   []*App        // the open windows, oldest first
	active *App          // the window launches go to: the last one focused or opened
	empty  chan struct{} // closed when the last window has closed
	ended  bool

	wg sync.WaitGroup // the windows' event loops
}

func newSession(opts Options) *session {
	return &session{opts: opts, pool: pageview.NewPool(poolOptions(opts)), empty: make(chan struct{})}
}

// poolOptions returns the options of the pool that renders for the windows.
// These are the defaults unless opts.Render is set. Then the pool runs as
// many renders at once as opts.RenderWorkers allows.
func poolOptions(opts Options) pageview.PoolOptions {
	if opts.Render == nil {
		return pageview.PoolOptions{}
	}
	return pageview.PoolOptions{Workers: max(1, opts.RenderWorkers)}
}

// options returns the options a new window starts with: those of the run,
// with the palette the windows now have.
func (s *session) options() Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opts
}

// setPalette records the palette the windows now have.
func (s *session) setPalette(p theme.Palette) {
	s.mu.Lock()
	s.opts.Palette = p
	s.mu.Unlock()
}

// newApp makes a window of the session on win, which becomes the window
// launches go to until another is focused.
func (s *session) newApp(win platform.Window) (*App, error) {
	a, err := newApp(s, win)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.apps = append(s.apps, a)
	s.active = a
	s.mu.Unlock()
	return a, nil
}

// start runs a's event loop.
func (s *session) start(a *App) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		a.loop()
	}()
}

// remove forgets the closed window a. With the last window gone, the pool is
// closed and the session has ended.
func (s *session) remove(a *App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.Index(s.apps, a)
	if i < 0 {
		return
	}
	s.apps = slices.Delete(s.apps, i, i+1)
	if s.active == a {
		s.active = nil
		if n := len(s.apps); n > 0 {
			s.active = s.apps[n-1]
		}
	}
	if len(s.apps) == 0 && !s.ended {
		s.ended = true
		s.pool.Close()
		close(s.empty)
	}
}

// windows returns the open windows.
func (s *session) windows() []*App {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.apps)
}

// focus makes a the window launches go to.
func (s *session) focus(a *App) {
	s.mu.Lock()
	if slices.Contains(s.apps, a) {
		s.active = a
	}
	s.mu.Unlock()
}

// target returns the window launches go to, or nil when none is open.
func (s *session) target() *App {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// openWindow opens another window, which opens paths once it has a size and
// then comes forward with the activation token, if there is one.
func (s *session) openWindow(paths []string, token string) error {
	if s.opts.NewWindow == nil {
		return errNoWindows
	}
	win, err := s.opts.NewWindow()
	if err != nil {
		return err
	}
	a, err := s.newApp(win)
	if err != nil {
		win.Close()
		return err
	}
	a.pending, a.token = paths, token
	s.start(a)
	return nil
}

// each runs f on the event loop of every window but except.
func (s *session) each(except *App, f func(*App)) {
	for _, a := range s.windows() {
		if a != except {
			go a.post(func() { f(a) })
		}
	}
}

// launch carries out a later launch's request. A file that a window shows
// already brings that window forward. Each other file opens in a window of its
// own, the first of them in the window launches go to if it shows nothing. A
// launch without files brings that window forward.
func (s *session) launch(req instance.Request) {
	target := s.target()
	if target == nil {
		return // every window has closed
	}
	paths := absPaths(req.Paths)
	if len(paths) == 0 {
		target.post(func() { target.win.Activate(req.Token) })
		return
	}
	if s.ask(target, target.empty) {
		for i, p := range paths {
			if s.showing(p, nil) == nil {
				target.post(func() {
					target.Open(p)
					target.win.Activate(req.Token)
				})
				paths = slices.Delete(paths, i, i+1)
				break
			}
		}
	}
	s.openApart(paths, req.Token, target, nil)
}

// openApart opens each of paths in a window of its own, which comes forward
// with the activation token, unless a window other than except shows it
// already, which then comes forward instead. A window that cannot open is
// reported in the status line of report. It waits on the event loops of the
// windows it asks, so it must not run on one of theirs.
func (s *session) openApart(paths []string, token string, report, except *App) {
	for _, p := range paths {
		if a := s.showing(p, except); a != nil {
			a.post(func() { a.win.Activate(token) })
			continue
		}
		if err := s.openWindow([]string{p}, token); err != nil {
			msg := fmt.Sprintf("Could not open %s: %v", filepath.Base(p), err)
			report.post(func() { report.say(widget.MessageWarn, msg) })
		}
	}
}

// showing returns the window other than except that shows path, or nil.
func (s *session) showing(path string, except *App) *App {
	for _, a := range s.windows() {
		if a != except && s.ask(a, func() bool { return a.shows(path) }) {
			return a
		}
	}
	return nil
}

// ask runs f on a's event loop and returns its answer, or false once a has
// closed.
func (s *session) ask(a *App, f func() bool) bool {
	got := make(chan bool, 1)
	if !a.post(func() { got <- f() }) {
		return false
	}
	select {
	case ok := <-got:
		return ok
	case <-a.done:
		return false
	}
}
