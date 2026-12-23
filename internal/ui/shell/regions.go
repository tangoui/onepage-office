package shell

import (
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type shellDocument struct {
	shell *Shell
	doc   *workspace.Doc
}

// Compatibility changes (content, selection, commands, theme and tabs) still
// publish the window revision. Viewport-only changes use the view's signal.
func drawRibbonRegion(c *ui.Context, p shellDocument) {
	widget.Observe(c)
	formSignal(&p.shell.ribbonRevision).Get(c)
	if x, ok := p.doc.Payload.(*xlsDocument); ok {
		formSignal(&x.selectionRevision).Get(c)
	}
	if v, ok := p.doc.Payload.(*pptDocument); ok {
		formSignal(&v.selectionRevision).Get(c)
	}
	if v, ok := p.doc.Payload.(*wordDocument); ok {
		formSignal(&v.selectionRevision).Get(c)
	}
	p.shell.measureDraw("ribbon", func() { p.shell.drawRibbon(c, p.doc) })
}

func drawDocumentRegion(c *ui.Context, p shellDocument) {
	widget.Observe(c)
	p.doc.ObserveZoom(c)
	p.shell.measureDraw("document", func() { p.shell.drawDocument(c, p.doc) })
}

func drawStatusRegion(c *ui.Context, p shellDocument) {
	widget.Observe(c)
	p.shell.measureDraw("status", func() { p.shell.drawStatus(c, p.doc) })
}

func drawPDFTabs(c *ui.Context, p shellDocument) {
	widget.Observe(c)
	p.shell.measureDraw("tabs", func() { p.shell.drawTabs(c) })
}

func (s *Shell) resetRibbonTabs() {
	s.ribbonKeys.tabs = s.ribbonKeys.tabs[:0]
	s.ribbonKeys.tabNames = s.ribbonKeys.tabNames[:0]
}

func drawPDFMenu(c *ui.Context, p shellDocument) {
	widget.Observe(c)
	p.shell.resetRibbonTabs()
	p.shell.measureDraw("menubar", func() { p.shell.drawMenuBar(c, p.doc) })
}
