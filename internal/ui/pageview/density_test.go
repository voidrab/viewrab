package pageview

import (
	"image"
	"math"
	"testing"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/testpdf"
	"viewrab/internal/ui/layout"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
)

// TestPagesRenderAtTheDisplayDensity verifies that pages render at the zoom
// times the display's density, which is bounded by maxDensity, and fill
// their place on a scaled canvas.
func TestPagesRenderAtTheDisplayDensity(t *testing.T) {
	for _, c := range []struct {
		scale, want float64 // the display's density and the one rendered at
	}{{0, 1}, {1.5, 1.5}, {2, 2}, {3, 2}} {
		v, inv := newView(t, openDoc(t, 1), image.Pt(124, 200), Options{Gap: 12, Margin: 12})
		v.HandleEvent(platform.ResizeEvent{Size: platform.Size{W: 124, H: 200}, Scale: c.scale})
		if got, want := v.renderDPI(), dpiFor(v.lay.Scale()*c.want); got != want {
			t.Errorf("scale %v: renderDPI() = %d, want %d", c.scale, got, want)
		}
		canvas := paint.NewScaled(124, 200, max(c.scale, 1))
		v.Draw(canvas)
		waitInv(t, inv)
		v.Draw(canvas)
		r := canvas.Device(v.Layout().ViewRect(0))
		mid := r.Min.Add(r.Size().Div(2))
		if got := canvas.Img.RGBAAt(mid.X, mid.Y); got != red {
			t.Errorf("scale %v: the page's middle in device pixels is %v, want red", c.scale, got)
		}
	}
}

// TestDefaultZoomFitsNarrowViews verifies that a view too narrow for the
// default zoom's pages opens at fit width, that a wide one opens at the
// default zoom, and that Ctrl+0 returns each to the mode it opened in.
func TestDefaultZoomFitsNarrowViews(t *testing.T) {
	// A page of 100 points at 150% is 200 pixels wide, 224 with the margins.
	for _, c := range []struct {
		width int
		mode  layout.ZoomMode
	}{{400, layout.ZoomFixed}, {150, layout.ZoomFitWidth}} {
		v, _ := newView(t, openDoc(t, 1), image.Pt(c.width, 300), Options{Gap: 12, Margin: 12, Zoom: DefaultZoom})
		if v.lay.Mode() != c.mode {
			t.Errorf("width %d: opened in mode %v, want %v", c.width, v.lay.Mode(), c.mode)
		}
		v.ZoomIn()
		v.HandleEvent(platform.KeyEvent{Rune: '0', Down: true, Mods: platform.Ctrl})
		if v.lay.Mode() != c.mode {
			t.Errorf("width %d: Ctrl+0 went to mode %v, want %v", c.width, v.lay.Mode(), c.mode)
		}
	}
}

// TestPinchZoomsAroundItsMiddle verifies that a pinch zooms by its factor,
// keeping the point between the fingers in place.
func TestPinchZoomsAroundItsMiddle(t *testing.T) {
	v, _ := newView(t, openDoc(t, 3), image.Pt(200, 300), Options{Gap: 12, Margin: 12, Zoom: ZoomPresets[4]})
	before := v.lay.Scale()
	at := image.Pt(100, 150)
	_, pt, _ := v.lay.HitPage(at)
	if !v.HandleEvent(platform.ZoomEvent{Factor: 1.5, X: float64(at.X), Y: float64(at.Y)}) {
		t.Fatal("a pinch asked for no redraw")
	}
	if got := v.lay.Scale(); math.Abs(got-before*1.5) > 1e-9 {
		t.Errorf("scale %v after a pinch of 1.5 from %v", got, before)
	}
	if _, after, _ := v.lay.HitPage(at); math.Abs(after.W-pt.W) > 1 || math.Abs(after.H-pt.H) > 1 {
		t.Errorf("the point under the fingers moved from %v to %v", pt, after)
	}
}

// TestPanScrollsByItsDistance verifies that a pan scrolls the pages by its
// distance, rounded to whole pixels, without the wheel's scroll speed.
func TestPanScrollsByItsDistance(t *testing.T) {
	v, _ := newView(t, openDoc(t, 6), image.Pt(200, 300), Options{Gap: 12, Margin: 12, Zoom: ZoomPresets[4]})
	before := v.lay.Scroll()
	if !v.HandleEvent(platform.PanEvent{DY: 40.6}) {
		t.Fatal("a pan asked for no redraw")
	}
	if got := v.lay.Scroll(); got != before.Add(image.Pt(0, 41)) {
		t.Errorf("a pan of 40.6 pixels scrolled from %v to %v, want 41 down", before, got)
	}
}

// TestPagesRenderAtTheSizeOfTheirPlace verifies that at any viewport width and
// display density, the page renders within rounding of its place in device
// pixels, so that it is drawn one to one rather than stretched.
func TestPagesRenderAtTheSizeOfTheirPlace(t *testing.T) {
	doc, err := gopdfrab.OpenBytes(testpdf.BuildPages([][2]int{{595, 842}}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { doc.Close() })
	v, _ := newView(t, doc, image.Pt(800, 600), Options{Gap: 12, Margin: 12})
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2} {
		for w := 300; w < 2600; w += 13 {
			v.HandleEvent(platform.ResizeEvent{Size: platform.Size{W: w, H: 600}, Scale: scale})
			for _, mode := range []layout.ZoomMode{layout.ZoomFitWidth, layout.ZoomFitPage} {
				v.lay.SetMode(mode)
				canvas := paint.NewScaled(w, 600, scale)
				place := canvas.Device(v.lay.ViewRect(0).Add(image.Pt(17, 9))).Size()
				if px := v.pixelSize(0, v.renderDPI()); !near(px, place) {
					t.Fatalf("scale %v, width %d, mode %v: rendered %v for a place of %v", scale, w, mode, px, place)
				}
			}
		}
	}
	v.zoomBy(1.07)
	canvas := paint.NewScaled(800, 600, 2)
	place := canvas.Device(v.lay.ViewRect(0)).Size()
	if px := v.pixelSize(0, v.renderDPI()); !near(px, place) {
		t.Errorf("after a zoom step: rendered %v for a place of %v", px, place)
	}
}
