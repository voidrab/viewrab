// Package theme defines the colours and sizes the viewer's interface is drawn
// with, in a light and a dark palette.
//
// The interface floats over the pages: the pages fill the window, on a
// backdrop that glows towards the top, and the controls sit on translucent
// "glass" surfaces above them.
package theme

import "image/color"

// Palette is the set of colours the UI is drawn with.
type Palette struct {
	// Canvas is the backdrop behind the pages, at its edges, and Glow the
	// backdrop at its centre, a little above the middle of the window.
	Canvas, Glow color.NRGBA
	// Glass is the fill of the floating controls, which lets a hint of the
	// page through, Sheet the opaque one of the cards, whose text must read
	// over any page, and Edge the hairline around them.
	Glass, Sheet, Edge color.NRGBA
	// Border is a dividing line on glass.
	Border color.NRGBA
	Text   color.NRGBA
	Muted  color.NRGBA
	Faint  color.NRGBA
	Hover  color.NRGBA // a translucent wash over a hovered control
	Active color.NRGBA // a translucent wash over a pressed control
	// Card and CardHover fill an item in a card, such as an issue, at rest and
	// hovered; Chip and ChipHover fill a small pill, such as a page link.
	Card, CardHover, Chip, ChipHover color.NRGBA
	Accent                           color.NRGBA
	// OnAccent is text and icons drawn on the accent colour.
	OnAccent  color.NRGBA
	OK        color.NRGBA
	Bad       color.NRGBA
	Warn      color.NRGBA
	Selection color.NRGBA // translucent text selection
	Scrollbar color.NRGBA // the thumbs of the scrollbars over the pages
	// Dark is set in the dark palette.
	Dark bool
}

// Of returns the dark palette if dark is set, or else the light one.
func Of(dark bool) Palette {
	if dark {
		return Dark()
	}
	return Light()
}

// Light returns the light palette.
func Light() Palette {
	return Palette{
		Canvas: rgb(0xe6e8ee), Glow: rgb(0xf8f9fb),
		Glass: color.NRGBA{255, 255, 255, 242}, Sheet: color.NRGBA{252, 252, 253, 255}, Edge: color.NRGBA{0, 0, 0, 22},
		Border: color.NRGBA{0, 0, 0, 20},
		Text:   rgb(0x16181d), Muted: rgb(0x555c69), Faint: rgb(0x8a909c),
		Hover: color.NRGBA{0, 0, 0, 12}, Active: color.NRGBA{0, 0, 0, 24},
		Card: color.NRGBA{0, 0, 0, 9}, CardHover: color.NRGBA{0, 0, 0, 16},
		Chip: color.NRGBA{0, 0, 0, 15}, ChipHover: color.NRGBA{0, 0, 0, 32},
		Accent: rgb(0x4e8a0c), OnAccent: rgb(0xffffff),
		OK: rgb(0x18935a), Bad: rgb(0xd93848), Warn: rgb(0xb97800),
		Selection: color.NRGBA{60, 120, 230, 70}, Scrollbar: rgb(0x5f6673),
	}
}

// Dark returns the dark palette.
func Dark() Palette {
	return Palette{
		Canvas: rgb(0x0b0c10), Glow: rgb(0x1b1e29),
		Glass: color.NRGBA{22, 24, 31, 240}, Sheet: color.NRGBA{22, 24, 31, 255}, Edge: color.NRGBA{255, 255, 255, 24},
		Border: color.NRGBA{255, 255, 255, 20},
		Text:   rgb(0xeceef3), Muted: rgb(0x9aa0ae), Faint: rgb(0x666c7a),
		Hover: color.NRGBA{255, 255, 255, 18}, Active: color.NRGBA{255, 255, 255, 32},
		Card: color.NRGBA{255, 255, 255, 9}, CardHover: color.NRGBA{255, 255, 255, 18},
		Chip: color.NRGBA{255, 255, 255, 18}, ChipHover: color.NRGBA{255, 255, 255, 42},
		Accent: rgb(0xb9f26b), OnAccent: rgb(0x111111),
		OK: rgb(0x5ee0a0), Bad: rgb(0xff6f7d), Warn: rgb(0xffc46b),
		Selection: color.NRGBA{116, 173, 255, 80}, Scrollbar: rgb(0xa3a9b8), Dark: true,
	}
}

// rgb converts 0xRRGGBB to an opaque colour.
func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

// CloseHover is the red behind a hovered close-window control, in either
// palette.
var CloseHover = rgb(0xe5484d)

// Sizes, in pixels at scale 1.
const (
	FontSize      = 13.5
	SmallFontSize = 12.5
	// TitleSize is the size of a card's title, HeroSize that of the big
	// figure of a result, and MonoSize that of codes such as clause numbers.
	TitleSize = 17
	HeroSize  = 32
	MonoSize  = 11.5
	// PageGap is the space between pages and PageMargin the space around
	// them, which leaves the first page clear of the controls at the top.
	PageGap    = 36
	PageMargin = 76
	// Radius rounds the corners of buttons, fields and hover marks.
	Radius = 8
)
