package widget

import (
	"image"
	"image/color"
	"strconv"

	"viewrab/internal/ui/icon"
	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/text"
	"viewrab/internal/ui/theme"
)

// ButtonID names a toolbar control.
type ButtonID int

// The toolbar's controls.
const (
	// In the dock at the bottom: open and find, then the page and zoom
	// groups.
	ButtonOpen ButtonID = iota
	ButtonFind          // starts a search, which the find field then shows in the dock
	ButtonPrev
	ButtonPage // the page number field
	ButtonNext
	ButtonZoomOut
	ButtonZoomMode // the zoom drop-down, which shows ZoomText
	ButtonZoomIn
	ButtonFit // switches between fitting the page and fitting its width
	// In the bar, at the right, or at the dock's end when there is no bar:
	// the status of the document's signatures, shown only when Hidden leaves
	// it, for a signed document, which opens its card; then the theme switch,
	// which only the bar has, and the application menu.
	ButtonSignatures
	ButtonTheme
	ButtonMenu
	// The window controls, at the bar's right end, shown when Controls is set.
	ButtonMinimize
	ButtonMaximize
	ButtonCloseWindow
	buttonCount
)

// Toolbar geometry, in pixels.
const (
	// BarHeight is the height of the bar along the top of the window, which
	// the pages lie below.
	BarHeight   = 52
	barPad      = 10 // inside the bar's ends
	barButton   = 36 // a control in the bar
	barGap      = 4  // between the controls in the bar
	hudMargin   = 16 // from the window's edges to the floating controls
	titleLogo   = 26 // the logo in the title
	dockHeight  = 44
	dockMargin  = 14 // below the dock
	dockPad     = 6  // inside the dock's ends
	dockButton  = 32
	dockGap     = 2  // between the dock's controls
	dockDivider = 11 // a group divider: a hairline with room either side
	dockRule    = 12 // from the dock's top and bottom to its dividers' ends
	toolIcon    = 18
	dockIcon    = 16
	dotSize     = 9 // the status dot of a status control
	pageWidth   = 36
	// dockShadow is how far the dock's shadow reaches beyond it.
	dockShadow = 28
	// dockReach is how far beyond the resting dock the pointer shows it: to
	// either side, and above it.
	dockReachX, dockReachY = 64, 48
	winButton              = 36 // a window control
	winIcon                = 16
	// FindWidth is the width of the find field in the dock; FindMinWidth is
	// the narrowest it shrinks to in a narrow window.
	FindWidth    = 340
	FindMinWidth = 120
)

// docOnly are the controls shown only while a document is open.
var docOnly = map[ButtonID]bool{
	ButtonFind: true, ButtonPrev: true, ButtonPage: true, ButtonNext: true, ButtonZoomOut: true,
	ButtonZoomMode: true, ButtonZoomIn: true, ButtonFit: true, ButtonSignatures: true,
}

// Toolbar is the window's controls: the bar along the top, with the title at
// its left and the status controls, the theme switch, the menu and the window
// controls at its right, which away from its controls is the handle the
// window is moved by; and the dock floating at the bottom, with the
// document's controls. A window with a title bar of its own has no bar: NoBar
// moves what the bar holds, the title aside, to the dock. Its coordinates are
// the window's.
type Toolbar struct {
	Palette theme.Palette
	// Face sets the controls and the title's name, and Small the facts after
	// it.
	Face, Small *text.Face

	// Title is the name shown at the top left, and Facts the facts about the
	// document after it, such as its pages and size.
	Title, Facts string
	// Page is the page shown, counting from 1, out of Pages.
	Page, Pages int
	// PageField is the page number being typed while EditingPage is set.
	PageField   Field
	EditingPage bool
	// ZoomText is shown in the zoom drop-down, such as "125%".
	ZoomText string
	// Finding gives the dock to the find field, in place of the page and
	// zoom controls.
	Finding bool
	// NoDocument hides the controls that work on a document.
	NoDocument bool
	// Disabled controls are drawn dimmed and ignore the pointer. On controls
	// are drawn as switched on, for example while their card is open.
	Disabled, On map[ButtonID]bool
	// Hidden controls are left off.
	Hidden map[ButtonID]bool
	// Labels are the text of the status controls, such as "2 signatures",
	// and Badges the colour of the dot before it.
	Labels map[ButtonID]string
	Badges map[ButtonID]color.NRGBA
	// NoBar leaves out the bar, for a window whose title bar the desktop
	// draws, or one that has none, such as a full-screen one.
	NoBar bool
	// Controls shows the window controls, for a window the compositor does
	// not decorate. Maximized shows the maximise control as one that
	// restores.
	Controls, Maximized bool
	// DockHide fades the dock out: at 0 it shows, at 1 it is gone and takes
	// no pointer, and between it is translucent.
	DockHide float64

	rects    [buttonCount]image.Rectangle
	bar      image.Rectangle // the bar along the top, which moves the window
	title    image.Rectangle // the title, in the bar
	dock     image.Rectangle
	inDock   [buttonCount]bool // the controls laid out in the dock
	snap     *image.RGBA       // what lies under the dock, while it fades
	dividers []int             // where the dock's dividers are
	pagesBox image.Rectangle   // where "/ Pages" is drawn
	find     image.Rectangle   // where the find field goes, while Finding
	size     image.Point
	laid     bool
	hover    ButtonID // -1 when none
	press    ButtonID // -1 when none
	// grab is where a left button went down on the bar, or nil. Moving the
	// pointer beyond dragSlop from it starts a window move.
	grab *image.Point
}

// NewToolbar returns a toolbar using palette, face for its controls and small
// for the facts in its title.
func NewToolbar(palette theme.Palette, face, small *text.Face) *Toolbar {
	return &Toolbar{
		Palette: palette, Face: face, Small: small, Disabled: map[ButtonID]bool{}, On: map[ButtonID]bool{},
		Hidden: map[ButtonID]bool{}, Labels: map[ButtonID]string{}, Badges: map[ButtonID]color.NRGBA{},
		hover: -1, press: -1,
		PageField: Field{Right: true, Accept: func(r rune) bool { return r >= '0' && r <= '9' }},
	}
}

// icons maps each button to its icon. The page field, the zoom drop-down and
// the status controls have none, and the theme switch shows the theme it
// switches to.
var icons = map[ButtonID]icon.Icon{
	ButtonOpen: icon.Open, ButtonFind: icon.Search, ButtonPrev: icon.Prev, ButtonNext: icon.Next,
	ButtonZoomOut: icon.Minus, ButtonZoomIn: icon.Plus, ButtonFit: icon.Fit, ButtonMenu: icon.More,
	ButtonMinimize: icon.WinMinimize, ButtonMaximize: icon.WinMaximize, ButtonCloseWindow: icon.WinClose,
}

// isControl reports whether id is a window control.
func isControl(id ButtonID) bool { return id >= ButtonMinimize }

// isStatus reports whether id is a status control, which shows a dot and a
// label.
func isStatus(id ButtonID) bool { return id == ButtonSignatures }

// pagesText is the page count shown after the page field.
func (t *Toolbar) pagesText() string { return "/ " + strconv.Itoa(t.Pages) }

// zoomWidth is the width of the zoom drop-down, which fits any percentage.
func (t *Toolbar) zoomWidth() int { return max(t.Face.Width("300%"), t.Face.Width(t.ZoomText)) + 16 }

// statusWidth is the width of status control id.
func (t *Toolbar) statusWidth(id ButtonID) int {
	return 14 + dotSize + 8 + t.Face.Width(t.Labels[id]) + 14
}

// shown reports whether control id is laid out and on view.
func (t *Toolbar) shown(id ButtonID) bool {
	return !t.rects[id].Empty() && !(t.NoDocument && docOnly[id]) && !(t.inDock[id] && t.dockGone())
}

// Layout places the controls in a window of size: the bar along the top, and
// the dock centred at the bottom. A window too
// narrow for the whole dock leaves out, a step at a time, the controls that
// the keyboard and the pointer stand in for.
func (t *Toolbar) Layout(size image.Point) {
	t.size, t.laid = size, true
	t.rects = [buttonCount]image.Rectangle{}
	t.layoutTop()
	hidden := map[ButtonID]bool{}
	for _, step := range compact {
		if t.layoutDock(hidden) {
			break
		}
		for _, id := range step {
			hidden[id] = true
		}
	}
	if !t.layoutDock(hidden) {
		t.layoutDock(hidden) // the narrowest dock there is; it may overflow
	}
	t.layoutTitle()
}

// compact lists, in the order a narrow dock leaves them out, the controls it
// can do without: fit, which the zoom menu offers too; zoom in and out, which
// a pinch or the keyboard does; and the previous and next page buttons, which
// scrolling stands in for.
var compact = [][]ButtonID{{ButtonFit}, {ButtonZoomOut, ButtonZoomIn}, {ButtonPrev, ButtonNext}}

// layoutTop places the bar and its controls, from its right end, unless
// NoBar is set.
func (t *Toolbar) layoutTop() {
	t.bar = image.Rectangle{}
	if t.NoBar {
		return
	}
	t.bar = image.Rect(0, 0, t.size.X, BarHeight)
	right := t.size.X - barPad
	y := (BarHeight - barButton) / 2
	place := func(id ButtonID, w int) {
		t.rects[id] = image.Rect(right-w, y, right, y+barButton)
		right -= w + barGap
	}
	if t.Controls {
		for id := ButtonCloseWindow; id >= ButtonMinimize; id-- {
			place(id, barButton)
		}
		right -= 2 * barGap
	}
	place(ButtonMenu, barButton)
	place(ButtonTheme, barButton)
	if t.signed() {
		right -= barGap
		place(ButtonSignatures, t.statusWidth(ButtonSignatures))
	}
}

// signed reports whether the status of the document's signatures is shown.
func (t *Toolbar) signed() bool { return !t.NoDocument && !t.Hidden[ButtonSignatures] }

// topLeft returns the left edge of the leftmost control in the bar.
func (t *Toolbar) topLeft() int {
	left := t.size.X - barPad
	for id := ButtonSignatures; id < buttonCount; id++ {
		if t.shown(id) {
			left = min(left, t.rects[id].Min.X)
		}
	}
	return left
}

// layoutTitle places the title at the bar's left, as wide as its text, within
// the room the controls leave. Without a bar there is none.
func (t *Toolbar) layoutTitle() {
	t.title = image.Rectangle{}
	if t.NoBar {
		return
	}
	w := titleLogo + 10 + t.Face.Width(t.Title)
	if t.Facts != "" {
		w += 10 + t.Small.Width(t.Facts)
	}
	x := barPad + 6
	w = max(min(w, t.topLeft()-16-x), titleLogo)
	t.title = image.Rect(x, 0, x+w, BarHeight)
}

// dockItem is a control of the dock, or a divider when id is -1.
type dockItem struct {
	id ButtonID
	w  int
}

// layoutDock places the dock's controls, leaving out the hidden ones, centred
// at the bottom. It reports whether the dock fits the window.
func (t *Toolbar) layoutDock(hidden map[ButtonID]bool) bool {
	for id := ButtonOpen; id <= ButtonFit; id++ {
		t.rects[id] = image.Rectangle{}
	}
	if t.NoBar {
		t.rects[ButtonSignatures], t.rects[ButtonMenu] = image.Rectangle{}, image.Rectangle{}
	}
	t.find, t.pagesBox, t.dividers = image.Rectangle{}, image.Rectangle{}, nil
	room := t.size.X - 2*hudMargin
	items := []dockItem{{ButtonOpen, dockButton}}
	switch {
	case t.NoDocument:
	case t.Finding:
		fixed := 2*dockPad + 2*dockButton + 2*dockGap
		items = append(items, dockItem{ButtonFind, dockButton}, dockItem{-2, max(min(FindWidth, room-fixed), FindMinWidth)})
	default:
		items = append(items, dockItem{ButtonFind, dockButton}, dockItem{-1, dockDivider},
			dockItem{ButtonPrev, dockButton}, dockItem{ButtonPage, pageWidth}, dockItem{-3, t.Face.Width(t.pagesText()) + 6},
			dockItem{ButtonNext, dockButton}, dockItem{-1, dockDivider},
			dockItem{ButtonZoomOut, dockButton}, dockItem{ButtonZoomMode, t.zoomWidth()}, dockItem{ButtonZoomIn, dockButton},
			dockItem{ButtonFit, dockButton})
	}
	// What the bar holds otherwise comes last, except during a search, which
	// needs the room.
	if t.NoBar && (t.NoDocument || !t.Finding) {
		items = append(items, dockItem{-1, dockDivider})
		if t.signed() {
			items = append(items, dockItem{ButtonSignatures, t.statusWidth(ButtonSignatures)})
		}
		items = append(items, dockItem{ButtonMenu, dockButton})
	}
	var kept []dockItem
	w := 2 * dockPad
	for _, it := range items {
		if it.id >= 0 && hidden[it.id] {
			continue
		}
		kept = append(kept, it)
		w += it.w + dockGap
	}
	w -= dockGap
	x := (t.size.X - w) / 2
	t.dock = image.Rect(x, t.size.Y-dockMargin-dockHeight, x+w, t.size.Y-dockMargin)
	t.inDock = [buttonCount]bool{}
	x += dockPad
	cy := t.dock.Min.Y + dockHeight/2
	for _, it := range kept {
		r := image.Rect(x, cy-dockButton/2, x+it.w, cy+dockButton/2)
		switch it.id {
		case -1:
			t.dividers = append(t.dividers, x+it.w/2)
		case -2:
			t.find = r
		case -3:
			t.pagesBox = r
		default:
			t.rects[it.id], t.inDock[it.id] = r, true
		}
		x += it.w + dockGap
	}
	return w <= room
}

// Over reports whether p is on the bar or the dock, which take the pointer
// from the pages beneath.
func (t *Toolbar) Over(p image.Point) bool {
	t.ensureLaid()
	return p.In(t.bar) || p.In(t.dock) && !t.dockGone()
}

// dockGone reports whether the dock has faded out.
func (t *Toolbar) dockGone() bool { return t.DockHide >= 1 }

// ensureLaid lays the toolbar out at its last size, if it has not been.
func (t *Toolbar) ensureLaid() {
	if !t.laid {
		t.Layout(t.size)
	}
}

// controlAt returns the control at p, enabled or not, or -1.
func (t *Toolbar) controlAt(p image.Point) ButtonID {
	for id := range buttonCount {
		if t.shown(id) && p.In(t.rects[id]) {
			return id
		}
	}
	return -1
}

// hitTest returns the enabled control at p, or -1.
func (t *Toolbar) hitTest(p image.Point) ButtonID {
	for id := range buttonCount {
		if t.shown(id) && p.In(t.rects[id]) && !t.Disabled[id] {
			return id
		}
	}
	return -1
}

// HandleEvent applies a pointer event, in window coordinates. A left release
// over the control it was pressed on returns ActionButton, except for the
// page field and the zoom drop-down, which return it on the press: the page
// field to take the keys, and the zoom drop-down to open its menu. On the bar
// away from its controls, a left press returns ActionTitlePress, the first
// move past dragSlop returns ActionMove, and a right press returns
// ActionMenu; these carry At set to the pointer. Other events return the
// zero Action.
func (t *Toolbar) HandleEvent(ev platform.PointerEvent) Action {
	t.ensureLaid()
	p := image.Pt(int(ev.X), int(ev.Y))
	switch ev.Kind {
	case platform.Move:
		t.hover = t.hitTest(p)
		if g := t.grab; g != nil && (abs(p.X-g.X) > dragSlop || abs(p.Y-g.Y) > dragSlop) {
			t.grab = nil
			return Action{Kind: ActionMove, At: p}
		}
	case platform.Leave:
		t.hover = -1
	case platform.Press:
		// The bar moves the window wherever it has no control, disabled
		// ones included.
		onTitle := p.In(t.bar) && t.controlAt(p) < 0
		switch {
		case ev.Button == platform.Left && onTitle:
			t.grab = &p
			return Action{Kind: ActionTitlePress, At: p}
		case ev.Button == platform.Left:
			t.press = t.hitTest(p)
			if t.press == ButtonPage || t.press == ButtonZoomMode {
				id := t.press
				t.press = -1
				return Action{Kind: ActionButton, Index: int(id), At: p}
			}
		case ev.Button == platform.Right && onTitle:
			return Action{Kind: ActionMenu, At: p}
		}
	case platform.Release:
		pressed := t.press
		t.press, t.grab = -1, nil
		if ev.Button == platform.Left && pressed >= 0 && t.hitTest(p) == pressed {
			return Action{Kind: ActionButton, Index: int(pressed)}
		}
	}
	return Action{}
}

func abs(v int) int { return max(v, -v) }

// dim returns col at the opacity of a disabled control.
func dim(col color.NRGBA) color.NRGBA {
	col.A = uint8(int(col.A) * 35 / 100)
	return col
}

// Draw paints the floating controls. The find field's place, while Finding,
// is left for its owner to draw.
func (t *Toolbar) Draw(c *paint.Canvas) {
	t.ensureLaid()
	if !t.NoBar {
		t.drawBar(c)
		t.drawTitle(c)
	}
	for id := range buttonCount {
		if t.shown(id) && !t.inDock[id] {
			t.drawControl(c, id)
		}
	}
	if t.dockGone() {
		return
	}
	area := t.DockArea()
	if !area.Overlaps(c.Clip()) {
		return
	}
	fade := t.DockHide > 0
	if fade {
		t.snap = c.Snapshot(area, t.snap)
	}
	t.drawDock(c)
	if fade {
		c.Fade(t.snap, 1-t.DockHide)
	}
}

// drawDock draws the dock and its controls.
func (t *Toolbar) drawDock(c *paint.Canvas) {
	p := t.Palette
	Glass(c, t.dock, dockHeight/2, p)
	for _, x := range t.dividers {
		c.Fill(image.Rect(x, t.dock.Min.Y+dockRule, x+1, t.dock.Max.Y-dockRule), p.Border)
	}
	for id := range buttonCount {
		if t.shown(id) && t.inDock[id] {
			t.drawControl(c, id)
		}
	}
	if t.shown(ButtonPage) && !t.pagesBox.Empty() {
		r := t.pagesBox
		t.Face.Draw(c, r.Min.X+4, r.Min.Y+(r.Dy()-t.Face.Height())/2, t.pagesText(), p.Muted)
	}
}

// drawControl draws control id: its background for its state, and its icon
// or text.
func (t *Toolbar) drawControl(c *paint.Canvas, id ButtonID) {
	p := t.Palette
	r := t.rects[id]
	radius := r.Dy() / 2
	fg := p.Muted
	switch {
	case isStatus(id) && !t.Disabled[id]:
		// A status control is a chip, so that it reads as a button.
		bg := p.Chip
		if t.hover == id {
			bg = p.ChipHover
		}
		c.FillRound(r, radius, bg)
		if t.hover == id || t.On[id] {
			fg = p.Text
		}
	case id == ButtonCloseWindow && t.hover == id:
		c.FillRound(r, radius, theme.CloseHover)
		fg = color.NRGBA{255, 255, 255, 255}
	case t.Disabled[id]:
		fg = dim(p.Muted)
	case t.On[id] && !isStatus(id):
		c.FillRound(r, radius, p.Accent)
		fg = p.OnAccent
	case t.press == id && t.hover == id:
		c.FillRound(r, radius, p.Active)
		fg = p.Text
	case t.hover == id:
		c.FillRound(r, radius, p.Hover)
		fg = p.Text
	}
	switch {
	case id == ButtonPage:
		t.drawPage(c, r)
	case id == ButtonZoomMode:
		t.drawZoom(c, r, fg)
	case isStatus(id):
		t.drawStatus(c, id, r, fg)
	case id == ButtonTheme:
		ic := icon.Moon
		if p.Dark {
			ic = icon.Sun
		}
		drawIcon(c, r, ic, fg, toolIcon)
	case isControl(id):
		ic := icons[id]
		if id == ButtonMaximize && t.Maximized {
			ic = icon.WinRestore
		}
		drawIcon(c, r, ic, fg, winIcon)
	case t.inDock[id]:
		drawIcon(c, r, icons[id], fg, dockIcon)
	default:
		drawIcon(c, r, icons[id], fg, toolIcon)
	}
}

// drawIcon draws ic, size pixels square, centred in r.
func drawIcon(c *paint.Canvas, r image.Rectangle, ic icon.Icon, col color.NRGBA, size int) {
	x, y := r.Min.X+(r.Dx()-size)/2, r.Min.Y+(r.Dy()-size)/2
	icon.Draw(c, image.Rect(x, y, x+size, y+size), ic, col, 1.7)
}

// drawBar draws the bar along the top: an opaque band, its edge and a short
// shadow it casts on the pages below.
func (t *Toolbar) drawBar(c *paint.Canvas) {
	p, r := t.Palette, t.bar
	c.Fill(r, p.Sheet)
	c.Fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), p.Border)
	for i, a := range barShadow(p) {
		c.Fill(image.Rect(r.Min.X, r.Max.Y+i, r.Max.X, r.Max.Y+i+1), color.NRGBA{0, 0, 0, a})
	}
}

// barShadow returns the opacity of each row of the shadow under the bar,
// downwards: deeper in the dark palette, where a light one would not show.
func barShadow(p theme.Palette) []uint8 {
	if p.Dark {
		return []uint8{60, 32, 14, 5}
	}
	return []uint8{14, 7, 3}
}

// drawTitle draws the title at the bar's left: the logo, the name, and the
// facts, shortened to fit.
func (t *Toolbar) drawTitle(c *paint.Canvas) {
	p, r := t.Palette, t.title
	ly := r.Min.Y + (r.Dy()-titleLogo)/2
	logo := image.Rect(r.Min.X, ly, r.Min.X+titleLogo, ly+titleLogo)
	icon.DrawLogo(c, logo)
	x := logo.Max.X + 10
	limit := r.Max.X
	if x >= limit {
		return
	}
	name := t.Face.Fit(t.Title, limit-x)
	t.Face.Draw(c, x, r.Min.Y+(r.Dy()-t.Face.Height())/2, name, p.Text)
	x += t.Face.Width(name) + 10
	if t.Facts != "" && x < limit {
		facts := t.Small.Fit(t.Facts, limit-x)
		t.Small.Draw(c, x, r.Min.Y+(r.Dy()-t.Small.Height())/2+1, facts, p.Faint)
	}
}

// drawStatus draws status control id into r: its dot, in the colour of its
// badge, and its label.
func (t *Toolbar) drawStatus(c *paint.Canvas, id ButtonID, r image.Rectangle, fg color.NRGBA) {
	p := t.Palette
	if t.On[id] {
		c.StrokeRound(r, r.Dy()/2, 1, p.Muted)
	}
	col, ok := t.Badges[id]
	if !ok {
		col = p.Faint
	}
	cy := r.Min.Y + r.Dy()/2
	dot := image.Rect(r.Min.X+14, cy-dotSize/2, r.Min.X+14+dotSize, cy-dotSize/2+dotSize)
	glow := col
	glow.A = 60
	c.FillRound(dot.Inset(-3), dotSize, glow)
	c.FillRound(dot, dotSize/2, col)
	t.Face.Draw(c, dot.Max.X+8, cy-t.Face.Height()/2, t.Labels[id], fg)
}

// drawPage draws the page field into r. It shows the page number, or while the
// field is being edited, the typed text with its caret inside a focus ring.
func (t *Toolbar) drawPage(c *paint.Canvas, r image.Rectangle) {
	p := t.Palette
	text := r.Inset(4)
	if !t.EditingPage {
		page := strconv.Itoa(t.Page)
		t.Face.Draw(c, text.Max.X-t.Face.Width(page), text.Min.Y+(text.Dy()-t.Face.Height())/2, page, p.Text)
		return
	}
	field := r.Inset(2)
	c.FillRound(field, theme.Radius, p.Hover)
	c.StrokeRound(field, theme.Radius, 1, p.Accent)
	t.PageField.Draw(c, r.Inset(6), t.Face, p, p.Text, true)
}

// drawZoom draws the zoom drop-down into r: its percentage.
func (t *Toolbar) drawZoom(c *paint.Canvas, r image.Rectangle, fg color.NRGBA) {
	label := t.Face.Fit(t.ZoomText, r.Dx()-8)
	t.Face.Draw(c, r.Min.X+(r.Dx()-t.Face.Width(label))/2, r.Min.Y+(r.Dy()-t.Face.Height())/2, label, fg)
}

// ButtonRect returns where control id is, in window coordinates, or an empty
// rectangle when it is not shown.
func (t *Toolbar) ButtonRect(id ButtonID) image.Rectangle {
	t.ensureLaid()
	if !t.shown(id) {
		return image.Rectangle{}
	}
	return t.rects[id]
}

// FindRect returns where the find field goes in the dock while Finding, or an
// empty rectangle.
func (t *Toolbar) FindRect() image.Rectangle {
	t.ensureLaid()
	return t.find
}

// DockRect returns where the dock is.
func (t *Toolbar) DockRect() image.Rectangle {
	t.ensureLaid()
	return t.dock
}

// DockArea returns what the dock covers, its shadow included.
func (t *Toolbar) DockArea() image.Rectangle {
	t.ensureLaid()
	return t.dock.Inset(-dockShadow)
}

// RevealRect returns where the pointer shows the dock wholly: around it, down
// to the window's bottom edge.
func (t *Toolbar) RevealRect() image.Rectangle {
	t.ensureLaid()
	r := t.dock
	return image.Rect(r.Min.X-dockReachX, r.Min.Y-dockReachY, r.Max.X+dockReachX, t.size.Y)
}

// TitleRect returns where the title is in the bar, or an empty rectangle.
func (t *Toolbar) TitleRect() image.Rectangle {
	t.ensureLaid()
	return t.title
}

// BarRect returns where the bar is, or an empty rectangle.
func (t *Toolbar) BarRect() image.Rectangle {
	t.ensureLaid()
	return t.bar
}
