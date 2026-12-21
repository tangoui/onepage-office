package shell

import (
	"strconv"
	"strings"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
)

func RegisterCommands(reg *command.Registry, s *Shell) {
	s.commandLocale = i18n.Locale()
	add := func(c command.Command) {
		if _, exists := reg.Lookup(c.ID); !exists {
			if run := c.Run; run != nil {
				c.Run = func(arg string) {
					run(arg)
					s.changed()
				}
			}
			reg.Register(c)
		}
	}
	add(command.Command{ID: "save", Label: i18n.T("shell.commands.save"), Shortcut: "⌘S", Enabled: s.canSaveDocument, Run: func(string) { s.saveActiveDocument(false) }})
	add(command.Command{ID: "saveas", Label: i18n.T("shell.commands.saveAs"), Shortcut: "⌘⇧S", Enabled: s.canSaveAsDocument, Run: func(string) { s.saveActiveDocument(true) }})
	add(command.Command{ID: "print", Label: i18n.T("shell.commands.print"), Shortcut: "⌘P", Enabled: s.canSaveAsDocument, Run: func(string) { s.printActiveDocument() }})
	add(command.Command{ID: "undo", Label: i18n.T("shell.commands.undo"), Shortcut: "⌘Z", Enabled: func() bool { return s.canTravelDocument(false) }, Run: func(string) { s.travelDocument(false) }})
	add(command.Command{ID: "redo", Label: i18n.T("shell.commands.redo"), Shortcut: "⌘⇧Z", Enabled: func() bool { return s.canTravelDocument(true) }, Run: func(string) { s.travelDocument(true) }})
	s.registerAICommands(add)
	add(command.Command{ID: "conv", Label: i18n.T("home.pdfToWord"), Run: func(string) { s.choosePDFForWord() }})
	add(command.Command{ID: "share", Label: i18n.T("shell.commands.share"), Enabled: s.canShare, Run: func(string) { s.shareActive() }})
	add(command.Command{ID: "open", Label: i18n.T("shell.commands.open"), Shortcut: "⌘O", Run: func(string) { s.chooseFiles(kind.Home) }})
	add(command.Command{ID: "settings", Label: i18n.T("shell.commands.settings"), Shortcut: "⌘,", Keywords: i18n.T("shell.commands.preferencesAppearance"), Run: func(string) { s.openSettings(0) }})
	add(command.Command{ID: "checkupdate", Label: i18n.T("about.checkForUpdates"), Keywords: "update upgrade", Run: func(string) {
		s.openSettings(aboutSettingsTab)
		s.checkForUpdates(true)
	}})
	add(command.Command{ID: "close", Label: i18n.T("shell.commands.close"), Shortcut: "⌘W", Run: func(string) { s.close(s.ws.Active().ID) }})
	add(command.Command{ID: "new", Label: i18n.T("shell.commands.wordDocument"), Shortcut: "⌘N", Keywords: i18n.T("shell.commands.new"), Run: func(string) { s.ws.New(kind.DOC) }})
	add(command.Command{ID: "palette", Label: i18n.T("shell.commands.findACommand"), Shortcut: "⌘K", Run: func(string) { s.openPalette() }})
	add(command.Command{ID: "theme", Label: i18n.T("shell.commands.toggleDarkMode"), Keywords: i18n.T("shell.commands.darkThemeAppearance"), Run: func(string) { s.toggleTheme() }})
	add(command.Command{ID: "pd:dual", Label: i18n.T("ribbon.toolbar.twoPages"), Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		view := s.activePDF()
		view.Dual = !view.Dual
	}, Checked: func() bool { return s.activePDF() != nil && s.activePDF().Dual }})
	add(command.Command{ID: "pd:read", Label: i18n.T("ribbon.toolbar.readMode"), Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		s.activePDF().Reading = true
	}})
	add(command.Command{ID: "find", Label: i18n.T("ribbon.toolbar.find"), Shortcut: "⌘F", Enabled: func() bool { return s.activePDF() != nil || s.wordReady() }, Run: func(string) {
		if s.wordReady() {
			s.wordReviewCommand("fr:find")
			return
		}
		view := s.activePDF()
		view.FindOpen, view.findFocus = true, true
	}})
	add(command.Command{ID: "pd:export", Label: i18n.T("ribbon.toolbar.exportComments"), Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		view := s.activePDF()
		s.loadPDFAnnots(view)
		view.exportOpen = true
	}})
	add(command.Command{ID: "zoomto", Label: i18n.T("ribbon.toolbar.zoom"), Run: func(arg string) {
		d := s.ws.Active()
		v, err := strconv.Atoi(arg)
		if arg == "fitw" {
			v, err = s.fitWidth(d), nil
		}
		if err == nil {
			s.ws.SetZoom(d.ID, v)
		}
	}})
	add(command.Command{ID: "sign", Label: i18n.T("ribbon.toolbar.signature"), Enabled: func() bool { return s.activePDF() == nil || s.pdfEditable() }, Run: func(string) { s.openPDFSignature() }})
	add(command.Command{ID: "stamp", Label: i18n.T("ribbon.toolbar.stamp"), Enabled: s.pdfEditable, Run: func(string) { s.armPDFStamp(s.activePDF(), pdfStamps()[0]) }})
	s.registerMacros(add)
	s.registerPDFTools(add)
	s.registerPDFPages(add)
	s.registerPDFToolPages(add)
	s.registerBatch(add)
	s.registerCapture(add)
	s.registerPlugins(add)
	canEditOffice := func() bool { return s.wordReady() || s.xlsReady() }
	add(command.Command{
		ID: "brush", Label: i18n.T("ribbon.toolbar.formatPainter"), Enabled: func() bool {
			return canEditOffice() || s.activePPT() != nil
		},
		Checked: func() bool {
			if v := s.activePPT(); v != nil {
				return v.brush != nil
			}
			if s.xlsReady() {
				return s.activeXLS().commandChecked("brush")
			}
			return s.wordChecked("brush")
		},
		Run: func(arg string) {
			if v := s.activePPT(); v != nil {
				v.armPPTPainter()
			} else if s.xlsReady() {
				s.activeXLS().armPainter()
			} else {
				s.wordFormatCommand("brush", arg)
			}
		},
	})
	add(command.Command{
		ID: "fr:find", Label: i18n.T("ribbon.toolbar.findAndReplace"), Enabled: canEditOffice,
		Run: func(string) {
			if s.xlsReady() {
				s.activeXLS().openFind(i18n.T("ribbon.toolbar.find"))
			} else {
				s.wordReviewCommand("fr:find")
			}
		},
	})
	s.registerWordFormat(add)
	s.registerWordInsert(add)
	s.registerWordReview(add)
	s.registerWordViews(add)
	s.registerWordParity(add)
	s.registerXLSCommands(add)
	s.registerOfficeProofing(add)
	s.registerPPTCommands(add)
	s.registerDiagramCommands(add)
	for _, flag := range []struct{ id, label string }{
		{"pdfSide", i18n.T("ribbon.toolbar.sidebar")}, {"pdfRight", i18n.T("ribbon.toolbar.propertiesBar")}, {"docSide", i18n.T("ribbon.toolbar.navigationPane")}, {"docCmt", i18n.T("ribbon.toolbar.comment")}, {"ruler", i18n.T("ribbon.toolbar.ruler")},
		{"docGrid", i18n.T("ribbon.toolbar.gridlines")},
	} {
		add(command.Command{
			ID: "flag:" + flag.id, Label: flag.label,
			Run:     func(string) { s.flags[flag.id] = !s.flags[flag.id] },
			Checked: func() bool { return s.flags[flag.id] },
		})
	}
	for _, k := range []kind.Kind{kind.PDF, kind.XLS, kind.DOC, kind.PPT} {
		var visit func([]ribbon.Item)
		visit = func(items []ribbon.Item) {
			for _, it := range items {
				if it.Action != "" {
					add(command.Command{ID: it.Action, Label: it.Label, Stage: actionStage(k, it.Action), Shortcut: prototypeTips()[it.Label][0]})
				}
				for _, gallery := range it.Gallery {
					add(command.Command{ID: it.Action + ":" + gallery.Value, Label: gallery.Label, Stage: stageForKind(k)})
				}
				visit(it.Children)
			}
		}
		for _, tab := range ribbon.For(k) {
			visit(tab.Items)
		}
		for _, name := range []string{"ribbon.tab.drawingTools", "ribbon.tab.textTools", "ribbon.tab.pictureTools", "ribbon.tab.tableTools"} {
			visit(ribbon.Contextual(k, name))
		}
		for _, action := range ribbon.Actions(k) {
			add(command.Command{ID: action, Stage: actionStage(k, action)})
		}
	}
}

func stageForKind(k kind.Kind) string {
	switch k {
	case kind.XLS:
		return "M2"
	case kind.DOC:
		return "M3"
	case kind.PPT:
		return "M4"
	}
	return "M1"
}

func actionStage(k kind.Kind, action string) string {
	switch {
	case strings.HasPrefix(action, "tools:ocr"), strings.HasPrefix(action, "pd:conv"),
		strings.HasPrefix(action, "pd:hf"), action == "pd:priv", action == "pd:verify",
		action == "pd:et", action == "pd:redact":
		return "M5"
	case action == "brush":
		return "M3"
	}
	return stageForKind(k)
}
