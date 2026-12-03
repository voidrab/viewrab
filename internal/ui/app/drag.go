package app

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/widget"
)

// Dropping files: files dragged over the window tint its pages, and a PDF
// dropped on it takes the place of the document it shows.

// dragOver shows whether a drag over the window would drop: a tint over the
// pages while files are over it.
func (a *App) dragOver(ev platform.DragEvent) {
	a.dropTint = ev.Kind != platform.DragLeave
	a.win.Invalidate()
}

// dropped carries out a drop of files.
func (a *App) dropped(ev platform.DropEvent) {
	a.dropTint = false
	a.win.Invalidate()
	a.s.focus(a)
	a.dropFiles(ev.Paths)
}

// dropFiles opens the PDFs among paths: the first in place of the window's
// document, and the others in windows of their own. When there are none, the
// status line says so.
func (a *App) dropFiles(paths []string) {
	var pdfs []string
	for _, p := range paths {
		if strings.EqualFold(filepath.Ext(p), ".pdf") {
			pdfs = append(pdfs, p)
		}
	}
	if len(pdfs) == 0 {
		a.say(widget.MessageWarn, "Only PDF files can be opened")
		return
	}
	a.Open(pdfs...)
}

// tint washes r with the accent colour and outlines it, to show that a drop
// there is wanted.
func tint(c *paint.Canvas, r image.Rectangle, accent color.NRGBA) {
	wash := accent
	wash.A = 0x22
	c.Fill(r, wash)
	c.Stroke(r, 2, accent)
}
