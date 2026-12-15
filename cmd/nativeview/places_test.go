package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"viewrab/internal/ui/layout"
	"viewrab/internal/ui/pageview"
)

func TestPlacesAreKeptBetweenRuns(t *testing.T) {
	dir := t.TempDir()
	p := newPlaces(dir)
	if _, ok := p.Place("/a.pdf"); ok {
		t.Error("a place for a file never opened")
	}
	p.SetPlace("/a.pdf", pageview.Place{Page: 3, Frac: 0.5, Mode: layout.ZoomFixed, Zoom: 2})
	want := pageview.Place{Page: 7, Frac: 0.25, Mode: layout.ZoomFitPage, Zoom: 1.5}
	p.SetPlace("/a.pdf", want)
	if got, ok := newPlaces(dir).Place("/a.pdf"); !ok || got != want {
		t.Errorf("after a restart: %+v %v, want %+v", got, ok, want)
	}
	file := filepath.Join(dir, "viewrab", placesFileName)
	if os.PathSeparator == '/' {
		if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("the file: %v %v", st, err)
		}
	}
	// Only the files closed last are kept.
	for i := range maxPlaces {
		p.SetPlace(fmt.Sprint(i), pageview.Place{Page: i})
	}
	p = newPlaces(dir)
	if _, ok := p.Place("/a.pdf"); ok || len(p.entries) != maxPlaces {
		t.Errorf("%d places kept, the oldest among them %v", len(p.entries), ok)
	}
	// A damaged file counts as none.
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := newPlaces(dir); len(p.entries) != 0 {
		t.Errorf("entries of a damaged file: %v", p.entries)
	}
}

func TestPlacesWithoutADirectoryLastTheRun(t *testing.T) {
	p := newPlaces("")
	p.SetPlace("/a.pdf", pageview.Place{Page: 2})
	if got, ok := p.Place("/a.pdf"); !ok || got.Page != 2 {
		t.Errorf("%+v %v", got, ok)
	}
}
