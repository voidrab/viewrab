package app

import (
	"fmt"
	"os"
	"time"

	"viewrab/internal/ui/widget"
)

// watchTime is how often the file of the document shown is looked at. A
// change shows once the file has stayed the same for as long, so that a file
// being written is not read half done.
const watchTime = 500 * time.Millisecond

// FileStamp returns what changes when the file at path changes: its time of
// change and its size. It is the Stamp of files in the file system.
func FileStamp(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size()), nil
}

// watch looks at d's file, until d closes, and reloads it when it changes.
// It does nothing unless Options.Stamp is set.
func (a *App) watch(d *document) {
	stamp := a.opts.Stamp
	if stamp == nil {
		return
	}
	d.unwatch = make(chan struct{})
	last, _ := stamp(d.path)
	pending := ""
	// tick runs on a timer's goroutine; each sets the next, so they run one
	// at a time.
	var tick func()
	tick = func() {
		select {
		case <-d.unwatch:
			return
		default:
		}
		switch s, err := stamp(d.path); {
		case err != nil, s == last:
			// A file being replaced may be missing for a moment.
			pending = ""
		case s != pending:
			pending = s // it is still changing, maybe
		default:
			last, pending = s, ""
			a.post(func() { a.reload(d) })
		}
		a.opts.AfterFunc(watchTime, tick)
	}
	a.opts.AfterFunc(watchTime, tick)
}

// reload opens d's file again, if d is still shown, and shows it in d's
// place at the same place, keeping a search going. A file that cannot be
// opened is reported in a message, and d stays.
func (a *App) reload(d *document) {
	if a.doc != d {
		return
	}
	nd, err := a.load(d.path, d.password)
	if err != nil {
		a.say(widget.MessageBad, fmt.Sprintf("Could not reload %s: %v", d.name, err))
		return
	}
	nd.view.GoToPlace(d.view.Place())
	nd.result = nil // a check was of what the file was
	a.endPageEdit(false)
	query := ""
	if a.findBar.Open && a.findDoc == d {
		query = string(a.findBar.Text)
		a.findDoc = nd
	}
	a.drop(d)
	a.doc = nd
	if query != "" {
		nd.view.Find(query)
	}
	a.afterChange()
}
