package shell

import (
	"path/filepath"

	convert "onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) newMenuItems() []widget.MenuItem {
	items := []widget.MenuItem{
		{Label: i18n.T("shell.commands.wordDocument"), Icon: "text", Shortcut: "⌘N", Run: func() { s.ws.New(kind.DOC) }},
		{Label: i18n.T("ribbon.toolbar.table"), Icon: "grid", Run: func() { s.ws.New(kind.XLS) }},
		{Label: i18n.T("shell.filemenu.presentation"), Icon: "layout", Run: func() { s.ws.New(kind.PPT) }},
		{Separator: true},
		{Label: i18n.T("shell.filemenu.newFromTemplate"), Icon: "box", Run: s.openTemplates},
	}
	return append(items, s.diagramNewItems()...)
}

func (s *Shell) fileMenuItems() []widget.MenuItem {
	doc := s.ws.Active()
	save, saveAs := s.canSaveDocument(), s.canSaveAsDocument()
	pageSetup := s.filePageSetup()
	items := []widget.MenuItem{
		{Label: i18n.T("shell.commands.new"), Icon: "new", Sub: s.newMenuItems},
		{Label: i18n.T("shell.commands.open"), Icon: "open", Shortcut: "⌘O", Run: func() { s.chooseFiles(kind.Home) }},
		{Label: i18n.T("shell.filemenu.recent"), Icon: "clock", Sub: s.recentMenuItems},
		{Separator: true},
		{Label: i18n.T("shell.commands.save"), Icon: "save", Shortcut: "⌘S", Disabled: !save, Run: func() { s.saveActiveDocument(false) }},
		{Label: i18n.T("shell.commands.saveAs"), Icon: "saveas", Shortcut: "⌘⇧S", Disabled: !saveAs, Run: func() { s.saveActiveDocument(true) }},
		{Label: i18n.T("shell.filemenu.export"), Icon: "share", Disabled: !saveAs, Sub: s.fileExportItems},
		{Separator: true},
		{Label: i18n.T("ribbon.toolbar.printPreview"), Icon: "eye", Disabled: !saveAs, Run: s.printActiveDocument},
		{Label: i18n.T("shell.filemenu.print"), Icon: "print", Shortcut: "⌘P", Disabled: !saveAs, Run: s.printActiveDocument},
		{Label: i18n.T("word.view.pageSetup"), Icon: "margin", Disabled: pageSetup == nil, Run: pageSetup},
		{Separator: true},
		{Label: i18n.T("shell.filemenu.versionHistory"), Icon: "clock", Disabled: doc.Path == "" || !s.canSaveDocument(), Run: s.openHistory},
		{Label: i18n.T("shell.filemenu.encryptDocument"), Icon: "lock", Disabled: !s.canProtectActive(), Run: func() { s.openDocumentProtection(false) }},
		{Label: i18n.T("shell.properties.documentProperties"), Icon: "info", Disabled: !s.canSaveDocument(), Run: s.openDocumentProperties},
		{Separator: true},
		{Label: i18n.T("shell.commands.settings"), Icon: "gear", Shortcut: "⌘,", Run: func() { s.openSettings(0) }},
		{Label: i18n.T("capture.title"), Icon: "crop", Disabled: s.capture.source == nil, Run: s.openCapture},
		{Label: i18n.T("shell.commands.close"), Icon: "close", Shortcut: "⌘W", Run: func() { s.close(doc.ID) }},
	}
	if view := s.activePDF(); view != nil && view.fixed != nil {
		items[14].Disabled = false
		items[14].Run = func() { view.infoOpen = true }
	}
	if v := s.activeDiagram(); v != nil {
		s.diagramFileMenu(items, v)
	}
	items = s.appendMacroMenu(items)
	return items
}

func (s *Shell) filePageSetup() func() {
	switch v := s.ws.Active().Payload.(type) {
	case *wordDocument:
		if v.editor != nil {
			return func() { s.openWordPageSettings(v, 0) }
		}
	case *xlsDocument:
		if v.book != nil {
			return s.printActiveDocument
		}
	case *pptDocument:
		return func() { v.openPPTSize(true) }
	case *pdfDocument:
		return func() { s.openPDFPrint(v, nil) }
	}
	return nil
}

func (s *Shell) fileExportItems() []widget.MenuItem {
	doc := s.ws.Active()
	items := []widget.MenuItem{
		{Label: i18n.T("shell.filemenu.exportAsPdf"), Run: s.exportOfficePDF},
		{Label: i18n.T("shell.filemenu.exportAsImages"), Run: func() { s.exportOfficeImages(doc) }},
	}
	if s.aiEnabled() {
		items = append(items, widget.MenuItem{Label: i18n.T("shell.filemenu.exportAsMarkdownForAi"), Run: s.openAI})
	}
	if v := s.activePDF(); v != nil {
		if v.fixed != nil {
			return items[:1]
		}
		items[0].Run = func() { s.saveActivePDF(true) }
		items[1].Run = func() { s.openPDFConversion(v, convert.Images, false) }
		items = append(items,
			widget.MenuItem{Label: i18n.T("shell.filemenu.exportAsOfd"), Run: func() { s.exportPDFAsOFD(v) }},
			widget.MenuItem{Label: i18n.T("ribbon.toolbar.exportComments"), Run: func() { _ = s.reg.Run("pd:export") }},
		)
	}
	if v := s.activePPT(); v != nil {
		items = append(items, s.pptVideoMenu())
		if v.poster {
			items[1].Run = func() { s.exportPosterPNG(doc, v) }
		}
	}
	return items
}

func (s *Shell) recentMenuItems() []widget.MenuItem {
	recents := s.st.Recents(kind.Home)
	var items []widget.MenuItem
	for _, recent := range recents[:min(10, len(recents))] {
		items = append(items, widget.MenuItem{
			Label: filepath.Base(recent.Path), Run: func() { s.openRecent(recent.Path, recent.Missing) },
		})
	}
	if len(items) == 0 {
		items = append(items, widget.MenuItem{Label: i18n.T("shell.filemenu.noMatchingFiles"), Disabled: true})
	}
	return items
}
