package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"viewrab/internal/ui/pageview"
)

// placesFileName is the file the places are kept in, and maxPlaces how many
// files it keeps one of: those closed last.
const (
	placesFileName = "places.json"
	maxPlaces      = 200
)

// placeEntry is the place kept for one file.
type placeEntry struct {
	Path string `json:"path"`
	pageview.Place
}

// places keeps where the user left each file, in a file in the user's
// configuration directory that only they can read. It implements app.Places.
type places struct {
	path string // the file they are kept in, or "" for memory alone

	mu      sync.Mutex
	entries []placeEntry // the file closed last is last
}

// newPlaces returns the places kept under the configuration directory dir,
// typically from os.UserConfigDir; "" keeps them only while the program runs.
func newPlaces(dir string) *places {
	p := &places{}
	if dir == "" {
		return p
	}
	p.path = filepath.Join(dir, "viewrab", placesFileName)
	if b, err := os.ReadFile(p.path); err == nil && json.Unmarshal(b, &p.entries) != nil {
		p.entries = nil // damaged: start again
	}
	return p
}

// Place implements app.Places.
func (p *places) Place(path string) (pageview.Place, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := p.index(path); i >= 0 {
		return p.entries[i].Place, true
	}
	return pageview.Place{}, false
}

// index returns the entry of path, or -1. The caller holds p.mu.
func (p *places) index(path string) int {
	return slices.IndexFunc(p.entries, func(e placeEntry) bool { return e.Path == path })
}

// SetPlace implements app.Places. A place that cannot be written is kept
// while the program runs.
func (p *places) SetPlace(path string, at pageview.Place) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := p.index(path); i >= 0 {
		p.entries = slices.Delete(p.entries, i, i+1)
	}
	p.entries = append(p.entries, placeEntry{path, at})
	p.entries = p.entries[max(0, len(p.entries)-maxPlaces):]
	if p.path != "" {
		p.write()
	}
}

// write replaces the file with the entries, at once, so that a crash leaves
// the old one or the new. The caller holds p.mu.
func (p *places) write() error {
	b, err := json.Marshal(p.entries)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}
