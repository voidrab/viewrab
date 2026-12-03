// Package widget holds the viewer's interface elements. Widgets lay
// themselves out in their own coordinates, draw at an offset, and return what
// the user asked for instead of changing the application.
package widget

import "image"

// ActionKind says what the user did to the Toolbar.
type ActionKind int

// Toolbar actions.
const (
	ActionNone       ActionKind = iota
	ActionButton                // the toolbar button at Index was clicked
	ActionTitlePress            // the left button went down on the title bar at At
	ActionMove                  // the title bar is being dragged: move the window
	ActionMenu                  // the title bar was right-clicked at At
)

// dragSlop is how far, in pixels, the pointer moves with a button held before
// the press counts as a drag.
const dragSlop = 4

// Action is the result of an event handled by a widget.
type Action struct {
	Kind  ActionKind
	Index int
	At    image.Point // where the pointer was, in the widget's coordinates
}
