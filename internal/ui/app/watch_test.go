package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"viewrab/internal/ui/platform"
)

// stamps is a fake Options.Stamp, whose stamps the test sets.
type stamps struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *stamps) set(path, v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[path] = v
}

func (s *stamps) stamp(path string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[path]
	if !ok {
		return "", os.ErrNotExist
	}
	return v, nil
}

// watched returns a fixture that watches files through fake stamps.
func watched(t *testing.T) (*fixture, *stamps) {
	f := newFixture(t)
	s := &stamps{m: map[string]string{}}
	f.a.opts.Stamp = s.stamp
	return f, s
}

// tick runs the timers set so far, which each set the next.
func (f *fixture) tick() {
	timers := f.timers
	f.timers = nil
	for _, fn := range timers {
		fn()
	}
}

func TestChangedFileReloads(t *testing.T) {
	f, s := watched(t)
	path := f.pdf("a.pdf", 2)
	s.set(path, "1")
	f.open(path)
	old := f.a.doc
	f.a.doc.view.GoToPage(1)
	f.key('f', platform.Ctrl)
	f.typeKeys("x")

	f.tick() // nothing changed
	f.pdf("a.pdf", 3)
	s.set(path, "2")
	f.tick() // it changed, and may be changing still
	if len(f.a.inbox) != 0 {
		t.Fatal("reloaded a file that may still be being written")
	}
	f.tick() // it has stayed the same
	f.drain()
	d := f.a.doc
	if d == old || d.view.Pages() != 3 {
		t.Fatalf("not reloaded: %d pages", d.view.Pages())
	}
	if d.view.Page() != 1 {
		t.Errorf("reloaded at page %d", d.view.Page()+1)
	}
	if f.a.findDoc != d || string(f.a.findBar.Text) != "x" {
		t.Errorf("the search did not carry over: %q", string(f.a.findBar.Text))
	}
	if f.a.message != "" {
		t.Errorf("message %q", f.a.message)
	}
	// The old document's watch has ended, and the new one's goes on.
	select {
	case <-old.unwatch:
	default:
		t.Error("the old document is still watched")
	}
	f.tick()
	if len(f.timers) != 1 {
		t.Errorf("%d watches go on", len(f.timers))
	}
}

func TestReloadKeepsWhatCannotBeRead(t *testing.T) {
	f, s := watched(t)
	path := f.pdf("a.pdf", 2)
	s.set(path, "1")
	f.open(path)
	old := f.a.doc
	// A file that is missing for a moment is not a change.
	s.set(path+"x", "")
	s.mu.Lock()
	delete(s.m, path)
	s.mu.Unlock()
	f.tick()
	f.tick()
	if len(f.a.inbox) != 0 {
		t.Fatal("a missing file reloaded")
	}
	if err := os.WriteFile(path, []byte("not a pdf"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.set(path, "2")
	f.tick()
	f.tick()
	f.drain()
	if f.a.doc != old || !strings.Contains(f.a.message, "Could not reload") {
		t.Errorf("document replaced, or message %q", f.a.message)
	}
}

func TestReloadOfADocumentNoLongerShown(t *testing.T) {
	f, _ := watched(t)
	f.open(f.pdf("a.pdf", 1))
	old := f.a.doc
	f.a.Open(f.pdf("b.pdf", 1))
	f.a.reload(old) // its change was posted before it closed
	if f.name() != "b.pdf" {
		t.Errorf("shows %q", f.name())
	}
}

func TestNoWatchWithoutStamp(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 1))
	if f.a.doc.unwatch != nil {
		t.Error("watched with no Stamp")
	}
}

func TestFileStamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	if _, err := FileStamp(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stamp of a missing file: %v", err)
	}
	if err := os.WriteFile(path, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	one, err := FileStamp(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("ab"), 0o600); err != nil {
		t.Fatal(err)
	}
	if two, _ := FileStamp(path); two == one {
		t.Errorf("the stamp did not change: %q", two)
	}
}
