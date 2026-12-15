package widget

import (
	"image"
	"testing"

	"viewrab/internal/ui/paint"
	"viewrab/internal/ui/platform"
)

func newPassword(t *testing.T) *PasswordDialog {
	t.Helper()
	d := NewPasswordDialog(palette, newFaces(t))
	d.Show("secret.pdf")
	return d
}

func TestPasswordDialogKeys(t *testing.T) {
	d := newPassword(t)
	for _, r := range "ab" {
		if act := d.HandleKey(platform.KeyEvent{Rune: r, Down: true}); act != PasswordNone {
			t.Errorf("typing %q = %v", r, act)
		}
	}
	d.Paste("cd")
	if got := d.Field.String(); got != "abcd" {
		t.Errorf("typed %q", got)
	}
	if act := d.HandleKey(platform.KeyEvent{Key: platform.KeyEnter, Down: true}); act != PasswordSubmit {
		t.Errorf("Enter = %v", act)
	}
	if act := d.HandleKey(platform.KeyEvent{Key: platform.KeyEscape, Down: true}); act != PasswordCancel {
		t.Errorf("Escape = %v", act)
	}
	// Releasing Enter, as after pressing it in a file dialog, submits nothing.
	for _, k := range []platform.Key{platform.KeyEnter, platform.KeyEscape} {
		if act := d.HandleKey(platform.KeyEvent{Key: k}); act != PasswordNone {
			t.Errorf("releasing %v = %v", k, act)
		}
	}
	// A wrong password is replaced by typing, which takes back the complaint.
	d.Reject()
	if !d.Wrong || !d.Field.All {
		t.Error("the rejected password is not selected")
	}
	d.HandleKey(platform.KeyEvent{Rune: 'x', Down: true})
	if d.Wrong || d.Field.String() != "x" {
		t.Errorf("after typing again: wrong %v, %q", d.Wrong, d.Field.String())
	}
	d.Reject()
	if d.Paste(""); !d.Wrong {
		t.Error("pasting nothing took back the complaint")
	}
	if d.Paste("y"); d.Wrong {
		t.Error("pasting did not take back the complaint")
	}
	// Closing forgets what was typed, in memory too.
	typed := d.Field.Text
	d.Close()
	if d.Open || d.Field.String() != "" || typed[0] != 0 {
		t.Errorf("closed: open %v, %q, %q", d.Open, d.Field.String(), string(typed))
	}
}

func TestPasswordDialogPointer(t *testing.T) {
	d := newPassword(t)
	w := image.Rect(0, 0, 900, 600)
	click := func(r image.Rectangle, b platform.Button) PasswordAction {
		x, y := mid(r)
		d.HandlePointer(ptr(platform.Move, platform.None, x, y), w)
		d.HandlePointer(ptr(platform.Press, b, x, y), w)
		act, taken := d.HandlePointer(ptr(platform.Release, b, x, y), w)
		if !taken {
			t.Error("an event passed through the dialog")
		}
		return act
	}
	if act := click(d.OpenRect(w), platform.Left); act != PasswordSubmit {
		t.Errorf("Open = %v", act)
	}
	if act := click(d.CancelRect(w), platform.Left); act != PasswordCancel {
		t.Errorf("Cancel = %v", act)
	}
	if act := click(d.OpenRect(w), platform.Right); act != PasswordNone {
		t.Errorf("a right click = %v", act)
	}
	if act := click(image.Rect(0, 0, 4, 4), platform.Left); act != PasswordNone || !d.Open {
		t.Errorf("a click outside = %v, open %v", act, d.Open)
	}
	// Pressing one button and releasing on the other does nothing.
	x, y := mid(d.OpenRect(w))
	d.HandlePointer(ptr(platform.Press, platform.Left, x, y), w)
	x, y = mid(d.CancelRect(w))
	if act, _ := d.HandlePointer(ptr(platform.Release, platform.Left, x, y), w); act != PasswordNone {
		t.Errorf("a drag between the buttons = %v", act)
	}
	// A click in the field puts the caret there.
	d.Field.SetText("abcdef")
	f := d.layout(w).field
	d.HandlePointer(ptr(platform.Press, platform.Left, f.Min.X+9, f.Min.Y+9), w)
	if d.Field.Cursor != 0 {
		t.Errorf("caret at %d", d.Field.Cursor)
	}
	d.HandlePointer(ptr(platform.Move, platform.None, x, y), w)
	d.HandlePointer(ptr(platform.Leave, platform.None, 0, 0), w)
	if d.hover != pwNothing {
		t.Error("hovered after the pointer left")
	}
	d.Close()
	if _, taken := d.HandlePointer(ptr(platform.Move, platform.None, x, y), w); taken {
		t.Error("a closed dialog took an event")
	}
}

func TestPasswordDialogDrawing(t *testing.T) {
	d := newPassword(t)
	w := image.Rect(0, 0, 900, 600)
	shot := func() *paint.Canvas {
		c := paint.New(900, 600)
		d.Draw(c, w)
		return c
	}
	l := d.layout(w)
	// What is typed is drawn as dots: the same for any text as long.
	d.Field.SetText("abc")
	first := shot()
	d.Field.SetText("WWW")
	if second := shot(); !sameIn(first, second, l.field) {
		t.Error("the password shows")
	}
	d.Wrong = true
	if !sameIn(first, first, l.note) || sameIn(first, shot(), l.note) {
		t.Error("a wrong password changes nothing")
	}
	plain := shot()
	d.hover = pwOpenButton
	if sameIn(plain, shot(), l.open) {
		t.Error("the hovered button looks the same")
	}
	// A tiny window keeps the card's top-left corner.
	if c := d.layout(image.Rect(0, 0, 100, 50)).card; c.Dx() != pwNarrow || c.Min.Y != 0 {
		t.Errorf("in a tiny window the card is at %v", c)
	}
	d.Close()
	if !anyInk(shot(), w).Empty() {
		t.Error("a closed dialog draws")
	}
}
