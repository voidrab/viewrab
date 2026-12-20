package app

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"viewrab/internal/ui/pageview"

	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/widget"
)

// hit returns the section at p. The window's frame lies over the edges of the
// window, and the card and the floating controls over the pages.
func (a *App) hit(p image.Point) section {
	switch {
	case a.edgeAt(p) != 0:
		return sectionFrame
	case p.In(a.panelRect()):
		return sectionPanel
	case a.toolbar.Over(p):
		return sectionToolbar
	case p.In(a.content()):
		return sectionContent
	}
	return sectionNone
}

// origin returns the origin of a section's own coordinates: the card's
// top-left corner for the card, and the window's for the rest.
func (a *App) origin(s section) image.Point {
	switch s {
	case sectionContent:
		return a.content().Min
	case sectionPanel:
		return a.panelRect().Min
	}
	return image.Point{}
}

// pointer routes a pointer event to the section it belongs to. While a button
// is held, every event goes to the section the press began in, so a drag can
// go beyond it.
func (a *App) pointer(ev platform.PointerEvent) {
	a.dockPointer(image.Pt(int(ev.X), int(ev.Y)), ev.Kind != platform.Leave)
	if act, taken := a.password.HandlePointer(ev, a.bounds()); taken {
		a.capture = sectionNone
		a.passwordAction(act)
		a.setCursor(platform.CursorDefault)
		return
	}
	// An open menu takes every event, and a press elsewhere closes it.
	if chosen, taken := a.menu.HandlePointer(ev); taken {
		a.choose(chosen)
		a.invalidate()
		return
	}
	// The About dialog takes every event while it is open, and opens the links
	// clicked in it.
	if uri, taken := a.about.HandlePointer(ev, a.bounds()); taken {
		if uri != "" && a.opts.OpenURI != nil {
			a.opts.OpenURI(uri)
		}
		a.showLinkCursor(sectionNone)
		a.invalidate()
		return
	}
	// So does a signature's dialog.
	if a.certs.HandlePointer(ev, a.bounds()) {
		a.showLinkCursor(sectionNone)
		a.invalidate()
		return
	}
	p := image.Pt(int(ev.X), int(ev.Y))
	// A press outside the page field ends the typing of a page number, which
	// then goes to that page, as an input does when it loses the focus.
	if ev.Kind == platform.Press && a.toolbar.EditingPage && !p.In(a.toolbar.ButtonRect(widget.ButtonPage)) {
		a.endPageEdit(true)
	}
	under := a.hit(p)
	if ev.Kind == platform.Enter {
		// The pointer comes back from elsewhere, such as from a move the
		// compositor ran, with no button held for any section.
		a.capture = sectionNone
	}
	if a.capture == sectionNone {
		cursor := platform.ResizeCursor(a.edgeAt(p))
		if ev.Kind == platform.Leave {
			cursor = platform.CursorDefault
		}
		if ev.Kind == platform.Leave || cursor != platform.CursorDefault {
			a.setCursor(cursor)
		} else {
			defer a.showLinkCursor(under)
		}
	}
	target := under
	if a.capture != sectionNone {
		target = a.capture
	}
	// Leaving a section ends its hover.
	var dirty []image.Rectangle
	if a.capture == sectionNone && under != a.hover {
		dirty = a.deliver(a.hover, platform.PointerEvent{Kind: platform.Leave})
		a.hover = under
	}
	if ev.Kind == platform.Leave {
		a.deliver(a.hover, ev)
		a.hover = sectionNone
		a.invalidate()
		return
	}
	if ev.Kind == platform.Press && a.capture == sectionNone {
		a.capture = under
	}
	local := ev
	o := a.origin(target)
	local.X, local.Y = ev.X-float64(o.X), ev.Y-float64(o.Y)
	dirty = append(dirty, a.deliver(target, local)...)
	if ev.Kind == platform.Release {
		a.capture = sectionNone
	}
	// A move, which comes many times a frame, redraws only what it changed;
	// anything else, all of it.
	if ev.Kind == platform.Move {
		a.invalidateIn(dirty...)
	} else {
		a.invalidate()
	}
}

// deliver passes ev, in section coordinates, to the floating controls, the
// page view, the card or the frame, and carries out what it asks
// for. It returns where in the window that may have changed what is shown:
// the bar and the dock for the controls, nothing for the frame or for the
// pages when they show no change, and the whole window otherwise.
func (a *App) deliver(s section, ev platform.PointerEvent) []image.Rectangle {
	switch s {
	case sectionNone:
		return nil
	case sectionFrame:
		a.frameAction(ev)
		return nil
	case sectionToolbar:
		// Its hover and press show only on the controls, unless it acted.
		if a.deliverToolbar(ev) {
			return []image.Rectangle{a.bounds()}
		}
		return []image.Rectangle{a.toolbar.BarRect(), a.toolbar.DockRect()}
	case sectionContent:
		if d := a.current(); d != nil && !(ev.Kind == platform.Press && ev.Button == platform.Right) {
			if !d.view.HandlePointer(ev) {
				return nil
			}
			return []image.Rectangle{a.bounds()}
		}
	}
	a.deliverOther(s, ev)
	return []image.Rectangle{a.bounds()}
}

// deliverOther is deliver for the sections other than the frame.
func (a *App) deliverOther(s section, ev platform.PointerEvent) {
	switch s {
	case sectionPanel:
		if a.side == sideSignatures {
			a.sigPanelAction(a.sigPanel.HandlePointer(ev, a.panelRect().Size()))
			return
		}
		a.panelAction(a.panel.HandlePointer(ev, a.panelRect().Size()))
	case sectionContent:
		// The pages take the rest, in deliver: what is left is the empty
		// window and a right press, which opens the context menu.
		if a.current() == nil {
			a.hintPointer(ev)
			return
		}
		o := a.origin(sectionContent)
		a.openContextMenu(image.Pt(int(ev.X)+o.X, int(ev.Y)+o.Y))
	}
}

// deliverToolbar passes ev to the find field, while it is open and ev is on
// it, or else to the toolbar, and carries out what they ask for. It reports
// whether either asked for anything, which may change more than the
// controls.
func (a *App) deliverToolbar(ev platform.PointerEvent) bool {
	// The find field lies in the dock but takes its own events.
	if a.current() != nil && a.findBar.Open {
		a.syncFind() // The step buttons show only with matches.
		if act, over := a.findBar.HandlePointer(ev, a.findRect()); over {
			a.toolbar.HandleEvent(platform.PointerEvent{Kind: platform.Leave})
			a.findAction(act)
			return act != widget.FindNone
		}
	}
	act := a.toolbar.HandleEvent(ev)
	a.toolbarAction(act)
	return act != (widget.Action{})
}

// toolbarAction carries out what the toolbar asked for.
func (a *App) toolbarAction(act widget.Action) {
	if act.Kind != widget.ActionButton {
		a.titleAction(act)
		return
	}
	id := widget.ButtonID(act.Index)
	if a.controlAction(id) {
		return
	}
	switch id {
	case widget.ButtonOpen:
		a.pick()
		return
	case widget.ButtonFind:
		if a.findBar.Open {
			a.closeFind()
		} else {
			a.openFind()
		}
		return
	case widget.ButtonSignatures:
		a.toggleSide(sideSignatures)
		return
	case widget.ButtonTheme:
		a.toggleTheme()
		return
	case widget.ButtonMenu:
		a.openAppMenu()
		return
	}
	d := a.current()
	if d == nil {
		return
	}
	switch id {
	case widget.ButtonPrev:
		d.view.GoToPage(d.view.Page() - 1)
	case widget.ButtonNext:
		d.view.GoToPage(d.view.Page() + 1)
	case widget.ButtonZoomOut:
		d.view.ZoomOut()
	case widget.ButtonZoomIn:
		d.view.ZoomIn()
	case widget.ButtonZoomMode:
		a.openZoomMenu()
	case widget.ButtonFit:
		fit := pageview.ZoomPresets[1] // the whole page
		if i := d.view.ZoomPresetIndex(); i >= 0 && pageview.ZoomPresets[i] == fit {
			fit = pageview.ZoomPresets[0] // its width
		}
		d.view.SetZoomPreset(fit)
	case widget.ButtonPage:
		a.startPageEdit(act.At)
	}
}

// menuKind says which drop-down the menu belongs to.
type menuKind int

const (
	menuZoom    menuKind = iota // the zoom presets
	menuApp                     // the application menu
	menuContext                 // the page's context menu
)

// menuItem is an item of a menu: its label, its key shortcut, if it has one,
// and what choosing it does. A disabled one cannot be chosen.
type menuItem struct {
	label, shortcut string
	disabled        bool
	do              func()
}

// setMenu fills the menu of kind with items, checked at checked, or none
// when it is -1, for the caller to show. It takes the pointer from the
// sections: the open menu takes every event, including the release of a press
// that opened it.
func (a *App) setMenu(kind menuKind, items []menuItem, checked int) {
	a.deliver(a.hover, platform.PointerEvent{Kind: platform.Leave})
	a.hover, a.capture = sectionNone, sectionNone
	m := a.menu
	a.menuKind, a.menuDo, m.Checked = kind, nil, checked
	m.Items, m.Shortcuts, m.Disabled = nil, nil, nil
	for _, it := range items {
		a.menuDo = append(a.menuDo, it.do)
		m.Items = append(m.Items, it.label)
		m.Shortcuts = append(m.Shortcuts, it.shortcut)
		m.Disabled = append(m.Disabled, it.disabled)
	}
}

// openAppMenu opens the application menu at its button.
func (a *App) openAppMenu() {
	d := a.current()
	theme := "Dark Theme"
	if a.opts.Palette.Dark {
		theme = "Light Theme"
	}
	full := "Full Screen"
	if a.fullscreen {
		full = "Leave Full Screen"
	}
	a.setMenu(menuApp, []menuItem{
		{label: "Open…", shortcut: "Ctrl+O", do: a.pick},
		{label: "New Window", shortcut: "Ctrl+N", disabled: a.s.opts.NewWindow == nil, do: a.newWindow},
		{label: "Print…", shortcut: "Ctrl+P", disabled: d == nil || a.opts.Print == nil, do: a.print},
		{label: full, shortcut: "F11", do: func() { a.win.SetFullscreen(!a.fullscreen) }},
		{label: "Check PDF/A…", disabled: d == nil, do: a.checkPDFA},
		{label: theme, do: a.toggleTheme},
		{label: "About Viewrab", do: a.about.Show},
	}, -1)
	a.menu.Show(a.toolbar.ButtonRect(widget.ButtonMenu), a.bounds())
}

// openContextMenu opens the page's context menu at at, in window coordinates.
// Copy is offered only while text is selected.
func (a *App) openContextMenu(at image.Point) {
	v := a.current().view
	a.setMenu(menuContext, []menuItem{
		{label: "Copy", shortcut: "Ctrl+C", disabled: !v.HasSelection(), do: a.copySelection},
		{label: "Select All", shortcut: "Ctrl+A", do: v.SelectAll},
	}, -1)
	a.menu.ShowAt(at, a.bounds())
}

// openZoomMenu opens the zoom presets at the zoom drop-down.
func (a *App) openZoomMenu() {
	v := a.current().view
	var items []menuItem
	for _, p := range pageview.ZoomPresets {
		items = append(items, menuItem{label: p.Label, do: func() { v.SetZoomPreset(p) }})
	}
	a.setMenu(menuZoom, items, v.ZoomPresetIndex())
	a.menu.Show(a.toolbar.ButtonRect(widget.ButtonZoomMode), a.bounds())
}

// choose carries out the choice of item i, if it is one, in the menu.
func (a *App) choose(i int) {
	if i >= 0 && i < len(a.menuDo) {
		a.menuDo[i]()
	}
}

// startPageEdit gives the page field the keys, with the page number in it
// selected so that typing replaces it. If the field is already being edited,
// it instead moves the caret to the toolbar point at.
func (a *App) startPageEdit(at image.Point) {
	tb := a.toolbar
	if tb.EditingPage {
		tb.PageField.CaretAt(a.face, tb.ButtonRect(widget.ButtonPage).Inset(6), at.X)
		return
	}
	tb.EditingPage, a.pageDoc = true, a.current()
	tb.PageField.SetText(strconv.Itoa(tb.Page))
	tb.PageField.SelectAll()
}

// endPageEdit takes the keys back from the page field. With commit set, the
// view goes to the page typed, clamped to the document, unless what was typed
// is not a number.
func (a *App) endPageEdit(commit bool) {
	if !a.toolbar.EditingPage {
		return
	}
	a.toolbar.EditingPage = false
	d := a.pageDoc
	a.pageDoc = nil
	if n, err := strconv.Atoi(a.toolbar.PageField.String()); commit && d != nil && err == nil {
		d.view.GoToPage(min(max(n, 1), d.view.Pages()) - 1)
	}
}

// pageKey applies a key press to the page field and reports whether it took
// it: Enter goes to the page typed and Escape leaves the field; the field
// takes every other key except Ctrl shortcuts, Ctrl+A aside.
func (a *App) pageKey(ev platform.KeyEvent) bool {
	switch ev.Key {
	case platform.KeyEnter:
		a.endPageEdit(true)
		return true
	case platform.KeyEscape:
		a.endPageEdit(false)
		return true
	}
	if ev.Mods&platform.Ctrl != 0 && ev.Rune != 'a' {
		return false
	}
	a.toolbar.PageField.Key(ev)
	return true
}

// hintPointer handles a pointer event, in content coordinates, over the empty
// state: its open button lights up under the pointer and opens a file when
// clicked.
func (a *App) hintPointer(ev platform.PointerEvent) {
	content := a.content()
	_, _, _, button := a.hintLayout(content)
	over := image.Pt(int(ev.X), int(ev.Y)).Add(content.Min).In(button)
	a.hintHover = over && ev.Kind != platform.Leave
	if over && ev.Kind == platform.Release && ev.Button == platform.Left {
		a.pick()
	}
}

// key handles shortcuts, passing everything else to the view. It reports
// whether the shortcut asks to quit.
func (a *App) key(ev platform.KeyEvent) (quit bool) {
	if !ev.Down {
		return false
	}
	if a.password.Open {
		a.passwordKey(ev)
		return false
	}
	if a.menu.Open {
		a.choose(a.menu.HandleKey(ev))
		a.invalidate()
		return false
	}
	if a.about.Open {
		a.about.HandleKey(ev)
		a.invalidate()
		return false
	}
	if a.certs.Open {
		a.certs.HandleKey(ev, a.bounds())
		a.invalidate()
		return false
	}
	switch ev.Key {
	case platform.KeyF11:
		a.win.SetFullscreen(!a.fullscreen)
		return false
	case platform.KeyF3:
		a.findAgain(ev.Mods&platform.Shift != 0)
		return false
	}
	if a.toolbar.EditingPage && a.pageKey(ev) {
		a.invalidate()
		return false
	}
	if ev.Mods&platform.Ctrl != 0 && a.shortcut(ev) {
		return ev.Rune == 'q' || ev.Rune == 'w'
	}
	if a.findBar.Open && ev.Mods&platform.Ctrl == 0 {
		a.findAction(a.findBar.HandleKey(ev))
		a.invalidate()
		// The keys that move through the document still do, with the bar open.
		switch ev.Key {
		case platform.KeyUp, platform.KeyDown, platform.KeyPageUp, platform.KeyPageDown:
		default:
			return false
		}
	}
	if d := a.current(); d != nil && d.view.HandleEvent(ev) {
		a.invalidate()
		return false
	}
	// Escape that clears no selection closes the panel, or else leaves full
	// screen.
	if ev.Key == platform.KeyEscape {
		switch {
		case a.side != sideNone:
			a.setSide(sideNone)
		case a.fullscreen:
			a.win.SetFullscreen(false)
		}
	}
	return false
}

// openFind shows the find bar for the document, starting from the text
// selected in it.
func (a *App) openFind() {
	d := a.current()
	if d == nil {
		return
	}
	a.endPageEdit(false)
	if a.findBar.Open && a.findDoc == d {
		a.findBar.SelectAll()
		return
	}
	a.findDoc, a.findBar.Open = d, true
	a.findBar.SetText("")
	if sel := firstLine(d.view.SelectedText()); sel != "" {
		a.findBar.SetText(sel)
		a.findBar.SelectAll()
		d.view.Find(sel)
	}
	a.invalidate()
}

// findAgain goes to the next match, or the previous one, opening the find
// field first if it is closed.
func (a *App) findAgain(back bool) {
	if !a.findBar.Open {
		a.openFind()
		return
	}
	act := widget.FindNext
	if back {
		act = widget.FindPrev
	}
	a.findAction(act)
	a.invalidate()
}

// firstLine returns the first line of s, cut to at most 100 runes and trimmed
// of white space.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return strings.TrimSpace(s)
}

// closeFind hides the find bar and removes the highlights of its search.
func (a *App) closeFind() {
	if a.findDoc != nil {
		a.findDoc.view.ClearFind()
	}
	a.findDoc, a.findBar.Open = nil, false
	a.findBar.SetText("")
	a.invalidate()
}

// findAction carries out what the find bar asked for.
func (a *App) findAction(act widget.FindAction) {
	// The field takes the pointer only while open, so it never asks to
	// open.
	if a.findDoc == nil {
		return
	}
	v := a.findDoc.view
	switch act {
	case widget.FindEdited:
		v.Find(string(a.findBar.Text))
	case widget.FindNext:
		v.FindNext()
	case widget.FindPrev:
		v.FindPrev()
	case widget.FindClose:
		a.closeFind()
	}
}

// copySelection puts the selected text on the clipboard.
func (a *App) copySelection() {
	d := a.current()
	if d == nil {
		return
	}
	text := d.view.SelectedText()
	if text == "" {
		a.say(widget.MessageInfo, "Nothing is selected")
		return
	}
	a.win.SetClipboard(text)
	a.say(widget.MessageOK, fmt.Sprintf("Copied %d characters", len([]rune(text))))
}

// shortcut runs the action of the Ctrl shortcut ev and reports whether ev is
// one. Ctrl+Q closes the other windows here; the caller closes this one, as it
// does for Ctrl+W.
func (a *App) shortcut(ev platform.KeyEvent) bool {
	switch ev.Rune {
	case 'q':
		a.s.each(a, func(b *App) { b.quitting = true })
	case 'w':
	case 'o':
		a.pick()
	case 'n':
		a.newWindow()
	case 'p':
		a.print()
	case 'f':
		a.openFind()
	case 'c':
		a.copySelection()
	case 'v':
		if a.findBar.Open {
			a.win.RequestPaste()
		}
	default:
		return false
	}
	return true
}

// newWindow opens another window, without a document.
func (a *App) newWindow() {
	if err := a.s.openWindow(nil, ""); err != nil {
		a.say(widget.MessageWarn, "Could not open a window: "+err.Error())
	}
}
