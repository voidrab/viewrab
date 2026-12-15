package widget

import (
	"image"
	"image/color"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/theme"
)

// Password dialog geometry, in pixels.
const (
	pwWidth  = 380 // the card, at most
	pwNarrow = 240 // the card, at least
	pwMargin = 16  // around the card
	pwPad    = 24  // inside it
	pwField  = 38  // the field's height
	pwButton = 36  // the buttons' height
	pwGap    = 14
)

// PasswordAction is what the password dialog asks for.
type PasswordAction int

// Password dialog actions.
const (
	PasswordNone   PasswordAction = iota
	PasswordSubmit                // try the password in Field
	PasswordCancel                // leave the file closed
)

// The dialog's buttons, as hover and press name them.
const (
	pwNothing = iota
	pwCancelButton
	pwOpenButton
)

// PasswordDialog asks for the password of a protected file. While it is open
// it is drawn over everything else and takes every pointer and key event. Its
// coordinates are the window's.
type PasswordDialog struct {
	Palette theme.Palette
	Faces   Faces
	// Open is set while the dialog shows.
	Open bool
	// Name is the file's name, and Wrong is set once a password did not
	// open it.
	Name  string
	Wrong bool
	// Field is the password typed, shown as dots.
	Field Field

	hover, press int
}

// NewPasswordDialog returns a closed dialog drawing its text with faces.
func NewPasswordDialog(palette theme.Palette, faces Faces) *PasswordDialog {
	return &PasswordDialog{Palette: palette, Faces: faces, Field: Field{Mask: '•'}}
}

// Show opens the dialog, with nothing typed, for the file called name.
func (d *PasswordDialog) Show(name string) {
	d.Close()
	d.Open, d.Name = true, name
}

// Close closes the dialog and forgets what was typed.
func (d *PasswordDialog) Close() {
	clear(d.Field.Text)
	d.Field.SetText("")
	d.Open, d.Name, d.Wrong, d.hover, d.press = false, "", false, pwNothing, pwNothing
}

// Reject marks the password typed as wrong, and selects it so that typing
// replaces it.
func (d *PasswordDialog) Reject() {
	d.Wrong = true
	d.Field.SelectAll()
}

// pwLayout is where the parts of the dialog lie.
type pwLayout struct {
	card, title, note, field, cancel, open image.Rectangle
}

// layout places the dialog in the middle of window.
func (d *PasswordDialog) layout(window image.Rectangle) pwLayout {
	w := max(min(pwWidth, window.Dx()-2*pwMargin), pwNarrow)
	title, note := d.Faces.Title.Height(), d.Faces.Small.Height()
	h := pwPad + title + 6 + note + pwGap + pwField + pwGap + pwButton + pwPad
	x := window.Min.X + (window.Dx()-w)/2
	y := window.Min.Y + max((window.Dy()-h)/2, 0)
	var l pwLayout
	l.card = image.Rect(x, y, x+w, y+h)
	x0, x1 := x+pwPad, x+w-pwPad
	y += pwPad
	l.title = image.Rect(x0, y, x1, y+title)
	y += title + 6
	l.note = image.Rect(x0, y, x1, y+note)
	y += note + pwGap
	l.field = image.Rect(x0, y, x1, y+pwField)
	y += pwField + pwGap
	mid := (x0 + x1) / 2
	l.cancel = image.Rect(x0, y, mid-4, y+pwButton)
	l.open = image.Rect(mid+4, y, x1, y+pwButton)
	return l
}

// OpenRect and CancelRect return where the dialog's buttons are in window.
func (d *PasswordDialog) OpenRect(window image.Rectangle) image.Rectangle {
	return d.layout(window).open
}
func (d *PasswordDialog) CancelRect(window image.Rectangle) image.Rectangle {
	return d.layout(window).cancel
}

// Draw paints the dialog over window if it is open.
func (d *PasswordDialog) Draw(c *paint.Canvas, window image.Rectangle) {
	if !d.Open {
		return
	}
	p, f, l := d.Palette, d.Faces, d.layout(window)
	c.Fill(window, aboutScrim)
	Sheet(c, l.card, CardRadius, p)
	f.Title.Draw(c, l.title.Min.X, l.title.Min.Y, f.Title.Fit("Password required", l.title.Dx()), p.Text)
	note, col, ring := d.Name, p.Muted, p.Accent
	if d.Wrong {
		note, col, ring = "That password does not open the file.", p.Bad, p.Bad
	}
	f.Small.Draw(c, l.note.Min.X, l.note.Min.Y, f.Small.Fit(note, l.note.Dx()), col)

	c.FillRound(l.field, theme.Radius, p.Chip)
	c.StrokeRound(l.field, theme.Radius, 1, ring)
	d.Field.Draw(c, l.field.Inset(8), f.Text, p, p.Text, true)

	button := func(r image.Rectangle, id int, label string, fill, fg color.NRGBA) {
		c.FillRound(r, r.Dy()/2, fill)
		if d.hover == id {
			c.FillRound(r, r.Dy()/2, p.Hover)
		}
		f.Text.Draw(c, r.Min.X+(r.Dx()-f.Text.Width(label))/2, r.Min.Y+(r.Dy()-f.Text.Height())/2, label, fg)
	}
	button(l.cancel, pwCancelButton, "Cancel", p.Chip, p.Text)
	button(l.open, pwOpenButton, "Open", p.Accent, p.OnAccent)
}

// hit returns the button at p.
func (l pwLayout) hit(p image.Point) int {
	switch {
	case p.In(l.cancel):
		return pwCancelButton
	case p.In(l.open):
		return pwOpenButton
	}
	return pwNothing
}

// HandlePointer applies ev to the dialog, which is laid out in window. While
// it is open it takes every event, which the second result reports. A press
// outside the card changes nothing, so that a password half typed is not lost
// to it.
func (d *PasswordDialog) HandlePointer(ev platform.PointerEvent, window image.Rectangle) (PasswordAction, bool) {
	if !d.Open {
		return PasswordNone, false
	}
	l := d.layout(window)
	p := image.Pt(int(ev.X), int(ev.Y))
	at := l.hit(p)
	switch ev.Kind {
	case platform.Leave:
		d.hover = pwNothing
	case platform.Press:
		d.press = at
		if p.In(l.field) {
			d.Field.CaretAt(d.Faces.Text, l.field.Inset(8), p.X)
		}
	case platform.Release:
		pressed := d.press
		d.press = pwNothing
		if ev.Button != platform.Left || pressed != at {
			break
		}
		switch at {
		case pwCancelButton:
			return PasswordCancel, true
		case pwOpenButton:
			return PasswordSubmit, true
		}
	default:
		d.hover = at
	}
	return PasswordNone, true
}

// HandleKey applies a key press while the dialog is open: Enter submits,
// Escape cancels, and the field takes the rest.
func (d *PasswordDialog) HandleKey(ev platform.KeyEvent) PasswordAction {
	if !ev.Down {
		return PasswordNone
	}
	switch ev.Key {
	case platform.KeyEnter:
		return PasswordSubmit
	case platform.KeyEscape:
		return PasswordCancel
	}
	if d.Field.Key(ev) {
		d.Wrong = false
	}
	return PasswordNone
}

// Paste puts text, from the clipboard, into the field.
func (d *PasswordDialog) Paste(text string) {
	if d.Field.Insert(text) {
		d.Wrong = false
	}
}
