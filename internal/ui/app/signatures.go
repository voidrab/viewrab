package app

import (
	"context"
	"slices"

	"github.com/voidrab/gopdfrab"

	"viewrab/internal/trust"
	"viewrab/internal/ui/pageview"
	"viewrab/internal/ui/widget"
)

// readSignatures is Options.Signatures' default: the document's signatures,
// judged against the system's trusted roots and then the qualified
// authorities of the EU trusted lists.
func readSignatures(ctx context.Context, doc *gopdfrab.Document) ([]gopdfrab.Signature, error) {
	eu, _ := trust.EU() // embedded, so it reads; were it damaged, nil adds no roots
	return doc.Signatures(ctx, gopdfrab.SignatureOptions{ExtraRoots: eu, ExtraRootsName: trust.Name})
}

// sigCheck is the check of a document's signatures, which runs in the
// background from when it is opened.
type sigCheck struct {
	cancel context.CancelFunc
	done   chan struct{} // closed once the check no longer reads the document
}

// checkSignatures starts reading and checking the signatures of d. The result
// goes to the window that shows d once it is ready.
func (a *App) checkSignatures(d *document) {
	ctx, cancel := context.WithCancel(context.Background())
	d.sigCheck = &sigCheck{cancel: cancel, done: make(chan struct{})}
	check, read := d.sigCheck, a.opts.Signatures
	go func() {
		sigs, err := read(ctx, d.doc)
		// The document may close as soon as the check stops reading it.
		close(check.done)
		if ctx.Err() != nil {
			return
		}
		if owner := d.owner.Load(); owner != nil {
			owner.post(func() { owner.signaturesRead(d, sigs, err) })
		}
	}()
}

// stopSignatures cancels the check of d's signatures, if it runs, and waits
// until it no longer reads the document.
func (d *document) stopSignatures() {
	if c := d.sigCheck; c != nil {
		c.cancel()
		<-c.done
	}
}

// signaturesRead takes the outcome of the check of d's signatures, on the
// event loop of a. A document that has moved to another window has its
// outcome passed on there.
func (a *App) signaturesRead(d *document, sigs []gopdfrab.Signature, err error) {
	if owner := d.owner.Load(); owner != a {
		if owner != nil {
			owner.post(func() { owner.signaturesRead(d, sigs, err) })
		}
		return
	}
	d.sigs, d.sigsReady, d.sigErr = sigs, true, ""
	if err != nil {
		d.sigErr = err.Error()
	}
	// A document on its way here is not yet among the tabs: adopt marks its
	// signatures when it arrives.
	if !slices.Contains(a.docs, d) && !slices.Contains(a.pendingDocs, d) {
		return
	}
	d.view.SetSignatures(a.signatureMarks(d))
	if len(sigs) > 0 && !(a.side == sideSignatures && a.current() == d) {
		line, ok := widget.SignatureSummary(sigs)
		kind := widget.MessageOK
		if !ok {
			kind = widget.MessageBad
		}
		a.say(kind, d.name+": signed · "+line)
	}
	a.win.Invalidate()
}

// signatureMarks returns the marks of d's shown signature fields, in the
// colour of their status.
func (a *App) signatureMarks(d *document) []pageview.SignatureMark {
	var marks []pageview.SignatureMark
	for i, s := range d.sigs {
		col := widget.StatusColor(a.opts.Palette, s.Status)
		for _, w := range s.Widgets {
			if !widget.SignatureShown(w) {
				continue
			}
			marks = append(marks, pageview.SignatureMark{ID: i, Page: w.Page, Box: w.Box, Color: col})
		}
	}
	return marks
}

// worstStatus returns the worst status of sigs, which must not be empty.
func worstStatus(sigs []gopdfrab.Signature) gopdfrab.SignatureStatus {
	worst := gopdfrab.SignatureValid
	for _, s := range sigs {
		worst = max(worst, s.Status)
	}
	return worst
}

// openSignature shows the details of signature i of d.
func (a *App) openSignature(d *document, i int) {
	if i < 0 || i >= len(d.sigs) {
		return
	}
	a.menu.Close()
	a.certs.Now = a.opts.Now()
	a.certs.Show(d.sigs[i])
	a.win.Invalidate()
}

// sigPanelAction carries out what the signature panel asked for.
func (a *App) sigPanelAction(act widget.SignaturePanelAction) {
	d := a.current()
	switch act.Kind {
	case widget.SignaturePanelClose:
		a.setSide(sideNone)
	case widget.SignaturePanelOpen:
		if d != nil {
			a.openSignature(d, act.Index)
		}
	case widget.SignaturePanelShow:
		if d != nil {
			d.view.RevealSignature(act.Index)
		}
	}
}

// sigChrome brings the signature panel and the toolbar's Signatures control
// in line with the document d, the active one or nil. The control shows only
// for a document found to be signed, with a dot in the colour of its worst
// signature.
func (a *App) sigChrome(d *document) {
	p, tb := a.sigPanel, a.toolbar
	if d != a.sigPanelDoc {
		a.sigPanelDoc = d
		p.ScrollToTop()
	}
	p.Name, p.Checking, p.Error, p.Signatures = "", false, "", nil
	if d != nil {
		p.Name, p.Checking, p.Error, p.Signatures = d.name, !d.sigsReady, d.sigErr, d.sigs
	}
	signed := d != nil && len(d.sigs) > 0
	tb.Hidden[widget.ButtonSignatures] = !signed
	tb.On[widget.ButtonSignatures] = a.side == sideSignatures
	if signed {
		tb.Badges[widget.ButtonSignatures] = widget.StatusColor(a.opts.Palette, worstStatus(d.sigs))
	} else {
		delete(tb.Badges, widget.ButtonSignatures)
	}
}
