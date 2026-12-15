package app

import (
	"path/filepath"

	"viewrab/internal/ui/platform"
	"viewrab/internal/ui/widget"
)

// askPassword asks for the password of the file at path, which cannot be
// opened without. The document shown stays until it is.
func (a *App) askPassword(path string) {
	a.closeFind()
	a.endPageEdit(false)
	a.locked = path
	a.password.Show(filepath.Base(path))
	a.invalidate()
}

// passwordAction carries out what the password dialog asked for.
func (a *App) passwordAction(act widget.PasswordAction) {
	switch act {
	case widget.PasswordSubmit:
		a.unlock(a.locked, []byte(a.password.Field.String()))
		a.afterChange()
	case widget.PasswordCancel:
		a.locked = ""
		a.password.Close()
	}
	a.invalidate()
}

// passwordKey applies a key press while the password dialog is open.
func (a *App) passwordKey(ev platform.KeyEvent) {
	if ev.Mods&platform.Ctrl != 0 && ev.Rune == 'v' {
		a.win.RequestPaste()
		return
	}
	a.passwordAction(a.password.HandleKey(ev))
}
