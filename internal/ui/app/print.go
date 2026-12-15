package app

import (
	"time"

	"viewrab/internal/ui/widget"
)

// printOpening is shown from asking for the print dialog until it opens, which
// takes seconds where the desktop first searches the network for printers. A
// dialog that never takes the focus leaves it up for printOpeningTime.
const (
	printOpening     = "Opening the print dialog…"
	printOpeningTime = 20 * time.Second
)

// printOpened takes down printOpening, if it is the message shown.
func (a *App) printOpened() {
	if a.message == printOpening {
		a.message = ""
		a.invalidate()
	}
}

// print hands the document to the platform's print dialog, which runs off the
// event loop, as the file dialogs do.
func (a *App) print() {
	d := a.current()
	if d == nil || a.printing {
		return
	}
	if a.opts.Print == nil {
		a.say(widget.MessageWarn, "Printing is not available here")
		return
	}
	a.printing = true
	a.sayFor(printOpeningTime, widget.MessageInfo, printOpening)
	go func() {
		err := a.opts.Print(d.path, d.password)
		a.post(func() {
			a.printing = false
			a.printOpened()
			if err != nil {
				a.say(widget.MessageBad, "Could not print "+d.name+": "+err.Error())
			}
		})
	}()
}
