package app

import (
	"strings"
	"testing"

	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/theme"
	"viewrab/internal/ui/widget"
)

func (f *fixture) dragAt(kind platform.DragKind, x, y int) {
	f.a.Handle(platform.DragEvent{Kind: kind, X: float64(x), Y: float64(y)})
}

func (f *fixture) dropAt(x, y int, paths ...string) {
	f.a.Handle(platform.DropEvent{X: float64(x), Y: float64(y), Paths: paths})
}

func TestFilesDroppedOnTheWindowOpen(t *testing.T) {
	f := newFixture(t)
	f.start()
	a, b := f.pdf("a.pdf", 1), f.pdf("B.PDF", 1)
	// A drag of files over the empty window tints it, until it leaves.
	c := f.content()
	f.dragAt(platform.DragEnter, c.Min.X+50, c.Min.Y+50)
	if !f.a.dropTint {
		t.Error("a drag of files does not tint the window")
	}
	f.a.Handle(platform.FrameEvent{})
	shots := f.win.Presented()
	accent := theme.Light().Accent
	if got := shots[len(shots)-1].RGBAAt(c.Min.X, c.Min.Y+40); got != nrgbaOf(accent) {
		t.Errorf("the tint's edge is %v, want the accent", got)
	}
	f.dragAt(platform.DragLeave, 0, 0)
	if f.a.dropTint {
		t.Error("the tint stays after the drag left")
	}
	// The first PDF among the files dropped opens in the window, and the
	// others in windows of their own; files that are not PDFs are left out.
	f.dragAt(platform.DragEnter, c.Min.X+50, c.Min.Y+50)
	f.dragAt(platform.DragMove, c.Min.X+60, c.Min.Y+60)
	f.dropAt(c.Min.X+60, c.Min.Y+60, f.dir+"/notes.txt", a, b)
	if got := f.name(); got != "a.pdf" || f.a.dropTint {
		t.Errorf("after the drop: %q, tint %v", got, f.a.dropTint)
	}
	if got := f.others(1); got[0] != "B.PDF — Viewrab" {
		t.Errorf("other windows %v", got)
	}
	// A drop with no PDFs among the files shows a status line warning.
	f.dropAt(c.Min.X+50, c.Min.Y+50, f.dir+"/notes.txt")
	if f.a.messageKind != widget.MessageWarn || !strings.Contains(f.a.message, "Only PDF") {
		t.Errorf("message %q", f.a.message)
	}
}

func TestAPDFDroppedOnTheWindowReplacesItsDocument(t *testing.T) {
	f := newFixture(t)
	f.open(f.pdf("a.pdf", 3))
	old := f.a.doc
	old.view.GoToPage(2)
	f.a.setSide(sidePDFA)
	f.a.Handle(platform.FrameEvent{})
	b := f.pdf("b.pdf", 1)
	f.dragAt(platform.DragEnter, winW/2, winH/2)
	f.dropAt(winW/2, winH/2, b)
	f.a.Handle(platform.FrameEvent{})
	if f.name() != "b.pdf" || f.a.doc == old || f.a.doc.view.Page() != 0 {
		t.Errorf("after the drop: %q", f.name())
	}
	if f.win.Title() != "b.pdf — Viewrab" || f.a.panel.Name != "b.pdf" || f.a.side != sidePDFA {
		t.Errorf("title %q, panel %q, side %d", f.win.Title(), f.a.panel.Name, f.a.side)
	}
	if len(f.plat.Windows()) != 1 {
		t.Errorf("%d windows, want the one", len(f.plat.Windows()))
	}
}
