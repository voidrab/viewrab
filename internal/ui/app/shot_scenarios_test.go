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
	// With the result in, the card closed, and the pointer on page 13's tick.
	scrub := func(s *shooter) {
		s.a.setSide(sideNone)
		s.a.Handle(platform.FrameEvent{})
		r := s.a.scrub.TickRect(12)
		s.move(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	}
	shotScenarios = append(shotScenarios, struct {
		name string
		wait time.Duration
		run  func(s *shooter)
	}{"scrub", 500 * time.Millisecond, scrub})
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
