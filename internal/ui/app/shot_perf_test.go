//go:build uishot

package app

import (
	"os"
	"runtime/pprof"
	"testing"
	"time"

	"viewrab/internal/ui/platform"
)

// TestFrameTimes times the frames of the usual interactions on a document,
// at UISHOT_SCALE, and writes a CPU profile of them to UISHOT_PROF if set.
// UISHOT_ONLY=resize or scroll times and profiles only that, to UISHOT_PROF.resize
// or .scroll:
//
//	UISHOT_PDF=doc.pdf go test -tags uishot -run TestFrameTimes -v ./internal/ui/app
func TestFrameTimes(t *testing.T) {
	pdf := os.Getenv("UISHOT_PDF")
	if pdf == "" {
		t.Skip("set UISHOT_PDF")
	}
	s := newShooter(t, true, shotSignatures(t, 20))
	s.a.Open(pdf)
	s.settle(1500 * time.Millisecond)
	if path := os.Getenv("UISHOT_PROF"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	frame := func() {
		// The frames the window asks for are drawn here, and would fill its
		// queue.
		for len(s.win.Events()) > 0 {
			<-s.win.Events()
		}
		s.a.Handle(platform.FrameEvent{})
	}
	timeIt := func(name string, n int, step func(i int)) {
		start := time.Now()
		for i := range n {
			step(i)
			frame()
		}
		t.Logf("%-14s %6.1f ms a frame", name, float64(time.Since(start).Microseconds())/float64(n)/1000)
	}
	if os.Getenv("UISHOT_ONLY") == "scroll" {
		pprof.StopCPUProfile()
		f, _ := os.Create(os.Getenv("UISHOT_PROF") + ".scroll")
		defer f.Close()
		pprof.StartCPUProfile(f)
		timeIt("scroll", 100, func(int) {
			s.a.Handle(platform.ScrollEvent{DY: 20, X: 600, Y: 400})
		})
		pprof.StopCPUProfile()
		return
	}
	if os.Getenv("UISHOT_ONLY") == "resize" {
		pprof.StopCPUProfile()
		f, _ := os.Create(os.Getenv("UISHOT_PROF") + ".resize")
		defer f.Close()
		pprof.StartCPUProfile(f)
		timeIt("resize", 60, func(i int) {
			s.a.Handle(platform.ResizeEvent{Size: platform.Size{W: shotW - i*7, H: shotH - i*4}, Scale: s.scale})
		})
		pprof.StopCPUProfile()
		return
	}
	timeIt("idle", 40, func(int) {})
	timeIt("hover", 40, func(i int) { s.move(300+i*10, 400) })
	timeIt("hover bar", 40, func(i int) { s.move(shotW-400+i*8, 26) })
	timeIt("scroll", 40, func(int) {
		s.a.Handle(platform.ScrollEvent{DY: 20, X: 600, Y: 400})
	})
	s.a.setSide(sidePDFA)
	s.a.verify()
	s.settle(500 * time.Millisecond)
	timeIt("hover+card", 40, func(i int) { s.move(300+i*10, 400) })
	timeIt("resize", 30, func(i int) {
		s.a.Handle(platform.ResizeEvent{Size: platform.Size{W: shotW - i*7, H: shotH - i*4}, Scale: s.scale})
	})
}
