//go:build js && wasm

// Command web is Viewrab for browsers, built to WebAssembly. It is the same
// viewer as the native program. It runs in a web worker, which web/viewrab.js
// starts from the page web/index.html, and draws on the page's canvas. The
// build uses the gopdfrab_nofonts tag, and the program fetches gopdfrab's
// substitute fonts from the fonts directory next to the page when a document
// needs one. Files are opened from the browser's file chooser, dropped on the
// page or named by the page's ?file= parameters, which are fetched; converted
// copies are saved among the user's downloads. There is no file system: the
// program keeps its files as bytes in the web package's store, and reads them
// from there.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/app"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/platform/web"
)

// version is the program's version. The build sets it with
// -ldflags "-X main.version=…".
var version string

// themeKey is the local storage key the user's choice of theme is kept under.
const themeKey = "viewrab-theme"

func main() {
	// The heap is mostly bitmaps, which the collector does not scan, so
	// frequent collections cost little.
	debug.SetGCPercent(25)
	// The gopdfrab_nofonts build leaves gopdfrab's substitute fonts out, so
	// web.FetchFont supplies them when a document needs one.
	gopdfrab.SetFontSource(web.FetchFont)
	if web.IsRenderer() {
		serveRenders()
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "viewrab:", err)
		web.Failed(err)
		return
	}
	web.Exited()
}

func run() error {
	win, err := web.New().NewWindow(platform.WindowOptions{Title: "Viewrab"})
	if err != nil {
		return err
	}
	paths := fetchAll(web.Params("file"))
	// system is the system's preference, which the watch below updates
	// while SaveTheme reads it.
	var system atomic.Bool
	system.Store(web.PrefersDark())
	dark := system.Load()
	switch v, _ := web.Stored(themeKey); v {
	case "dark":
		dark = true
	case "light":
		dark = false
	}
	themes := make(chan bool, 1)
	web.WatchDark(func(d bool) {
		system.Store(d)
		if _, chosen := web.Stored(themeKey); !chosen {
			themes <- d
		}
	})
	web.ServeFiles()
	web.Started()
	opts := app.Options{
		PickFiles: web.PickPDFs,
		OpenURI:   web.OpenURI,
		Dark:      dark,
		Themes:    themes,
		SaveTheme: func(d bool) {
			// Choosing the system's theme forgets the choice, so that the
			// page follows the system again.
			switch {
			case d == system.Load():
				web.Store(themeKey, "")
			case d:
				web.Store(themeKey, "dark")
			default:
				web.Store(themeKey, "light")
			}
		},
		Open: open,
		Print: func(path string, password []byte) error {
			if password != nil {
				return errors.New("the browser cannot print a password-protected file")
			}
			return web.Print(path)
		},
		Verify: func(ctx context.Context, path, profile string) (pdfa.Report, error) {
			data, err := web.ReadFile(path)
			if err != nil {
				return pdfa.Report{}, err
			}
			return pdfa.VerifyBytes(ctx, data, profile)
		},
		Convert: convert,
		Version: version,
	}
	// Pages render in the page's render workers, so the viewer's own worker
	// stays free to scroll. Without render workers, the viewer renders the
	// pages itself.
	if n := web.RenderWorkers(); n > 0 {
		opts.Render, opts.RenderWorkers = web.RenderPage, n
	}
	return app.Run(win, paths, opts)
}

// open opens the document at path in the store, for app.Options.Open.
func open(path string, password []byte) (*gopdfrab.Document, int64, error) {
	data, err := web.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	doc, err := gopdfrab.OpenBytesWithPassword(data, password)
	if err != nil {
		return nil, 0, err
	}
	return doc, int64(len(data)), nil
}

// convert converts the document at in, for app.Options.Convert. With no save
// dialog, the copy is kept in the store at out, next to its original, and
// from there saved among the downloads.
func convert(ctx context.Context, in, out, profile string) (pdfa.ConvertReport, error) {
	data, err := web.ReadFile(in)
	if err != nil {
		return pdfa.ConvertReport{}, err
	}
	cr, copied, err := pdfa.ConvertBytes(ctx, data, out, profile)
	if err != nil {
		return cr, err
	}
	web.WriteFile(out, copied)
	return cr, web.Download(out)
}

// fetchAll fetches the files at urls, all at once, and returns their paths in
// the store in the order of urls. A file that cannot be
// fetched is reported on the console and skipped.
func fetchAll(urls []string) []string {
	got := make([]string, len(urls))
	var wg sync.WaitGroup
	for i, url := range urls {
		wg.Go(func() {
			p, err := web.Fetch(url)
			if err != nil {
				fmt.Fprintln(os.Stderr, "viewrab: fetching", url+":", err)
				return
			}
			got[i] = p
		})
	}
	wg.Wait()
	return slices.DeleteFunc(got, func(p string) bool { return p == "" })
}
