package widget

import (
	"image"
	"image/color"
	"testing"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// win is the size of the window the tests lay the controls out in.
var win = image.Pt(1000, 700)

func newToolbar(t *testing.T) *Toolbar {
	t.Helper()
	f := newFaces(t)
	tb := NewToolbar(palette, f.Text, f.Small)
	tb.Title, tb.Facts = "report.pdf", "12 pages · 1.2 MB"
	tb.Page, tb.Pages, tb.ZoomText = 3, 12, "125%"
	tb.Labels[ButtonSignatures] = "2 signatures"
	tb.Controls = true
	tb.Layout(win)
	return tb
}

func mid(r image.Rectangle) (int, int) { return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2 }

// draw paints the controls on a blank canvas the size of the window.
func draw(tb *Toolbar) *paint.Canvas {
	c := paint.New(win.X, win.Y)
	tb.Draw(c)
	return c
}

// dockOrder is the order of the dock's controls, left to right.
var dockOrder = []ButtonID{ButtonOpen, ButtonFind, ButtonPrev, ButtonPage, ButtonNext, ButtonZoomOut, ButtonZoomMode, ButtonZoomIn, ButtonFit}

// topOrder is the order of the controls in the bar, right to left.
var topOrder = []ButtonID{ButtonCloseWindow, ButtonMaximize, ButtonMinimize, ButtonMenu, ButtonTheme, ButtonSignatures}

func TestToolbarLayout(t *testing.T) {
	tb := newToolbar(t)
	// The bar runs along the top, the title at its left.
	if bar := tb.BarRect(); bar != image.Rect(0, 0, win.X, BarHeight) {
		t.Errorf("bar at %v", bar)
	}
	title := tb.TitleRect()
	if title.Min.X != barPad+6 || title.Min.Y != 0 || title.Dy() != BarHeight {
		t.Errorf("title at %v", title)
	}
	// Its controls run leftwards from its right end, apart, centred in it.
	if r := tb.rects[ButtonCloseWindow]; r.Max.X != win.X-barPad {
		t.Errorf("close at %v", r)
	}
	for _, id := range topOrder {
		if r := tb.rects[id]; r.Min.Y+r.Max.Y != BarHeight {
			t.Errorf("control %d at %v is not centred in the bar", id, r)
		}
	}
	for i := 1; i < len(topOrder); i++ {
		a, b := tb.rects[topOrder[i-1]], tb.rects[topOrder[i]]
		if b.Max.X > a.Min.X {
			t.Errorf("control %d at %v is not left of %d at %v", topOrder[i], b, topOrder[i-1], a)
		}
	}
	if title.Max.X > tb.rects[ButtonSignatures].Min.X {
		t.Errorf("the title %v runs into the controls", title)
	}
	// The dock is centred at the bottom, its controls in order inside it.
	dock := tb.DockRect()
	if dock.Max.Y != win.Y-dockMargin || dock.Dy() != dockHeight || abs(dock.Min.X+dock.Max.X-win.X) > 1 {
		t.Errorf("dock at %v", dock)
	}
	for i, id := range dockOrder {
		r := tb.rects[id]
		if !r.In(dock) {
			t.Errorf("control %d at %v is outside the dock %v", id, r, dock)
		}
		if i > 0 && r.Min.X < tb.rects[dockOrder[i-1]].Max.X {
			t.Errorf("control %d at %v is not right of %d", id, r, dockOrder[i-1])
		}
	}
	// The page count sits between the page field and Next.
	if !(tb.pagesBox.Min.X >= tb.rects[ButtonPage].Max.X && tb.pagesBox.Max.X <= tb.rects[ButtonNext].Min.X) {
		t.Errorf("page count %v is not between the field %v and next %v", tb.pagesBox, tb.rects[ButtonPage], tb.rects[ButtonNext])
	}
	// The zoom fits any percentage, whatever it shows, and grows for wider
	// text; the status controls grow with their labels.
	w := tb.rects[ButtonZoomMode].Dx()
	tb.ZoomText = "50%"
	tb.Layout(win)
	if tb.rects[ButtonZoomMode].Dx() != w {
		t.Errorf("the zoom is %d wide for 50%%, %d for 125%%", tb.rects[ButtonZoomMode].Dx(), w)
	}
	tb.ZoomText = "a zoom wider than any percentage"
	sw := tb.rects[ButtonSignatures].Dx()
	tb.Labels[ButtonSignatures] = "2 signatures, and a long label"
	tb.Layout(win)
	if tb.rects[ButtonZoomMode].Dx() <= w || tb.rects[ButtonSignatures].Dx() <= sw {
		t.Error("longer text did not make room for itself")
	}
	// A long title is cut short of the controls at the top.
	tb.Title = string(make([]byte, 400))
	tb.Layout(win)
	if tb.TitleRect().Max.X > tb.rects[ButtonSignatures].Min.X-barGap {
		t.Errorf("a long title at %v", tb.TitleRect())
	}
}

func TestToolbarFindingGivesTheDockToTheField(t *testing.T) {
	tb := newToolbar(t)
	if !tb.FindRect().Empty() {
		t.Error("a find field with no search")
	}
	tb.Finding = true
	tb.Layout(win)
	find := tb.FindRect()
	if find.Dx() != FindWidth || !find.In(tb.DockRect()) || find.Min.X < tb.rects[ButtonFind].Max.X {
		t.Errorf("find field at %v in %v", find, tb.DockRect())
	}
	for _, id := range []ButtonID{ButtonPrev, ButtonPage, ButtonNext, ButtonZoomOut, ButtonZoomMode, ButtonZoomIn, ButtonFit} {
		if tb.shown(id) {
			t.Errorf("control %d shows during a search", id)
		}
	}
	// In a narrow window it shrinks, but not below FindMinWidth.
	tb.Layout(image.Pt(360, 700))
	if w := tb.FindRect().Dx(); w >= FindWidth || w < FindMinWidth {
		t.Errorf("find field in a narrow window is %d wide", w)
	}
	tb.Layout(image.Pt(150, 700))
	if w := tb.FindRect().Dx(); w != FindMinWidth {
		t.Errorf("find field in a tiny window is %d wide", w)
	}
}

func TestToolbarClicksFireOnRelease(t *testing.T) {
	tb := newToolbar(t)
	for id := range buttonCount {
		x, y := mid(tb.rects[id])
		press := tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
		release := tb.HandleEvent(ptr(platform.Release, platform.Left, x, y))
		// The page field and the zoom drop-down answer the press at once,
		// the other controls the release.
		if id == ButtonPage || id == ButtonZoomMode {
			if press != (Action{Kind: ActionButton, Index: int(id), At: image.Pt(x, y)}) || release != (Action{}) {
				t.Errorf("control %d: press %+v release %+v", id, press, release)
			}
			continue
		}
		if press != (Action{}) || release != (Action{Kind: ActionButton, Index: int(id)}) {
			t.Errorf("control %d: press %+v release %+v", id, press, release)
		}
	}
	// Pressing one button and releasing over another, or off the controls,
	// fires nothing.
	x, y := mid(tb.rects[ButtonOpen])
	tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
	nx, ny := mid(tb.rects[ButtonNext])
	if a := tb.HandleEvent(ptr(platform.Release, platform.Left, nx, ny)); a != (Action{}) {
		t.Errorf("drag from one button to another fired %+v", a)
	}
	tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
	if a := tb.HandleEvent(ptr(platform.Release, platform.Left, 500, 300)); a != (Action{}) {
		t.Errorf("release off the button fired %+v", a)
	}
	// Other mouse buttons fire nothing.
	tb.HandleEvent(ptr(platform.Press, platform.Right, x, y))
	if a := tb.HandleEvent(ptr(platform.Release, platform.Right, x, y)); a != (Action{}) {
		t.Errorf("right click fired %+v", a)
	}
}

func TestToolbarOverCoversOnlyTheControls(t *testing.T) {
	tb := newToolbar(t)
	// The whole bar is the toolbar's, between its controls too.
	for _, p := range []image.Point{{2, 2}, {win.X / 2, BarHeight / 2}, {win.X - 2, BarHeight - 1}, mid2(tb.DockRect()), mid2(tb.rects[ButtonSignatures])} {
		if !tb.Over(p) {
			t.Errorf("%v is not over the controls", p)
		}
	}
	// Below it the pages show, and take the pointer, beside the dock too.
	for _, p := range []image.Point{{win.X / 2, win.Y / 2}, {win.X / 2, BarHeight}, {2, win.Y - 30}, {win.X - 2, win.Y - 2}} {
		if tb.Over(p) {
			t.Errorf("%v is over the controls", p)
		}
	}
}

func TestToolbarTitleMovesTheWindow(t *testing.T) {
	tb := newToolbar(t)
	x, y := mid(tb.TitleRect())
	// A left press on the title is reported, and moving past the slop starts
	// a move, once.
	if a := tb.HandleEvent(ptr(platform.Press, platform.Left, x, y)); a != (Action{Kind: ActionTitlePress, At: image.Pt(x, y)}) {
		t.Errorf("press = %+v", a)
	}
	if a := tb.HandleEvent(ptr(platform.Move, platform.None, x+2, y+2)); a != (Action{}) {
		t.Errorf("a move within the slop = %+v", a)
	}
	if a := tb.HandleEvent(ptr(platform.Move, platform.None, x, y+10)); a != (Action{Kind: ActionMove, At: image.Pt(x, y+10)}) {
		t.Errorf("a move past the slop = %+v", a)
	}
	if a := tb.HandleEvent(ptr(platform.Move, platform.None, x-100, y+10)); a != (Action{}) {
		t.Errorf("a second move = %+v", a)
	}
	tb.HandleEvent(ptr(platform.Release, platform.Left, x-100, y+10))
	// After a release, moving starts nothing.
	tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
	tb.HandleEvent(ptr(platform.Release, platform.Left, x, y))
	if a := tb.HandleEvent(ptr(platform.Move, platform.None, x+50, y)); a != (Action{}) {
		t.Errorf("a move after the release = %+v", a)
	}
	// A right press there asks for the window menu.
	if a := tb.HandleEvent(ptr(platform.Press, platform.Right, x, y)); a != (Action{Kind: ActionMenu, At: image.Pt(x, y)}) {
		t.Errorf("right press = %+v", a)
	}
	// The rest of the bar moves the window too, between the title and the
	// controls.
	gap := image.Pt((tb.TitleRect().Max.X+tb.rects[ButtonSignatures].Min.X)/2, BarHeight/2)
	if a := tb.HandleEvent(ptr(platform.Press, platform.Left, gap.X, gap.Y)); a.Kind != ActionTitlePress {
		t.Errorf("press between the title and the controls = %+v", a)
	}
	tb.HandleEvent(ptr(platform.Release, platform.Left, gap.X, gap.Y))
	// The controls are not the title, disabled ones neither.
	tb.Disabled[ButtonSignatures] = true
	tb.Disabled[ButtonPrev] = true
	for _, id := range []ButtonID{ButtonOpen, ButtonPrev, ButtonPage, ButtonSignatures, ButtonTheme, ButtonMinimize} {
		x, y := mid(tb.rects[id])
		if a := tb.HandleEvent(ptr(platform.Press, platform.Right, x, y)); a != (Action{}) {
			t.Errorf("right press on %d = %+v", id, a)
		}
		if a := tb.HandleEvent(ptr(platform.Press, platform.Left, x, y)); a.Kind == ActionTitlePress {
			t.Errorf("left press on %d = %+v", id, a)
		}
		tb.HandleEvent(ptr(platform.Release, platform.Left, x, y))
	}
}

func TestToolbarWithoutADocument(t *testing.T) {
	tb := newToolbar(t)
	tb.NoDocument = true
	tb.Title, tb.Facts = "Viewrab", ""
	tb.Layout(win)
	c := draw(tb)
	for id := range buttonCount {
		if docOnly[id] {
			if tb.shown(id) || !tb.ButtonRect(id).Empty() {
				t.Errorf("control %d shows with no document", id)
			}
			continue
		}
		if anyInk(c, tb.rects[id].Inset(8)).Empty() {
			t.Errorf("control %d is not drawn", id)
		}
	}
	// The dock holds only Open, and the page count is not drawn.
	if dock := tb.DockRect(); dock.Dx() != 2*dockPad+dockButton {
		t.Errorf("an empty window's dock is %v", dock)
	}
	if !tb.pagesBox.Empty() {
		t.Errorf("a page count at %v", tb.pagesBox)
	}
}

func TestToolbarWindowControls(t *testing.T) {
	tb := newToolbar(t)
	// Hovering the close control fills it with red.
	x, y := mid(tb.rects[ButtonCloseWindow])
	tb.HandleEvent(ptr(platform.Move, platform.None, x, y))
	c := draw(tb)
	if got := c.Img.RGBAAt(tb.rects[ButtonCloseWindow].Min.X+6, y); got != nrgba(theme.CloseHover) {
		t.Errorf("hovered close control = %v, want red", got)
	}
	// Maximised, the maximise control shows the restore glyph instead.
	normal := draw(tb)
	tb.Maximized = true
	restore := draw(tb)
	if sameIn(normal, restore, tb.rects[ButtonMaximize]) {
		t.Error("the maximise control looks the same when maximised")
	}
	// Without Controls there are none to see or click, and the menu takes
	// the right edge.
	tb.Controls = false
	tb.Layout(win)
	for id := ButtonMinimize; id <= ButtonCloseWindow; id++ {
		if !tb.rects[id].Empty() {
			t.Errorf("hidden control %d at %v", id, tb.rects[id])
		}
	}
	if r := tb.rects[ButtonMenu]; r.Max.X != win.X-barPad {
		t.Errorf("menu button at %v", r)
	}
}

func TestToolbarDisabledButtonsIgnoreThePointer(t *testing.T) {
	tb := newToolbar(t)
	tb.Disabled[ButtonPrev] = true
	x, y := mid(tb.rects[ButtonPrev])
	tb.HandleEvent(ptr(platform.Move, platform.None, x, y))
	if tb.hover != -1 {
		t.Errorf("a disabled button is hovered: %d", tb.hover)
	}
	tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
	if a := tb.HandleEvent(ptr(platform.Release, platform.Left, x, y)); a != (Action{}) {
		t.Errorf("a disabled button fired %+v", a)
	}
}

func TestToolbarHover(t *testing.T) {
	tb := newToolbar(t)
	x, y := mid(tb.rects[ButtonSignatures])
	tb.HandleEvent(ptr(platform.Move, platform.None, x, y))
	if tb.hover != ButtonSignatures {
		t.Errorf("hover = %d", tb.hover)
	}
	tb.HandleEvent(ptr(platform.Move, platform.None, 3, 3))
	if tb.hover != -1 {
		t.Errorf("hover over nothing = %d", tb.hover)
	}
	tb.HandleEvent(ptr(platform.Move, platform.None, x, y))
	tb.HandleEvent(ptr(platform.Leave, platform.None, 0, 0))
	if tb.hover != -1 {
		t.Errorf("hover after leaving = %d", tb.hover)
	}
}

// inside returns the pixel just inside button id's left end, level with its
// middle: past its rounded end and short of its icon or dot, so it shows the
// button's background.
func inside(c *paint.Canvas, tb *Toolbar, id ButtonID) color.RGBA {
	r := tb.rects[id]
	return c.Img.RGBAAt(r.Min.X+r.Dy()/2-4, r.Min.Y+3)
}

func TestToolbarDrawsItsStates(t *testing.T) {
	tb := newToolbar(t)
	c := draw(tb)
	// The title, every control and the page count ink their places, each on
	// glass.
	if anyInk(c, tb.TitleRect().Inset(8)).Empty() {
		t.Error("the title was not drawn")
	}
	for id := range buttonCount {
		if anyInk(c, tb.rects[id].Inset(8)).Empty() {
			t.Errorf("control %d was not drawn", id)
		}
	}
	if anyInk(c, tb.pagesBox).Empty() {
		t.Error("the page count was not drawn")
	}
	if x, y := mid(tb.DockRect()); c.Img.RGBAAt(x, tb.DockRect().Min.Y+2) != blendOver(palette.Glass) {
		t.Errorf("the dock is not glass: %v", c.Img.RGBAAt(x, y))
	}
	idle := inside(c, tb, ButtonNext)
	// A hovered button is washed, more so pressed.
	x, y := mid(tb.rects[ButtonNext])
	tb.HandleEvent(ptr(platform.Move, platform.None, x, y))
	hovered := inside(draw(tb), tb, ButtonNext)
	if hovered == idle {
		t.Error("a hovered button is not washed")
	}
	tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
	if pressed := inside(draw(tb), tb, ButtonNext); pressed == hovered {
		t.Error("a pressed button looks like a hovered one")
	}
	tb.HandleEvent(ptr(platform.Release, platform.Left, 3, 3))
	tb.HandleEvent(ptr(platform.Leave, platform.None, 0, 0))
	// A switched-on button is filled with the accent colour; a switched-on
	// status control is outlined instead, its label in the text colour.
	tb.On[ButtonFind], tb.On[ButtonSignatures] = true, true
	c = draw(tb)
	if got := inside(c, tb, ButtonFind); got != nrgba(palette.Accent) {
		t.Errorf("a switched-on button is %v", got)
	}
	r := tb.rects[ButtonSignatures]
	if inkIn(c, image.Rect(r.Min.X+r.Dy()/2, r.Min.Y, r.Max.X-r.Dy()/2, r.Min.Y+2), palette.Muted).Empty() {
		t.Error("a switched-on status control is not outlined")
	}
	if inkIn(c, r, palette.Text).Empty() {
		t.Error("a switched-on status control's label is not in the text colour")
	}
	// A disabled button still draws, dimmed.
	enabled := draw(tb)
	tb.Disabled[ButtonOpen] = true
	dimmed := draw(tb)
	if r := tb.rects[ButtonOpen]; anyInk(dimmed, r.Inset(8)).Empty() || sumRed(dimmed, r) == sumRed(enabled, r) {
		t.Error("a disabled control looks enabled, or is not drawn")
	}
}

func TestToolbarThemeSwitchShowsTheOtherTheme(t *testing.T) {
	tb := newToolbar(t)
	light := draw(tb)
	tb.Palette = theme.Dark()
	dark := draw(tb)
	// The moon and the sun cover different pixels.
	r := tb.rects[ButtonTheme].Inset(8)
	if inkShape(light, r, light.Img.RGBAAt(r.Min.X, r.Min.Y)) == inkShape(dark, r, dark.Img.RGBAAt(r.Min.X, r.Min.Y)) {
		t.Error("the theme switch shows the same icon in both themes")
	}
}

// inkShape returns how many pixels in r differ from bg: the size of what is
// drawn there, whatever its colour.
func inkShape(c *paint.Canvas, r image.Rectangle, bg color.RGBA) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if c.Img.RGBAAt(x, y) != bg {
				n++
			}
		}
	}
	return n
}

func TestToolbarPageFieldWhileEditing(t *testing.T) {
	tb := newToolbar(t)
	r := tb.rects[ButtonPage]
	shown := draw(tb)
	tb.EditingPage = true
	tb.PageField.SetText("7")
	tb.PageField.SelectAll()
	editing := draw(tb)
	// A focus ring in the accent colour surrounds the field, and the text
	// typed replaces the page number.
	if inkIn(editing, r, palette.Accent).Empty() {
		t.Error("no focus ring around the page field")
	}
	if sumAlpha(editing, r) == sumAlpha(shown, r) {
		t.Error("the field looks the same while it is edited")
	}
	// The field takes only digits.
	tb.PageField.SetText("")
	tb.PageField.Insert("1a2")
	if tb.PageField.String() != "12" {
		t.Errorf("page field took %q", tb.PageField.String())
	}
}

func TestToolbarDrawsTheStatusDots(t *testing.T) {
	tb := newToolbar(t)
	r := tb.rects[ButtonSignatures]
	dot := image.Pt(r.Min.X+16+dotSize/2, r.Min.Y+r.Dy()/2)
	plain := draw(tb).Img.RGBAAt(dot.X, dot.Y)
	if plain != nrgba(palette.Faint) {
		t.Errorf("a dot with no badge is %v, want the faint colour", plain)
	}
	tb.Badges[ButtonSignatures] = color.NRGBA{0, 200, 0, 255}
	if got := draw(tb).Img.RGBAAt(dot.X, dot.Y); got != (color.RGBA{0, 200, 0, 255}) {
		t.Errorf("badge pixel %v", got)
	}
}

// sumRed totals the red channel over r, which differs between two renderings
// of the same text in different colours.
func sumRed(c *paint.Canvas, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			n += int(c.Img.RGBAAt(x, y).R)
		}
	}
	return n
}

// sumAlpha totals the opacity over r.
func sumAlpha(c *paint.Canvas, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			n += int(c.Img.RGBAAt(x, y).A)
		}
	}
	return n
}

func TestToolbarLaysOutOnDemand(t *testing.T) {
	face, _ := text.Sans().Face(theme.FontSize, false)
	// Before any layout the controls are laid out in an empty window, so
	// asking for them, or drawing, works without one.
	fresh := NewToolbar(palette, face, face)
	if fresh.ButtonRect(ButtonOpen).Empty() || fresh.DockRect().Empty() {
		t.Error("an unlaid toolbar has no controls")
	}
	unlaid := NewToolbar(palette, face, face)
	c := paint.New(400, 100)
	unlaid.Draw(c)
	if anyInk(c, c.Bounds()).Empty() {
		t.Error("an unlaid toolbar drew nothing")
	}
	if tb := newToolbar(t); tb.ButtonRect(ButtonNext) != tb.rects[ButtonNext] {
		t.Error("ButtonRect disagrees with the layout")
	}
}

// TestToolbarCompactsToFitNarrowWindows verifies that a narrow window leaves
// out the steps of compact in order until the dock fits, and never lets
// controls overlap.
func TestToolbarCompactsToFitNarrowWindows(t *testing.T) {
	tb := newToolbar(t)
	tb.Controls = false
	steps := -1
	for w := 700; w >= 200; w -= 5 {
		tb.Layout(image.Pt(w, 700))
		// The steps gone are a prefix of compact, and only as many as needed.
		gone := 0
		for _, step := range compact {
			if tb.shown(step[0]) {
				break
			}
			gone++
		}
		for i, step := range compact {
			for _, id := range step {
				if tb.shown(id) == (i < gone) {
					t.Errorf("width %d: control %d shown %v with %d steps gone", w, id, tb.shown(id), gone)
				}
			}
		}
		if gone < steps {
			t.Errorf("width %d: a narrower window shows more (%d steps gone, was %d)", w, gone, steps)
		}
		steps = gone
		if dock := tb.DockRect(); gone < len(compact) && (dock.Min.X < hudMargin || dock.Max.X > w-hudMargin) {
			t.Errorf("width %d: dock %v does not fit, with %d steps gone", w, dock, gone)
		}
		for i, a := range dockOrder {
			for _, b := range dockOrder[i+1:] {
				if tb.shown(a) && tb.shown(b) && tb.rects[a].Overlaps(tb.rects[b]) {
					t.Errorf("width %d: controls %d %v and %d %v overlap", w, a, tb.rects[a], b, tb.rects[b])
				}
			}
		}
	}
	if steps != len(compact) {
		t.Errorf("the narrowest window left out %d steps of %d", steps, len(compact))
	}
}

func TestSignaturesButtonShowsOnlyWhenNotHidden(t *testing.T) {
	tb := newToolbar(t)
	tb.Hidden[ButtonSignatures] = true
	tb.Layout(win)
	if tb.shown(ButtonSignatures) {
		t.Error("a hidden Signatures control is shown")
	}
	// The title gets the room.
	tb.Title = string(make([]byte, 400))
	tb.Layout(win)
	wide := tb.TitleRect()
	tb.Hidden[ButtonSignatures] = false
	tb.Layout(win)
	sig, themed := tb.rects[ButtonSignatures], tb.rects[ButtonTheme]
	if !tb.shown(ButtonSignatures) || sig.Max.X > themed.Min.X || tb.TitleRect().Dx() >= wide.Dx() {
		t.Fatalf("Signatures at %v, the theme switch at %v, title %v", sig, themed, tb.TitleRect())
	}
	tb.NoDocument = true
	tb.Layout(win)
	if tb.shown(ButtonSignatures) {
		t.Error("the signatures show with no document")
	}
}

func mid2(r image.Rectangle) image.Point { x, y := mid(r); return image.Pt(x, y) }

// sameIn reports whether a and b are alike, pixel for pixel, within r.
func sameIn(a, b *paint.Canvas, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.Img.RGBAAt(x, y) != b.Img.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

// TestToolbarWithoutABarMovesItsControlsToTheDock verifies that a window the
// desktop gives a title bar keeps the signatures and the menu in the dock, and
// leaves the pages the rest.
func TestToolbarWithoutABarMovesItsControlsToTheDock(t *testing.T) {
	tb := newToolbar(t)
	tb.NoBar = true
	tb.Layout(win)
	if !tb.BarRect().Empty() || !tb.TitleRect().Empty() || tb.Over(image.Pt(win.X/2, 10)) {
		t.Errorf("a bar at %v, a title at %v", tb.BarRect(), tb.TitleRect())
	}
	for _, id := range []ButtonID{ButtonTheme, ButtonMinimize, ButtonMaximize, ButtonCloseWindow} {
		if tb.shown(id) {
			t.Errorf("control %d shows without a bar", id)
		}
	}
	order := append(append([]ButtonID{}, dockOrder...), ButtonSignatures, ButtonMenu)
	for i, id := range order {
		if r := tb.rects[id]; r.Empty() || !r.In(tb.DockRect()) || i > 0 && r.Min.X < tb.rects[order[i-1]].Max.X {
			t.Errorf("control %d at %v, dock at %v", id, r, tb.DockRect())
		}
	}
	if c := draw(tb); !anyInk(c, image.Rect(0, 0, win.X, BarHeight)).Empty() {
		t.Error("something is drawn where the bar would be")
	}
	// A press on the menu works there, and one at the top is not the bar's.
	x, y := mid(tb.rects[ButtonMenu])
	tb.HandleEvent(ptr(platform.Press, platform.Left, x, y))
	if a := tb.HandleEvent(ptr(platform.Release, platform.Left, x, y)); a.Index != int(ButtonMenu) || a.Kind != ActionButton {
		t.Errorf("a click on the menu = %+v", a)
	}
	if a := tb.HandleEvent(ptr(platform.Press, platform.Left, 10, 10)); a != (Action{}) {
		t.Errorf("a press at the top = %+v", a)
	}
	// Unsigned documents show no signatures; a search takes the room of both.
	tb.Hidden[ButtonSignatures] = true
	tb.Layout(win)
	if tb.shown(ButtonSignatures) || !tb.shown(ButtonMenu) {
		t.Error("the dock of an unsigned document")
	}
	tb.Finding = true
	tb.Layout(win)
	if tb.shown(ButtonMenu) {
		t.Error("the menu shows during a search")
	}
	// An empty window keeps the menu.
	tb.Finding, tb.NoDocument = false, true
	tb.Layout(win)
	if !tb.shown(ButtonOpen) || !tb.shown(ButtonMenu) {
		t.Error("an empty window's dock lacks Open or the menu")
	}
}

func TestDockFade(t *testing.T) {
	tb := newToolbar(t)
	dock := tb.DockRect()
	area, reveal := tb.DockArea(), tb.RevealRect()
	if !dock.In(area) || !dock.In(reveal) || reveal.Max.Y != win.Y || reveal.Min.Y >= dock.Min.Y || reveal.Min.X >= dock.Min.X {
		t.Errorf("the dock at %v is not within its area %v and reach %v", dock, area, reveal)
	}
	draw := func(hide float64) *paint.Canvas {
		c := paint.New(win.X, win.Y)
		c.Fill(c.Bounds(), color.NRGBA{255, 0, 0, 255})
		tb.DockHide = hide
		tb.Draw(c)
		return c
	}
	x, y := mid(dock)
	shown, faint, gone := draw(0).Img.RGBAAt(x, y), draw(0.5).Img.RGBAAt(x, y), draw(1).Img.RGBAAt(x, y)
	if gone != (color.RGBA{255, 0, 0, 255}) || shown == gone || faint.G >= shown.G || faint.G <= gone.G {
		t.Errorf("the dock drawn %v shown, %v faint and %v gone", shown, faint, gone)
	}
	// The bar is drawn whatever the fade.
	if c := draw(1); c.Img.RGBAAt(win.X/2, BarHeight/2) == gone {
		t.Error("the bar faded with the dock")
	}
	// Faded out, it takes no pointer and its controls are not shown; the
	// bar's are.
	if tb.Over(image.Pt(x, y)) || !tb.ButtonRect(ButtonOpen).Empty() || tb.ButtonRect(ButtonMenu).Empty() {
		t.Error("the faded dock is still there")
	}
	// A frame that redraws none of it leaves it alone.
	tb.DockHide = 0.5
	c := paint.New(win.X, win.Y)
	c.PushClip(image.Rect(0, 0, 10, 10))
	tb.Draw(c)
	if c.Img.RGBAAt(x, y) != (color.RGBA{}) {
		t.Error("drew the dock outside the clip")
	}
}
