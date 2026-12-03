package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"viewrab/internal/pdfa"
	"viewrab/internal/ui/widget"
)

// panelScrollSpeed multiplies wheel distances over the PDF/A panel, as the page
// view's scroll speed does over the pages.
const panelScrollSpeed = 5

// job is the PDF/A check running: one at a time, for one document.
type job struct {
	doc    *document
	cancel context.CancelFunc
	// auto marks the check run on opening the document, whose outcome the
	// PDF/A control shows without a message.
	auto bool
}

// ownsJob reports whether the job running is d's.
func (a *App) ownsJob(d *document) bool { return a.job != nil && a.job.doc == d }

// sidePanel names the card shown at the right, over the pages, of which
// there is at most one.
type sidePanel int

const (
	sideNone sidePanel = iota
	sidePDFA
	sideSignatures
)

// setSide shows card p, or none.
func (a *App) setSide(p sidePanel) {
	a.side = p
	a.afterChange()
}

// toggleSide shows card p, or hides it if it shows.
func (a *App) toggleSide(p sidePanel) {
	if a.side == p {
		p = sideNone
	}
	a.setSide(p)
}

// panelMeta is the line of facts the panel shows about d.
func panelMeta(d *document) string {
	pages := "1 page"
	if n := d.view.Pages(); n != 1 {
		pages = fmt.Sprintf("%d pages", n)
	}
	facts := []string{pages, humanSize(d.bytes)}
	if d.version != "" {
		facts = append(facts, "PDF "+d.version)
	}
	if d.claimed != "" {
		facts = append(facts, "claims "+d.claimed)
	}
	return strings.Join(facts, " · ")
}

// panelAction carries out what the panel asked for.
func (a *App) panelAction(act widget.PanelAction) {
	switch act.Kind {
	case widget.PanelClose:
		a.setSide(sideNone)
	case widget.PanelVerify:
		a.verify()
	case widget.PanelConvert:
		a.convert()
	case widget.PanelCancel:
		if a.job != nil {
			a.job.cancel()
		}
	case widget.PanelPage:
		if d := a.current(); d != nil {
			d.view.GoToPage(act.Page - 1)
		}
	case widget.PanelOpen:
		a.openConverted(act.Path)
	case widget.PanelProfile:
		if a.job == nil && act.Profile >= 0 && act.Profile < len(a.profiles) {
			a.panel.Profile = act.Profile
		}
	}
}

// profile returns the profile chosen in the panel.
func (a *App) profile() pdfa.Profile { return a.profiles[a.panel.Profile] }

// begin starts a job on the document, showing busy in its panel, and
// returns the job's context. It returns nil when there is no document or a job
// is already running.
func (a *App) begin(busy string) (*document, context.Context) {
	d := a.current()
	if d == nil || a.job != nil {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.job = &job{doc: d, cancel: cancel}
	d.result = &widget.PanelResult{Busy: busy}
	a.panel.ScrollToTop()
	a.invalidate()
	return d, ctx
}

// finish ends the job on d with its outcome: res, or err if it failed, unless d
// has been closed. A message tells of it when the panel is
// not showing d.
func (a *App) finish(d *document, res *widget.PanelResult, err error, summary string) {
	if !a.ownsJob(d) {
		return // d was dropped, and its job with it
	}
	// A job belongs to the document shown: replacing it drops the job.
	auto := a.job.auto
	a.job.cancel()
	a.job = nil
	if err != nil {
		res = &widget.PanelResult{Error: err.Error()}
		summary = err.Error()
	}
	d.result = res
	if a.side != sidePDFA && !auto {
		kind := widget.MessageOK
		if err != nil || !resultValid(res) {
			kind = widget.MessageBad
		}
		a.say(kind, d.name+": "+summary)
	}
}

// resultValid reports whether a finished result found the document conformant.
func resultValid(res *widget.PanelResult) bool {
	if res.Conversion != nil {
		return res.Conversion.Report.Valid
	}
	return res.Report.Valid
}

// autoProfile is the profile a document is checked against when it is
// opened.
const autoProfile = "pdfa1b"

// autoVerify checks the document just opened against autoProfile, which it
// chooses in the card, so that the PDF/A control shows the outcome without
// being asked.
func (a *App) autoVerify() {
	i := slices.IndexFunc(a.profiles, func(p pdfa.Profile) bool { return p.Name == autoProfile })
	if a.opts.NoCheckOnOpen || i < 0 || a.job != nil {
		return
	}
	a.panel.Profile = i
	a.verify()
	if a.job != nil {
		a.job.auto = true
	}
}

// verify checks the document against the chosen profile in the
// background.
func (a *App) verify() {
	prof := a.profile()
	d, ctx := a.begin("Checking against " + prof.Label + "…")
	if d == nil {
		return
	}
	go func() {
		report, err := a.opts.Verify(ctx, d.path, prof.Name)
		a.inbox <- func() {
			summary := prof.Label + ": no issues found"
			if !report.Valid {
				summary = fmt.Sprintf("%s: %d issues in %d checks", prof.Label, report.Total, len(report.Issues))
			}
			a.finish(d, &widget.PanelResult{Label: prof.Label, Report: &report}, err, summary)
		}
	}()
}

// convert asks where to save a conformant copy of the document, then
// converts it there in the background. Choosing nowhere leaves the result the
// panel showed before.
func (a *App) convert() {
	prof := a.profile()
	prev := a.current()
	if prev == nil {
		return
	}
	before := prev.result
	d, ctx := a.begin("Choose where to save the converted copy…")
	if d == nil {
		return
	}
	suggested := pdfa.DefaultOutputPath(d.path, prof.Name)
	go func() {
		out, err := suggested, error(nil)
		if a.opts.SaveFile != nil {
			out, err = a.opts.SaveFile(suggested)
		}
		switch {
		case err != nil:
		case ctx.Err() != nil:
			err = &pdfa.Error{Msg: "Cancelled.", Err: ctx.Err()}
		case out == "":
			a.inbox <- func() {
				if !a.ownsJob(d) {
					return
				}
				a.job.cancel()
				a.job = nil
				if a.doc == d {
					d.result = before
				}
			}
			return
		default:
			a.inbox <- func() {
				if a.doc == d {
					d.result = &widget.PanelResult{Busy: "Converting to " + prof.Label + "…"}
				}
			}
			var cr pdfa.ConvertReport
			cr, err = a.opts.Convert(ctx, d.path, out, prof.Name)
			a.inbox <- func() {
				summary := "saved as " + filepath.Base(cr.Output)
				a.finish(d, &widget.PanelResult{Label: prof.Label, Conversion: &cr}, err, summary)
			}
			return
		}
		a.inbox <- func() { a.finish(d, nil, err, "") }
	}()
}

// openConverted opens the converted copy at path in a window of its own. A
// copy converted in place, or one where the platform has a single window,
// takes the place of the window's document instead.
func (a *App) openConverted(path string) {
	if a.doc == nil || a.doc.path != path {
		err := a.s.openWindow([]string{path}, "")
		if err == nil {
			return
		}
		if !errors.Is(err, errNoWindows) {
			a.say(widget.MessageBad, fmt.Sprintf("Could not open %s: %v", filepath.Base(path), err))
			return
		}
	}
	a.Open(path)
}
