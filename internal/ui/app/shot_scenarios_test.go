//go:build uishot

package app

import (
	"time"
	"viewrab/internal/ui/widget"

	"viewrab/internal/ui/platform"
)

// shotScenarios run in order on one window showing the document, each saved
// after it runs.
var shotScenarios = []struct {
	name string
	wait time.Duration
	run  func(s *shooter)
}{
	{"pdfa", 4 * time.Second, func(s *shooter) { s.a.toggleSide(sidePDFA); s.a.verify() }},
	{"signatures", 300 * time.Millisecond, func(s *shooter) { s.a.toggleSide(sideSignatures) }},
	{"cert", 300 * time.Millisecond, func(s *shooter) { s.a.openSignature(s.a.doc, 0) }},
	{"find", 800 * time.Millisecond, func(s *shooter) {
		s.a.Handle(platform.KeyEvent{Key: platform.KeyEscape, Down: true})
		s.a.setSide(sideNone)
		s.a.openFind()
		for _, r := range "PDF" {
			s.a.Handle(platform.KeyEvent{Rune: r, Down: true})
		}
	}},
	// The dock, faint, as a move of the pointer away from it shows it.
	{"faint", 300 * time.Millisecond, func(s *shooter) {
		s.a.closeFind()
		s.a.dock = dockState{target: dockFaint, from: dockFaint, at: dockFaint, moved: s.a.opts.Now().Add(time.Hour)}
	}},
}

func init() {
	// Clicking an issue twice steps to the second page it is on.
	step := func(s *shooter) {
		s.a.Handle(platform.KeyEvent{Key: platform.KeyEscape, Down: true})
		s.a.closeFind()
		s.a.setSide(sidePDFA)
		s.a.Handle(platform.FrameEvent{})
		pr := s.a.panelRect()
		r := s.a.panel.IssueRect(2, pr.Dx()).Add(pr.Min)
		s.click(r.Min.X+20, r.Min.Y+20)
		s.click(r.Min.X+20, r.Min.Y+20)
	}
	shotScenarios = append(shotScenarios, struct {
		name string
		wait time.Duration
		run  func(s *shooter)
	}{"step", 1500 * time.Millisecond, step})
}

func init() {
	// With the card closed, the thumb dragged half way down.
	scroll := func(s *shooter) {
		s.a.setSide(sideNone)
		s.a.Handle(platform.FrameEvent{})
		c := s.a.content()
		s.a.Handle(platform.PointerEvent{Kind: platform.Press, Button: platform.Left, X: float64(c.Max.X - 10), Y: float64(c.Min.Y + c.Dy()/2)})
		s.settle(800 * time.Millisecond)
	}
	shotScenarios = append(shotScenarios, struct {
		name string
		wait time.Duration
		run  func(s *shooter)
	}{"scroll", 500 * time.Millisecond, scroll})
}

func init() {
	// The details of the second signature, opened from its card.
	fromCard := func(s *shooter) {
		s.a.certs.Close()
		s.a.setSide(sideSignatures)
		s.a.Handle(platform.FrameEvent{})
		s.a.sigPanelAction(widget.SignaturePanelAction{Kind: widget.SignaturePanelOpen, Index: 1})
	}
	shotScenarios = append(shotScenarios, struct {
		name string
		wait time.Duration
		run  func(s *shooter)
	}{"certcard", 300 * time.Millisecond, fromCard})
}

func init() {
	about := func(s *shooter) {
		s.a.certs.Close()
		s.a.setSide(sideNone)
		s.a.about.Show()
	}
	shotScenarios = append(shotScenarios, struct {
		name string
		wait time.Duration
		run  func(s *shooter)
	}{"about", 200 * time.Millisecond, about})
}

func init() {
	// What a window with a title bar of its own shows, and its menu.
	native := func(s *shooter) {
		s.a.about.Close()
		s.a.Handle(platform.PointerEvent{Kind: platform.Release, Button: platform.Left})
		s.a.Handle(platform.StateEvent{Decorated: true})
		s.a.Handle(platform.FrameEvent{})
	}
	menu := func(s *shooter) { s.click(centre(s.a.toolbar.ButtonRect(widget.ButtonMenu))) }
	password := func(s *shooter) {
		s.a.Handle(platform.KeyEvent{Key: platform.KeyEscape, Down: true})
		s.a.askPassword("/tmp/Contract.pdf")
		s.a.password.Paste("secret")
	}
	wrong := func(s *shooter) { s.a.password.Reject(); s.a.invalidate() }
	for _, sc := range []struct {
		name string
		run  func(s *shooter)
	}{{"native", native}, {"menu", menu}, {"password", password}, {"wrong", wrong}} {
		shotScenarios = append(shotScenarios, struct {
			name string
			wait time.Duration
			run  func(s *shooter)
		}{sc.name, 500 * time.Millisecond, sc.run})
	}
}
