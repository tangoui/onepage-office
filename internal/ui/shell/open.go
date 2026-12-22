package shell

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/clipboard"
	"github.com/tangoui/tango/sys/dialog"
	sysprint "github.com/tangoui/tango/sys/print"
	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/uihost"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) BindWindow(app *tango.App, surface *tango.Surface) {
	s.xlsSystemClipboard = true
	s.xlsReadPicture = func() ([]byte, error) { return clipboard.ReadImage(app) }
	s.xlsWritePicture = func(data []byte) error { return clipboard.WriteImage(app, data) }
	s.bindPPTWindows(app, surface)
	s.bindXLSArrangeWindows(app, surface)
	s.bindPreferenceDialogs(app, surface)
	s.bindAISettings(app, surface)
	s.openWindow = func(path string) {
		app.Post(func() { s.openFileWindow(app, path) })
	}
	s.bindWordSave(app, surface)
	s.bindDiagramOutput(app, surface)
	s.bindWordTranslation(app)
	s.bindOFDOutput(app, surface)
	s.bindPPTShow(app)
	s.bindPPTSave(app, surface)
	s.bindXLSExternalData(app, surface)
	s.bindPDFCertificatePicker(app, surface)
	s.bindPDFAnnotationTransfer(app, surface)
	s.bindPDFPageImport(app, surface)
	s.bindCapture(app)
	s.bindShare(app)
	s.bindPPTScreen(app, surface)
	surface.OnClosed(func() {
		for path, task := range s.legacy.tasks {
			task.cancel()
			delete(s.legacy.tasks, path)
		}
		for _, doc := range s.ws.Docs() {
			s.releaseXLS(doc)
			releaseVersionPreview(doc)
		}
	})
	s.xlsOutput = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{
			Parent: surface, Title: i18n.T("word.save.saveAs"), Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{
				{Name: i18n.T("shell.open.excelWorkbook"), Patterns: []string{"*.xlsx", "*.xlsm"}},
				{Name: i18n.T("legacy.filter.excel"), Patterns: []string{"*.xls"}},
				{Name: i18n.T("shell.open.csvCommaDelimited"), Patterns: []string{"*.csv"}},
				{Name: i18n.T("shell.open.opendocumentSpreadsheet"), Patterns: []string{"*.ods"}},
				{Name: "PDF", Patterns: []string{"*.pdf"}},
			},
		})
	}
	s.pdf.print = func(data []byte, copies int) error {
		return sysprint.PDF(app, data, sysprint.Options{Parent: surface, Copies: copies, Title: "OnePage Office"})
	}
	s.pdf.exportOutput = func(name, ext string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: i18n.T("ribbon.toolbar.exportComments"), Filename: name, Filters: []dialog.FileFilter{{Name: strings.ToUpper(ext[1:]), Patterns: []string{"*" + ext}}}})
	}
	s.pdf.markdownOutput = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: i18n.T("shell.ai.saveAsMd"), Filename: name, Filters: []dialog.FileFilter{{Name: "Markdown", Patterns: []string{"*.md"}}}})
	}
	s.pdf.output = func(title, name string, folder bool) (string, error) {
		opts := dialog.FileOptions{Parent: surface, Title: title, Filename: name, CanCreateDirs: true, Filters: []dialog.FileFilter{{Name: "PDF", Patterns: []string{"*.pdf"}}}}
		if !folder {
			return dialog.Save(app, opts)
		}
		opts.PickFolders = true
		opts.Filters = nil
		paths, err := dialog.Open(app, opts)
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", dialog.ErrCanceled
		}
		return paths[0], nil
	}
	s.pdf.openURL = func(url string) error { return systemshell.OpenURL(app, url) }
	s.xlsPickPictures = func(title string) ([]string, error) {
		return dialog.Open(app, dialog.FileOptions{Parent: surface, Title: title, Multiple: true,
			Filters: []dialog.FileFilter{{Name: i18n.T("ribbon.toolbar.pictures"), Patterns: []string{"*.png", "*.jpg", "*.jpeg"}}},
		})
	}
	s.pdf.pickImage = func() ([]byte, error) {
		files, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("ribbon.toolbar.addPicture"), Filters: []dialog.FileFilter{{Name: i18n.T("ribbon.toolbar.pictures"), Patterns: []string{"*.png", "*.jpg", "*.jpeg"}}}})
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, dialog.ErrCanceled
		}
		st, err := os.Stat(files[0])
		if err != nil {
			return nil, err
		}
		if st.Size() > 32<<20 {
			return nil, errors.New(i18n.T("shell.open.thePictureMustBe32MbOrSmaller"))
		}
		return os.ReadFile(files[0])
	}
	s.revealPath = func(path string) error { return systemshell.RevealPath(app, path) }
	s.opener = func(k kind.Kind) ([]string, error) {
		filters := []dialog.FileFilter{{Name: i18n.T("shell.open.supportedDocuments"), Patterns: []string{"*.pdf", "*.docx", "*.xlsx", "*.xlsm", "*.csv", "*.pptx", "*.odt", "*.ods", "*.odp", "*.doc", "*.xls", "*.ppt", "*.wps", "*.et", "*.dps", "*.rtf", "*.txt", "*.html", "*.htm", "*.ofd", "*.gflow", "*.gmind"}}}
		if k == kind.PDF {
			filters = []dialog.FileFilter{{Name: "PDF", Patterns: []string{"*.pdf"}}}
		}
		return dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("shell.protection.open"), Multiple: true, Filters: filters})
	}
}

func (s *Shell) openFileWindow(app *tango.App, path string) {
	s.openOfficeWindow(app, func(window *Shell) { window.OpenPaths([]string{path}) })
}

func (s *Shell) openOfficeWindow(app *tango.App, open func(*Shell)) {
	reg := command.New()
	window := New(reg, workspace.New(), s.st)
	window.pptWindows.group = s.pptWindows.group
	window.officePasswords = s.officePasswords
	RegisterCommands(reg, window)
	window.BindPDFCacheWorker(s.pdf.cacheWorker)
	runner, surface, err := uihost.Open(app, uihost.Options{
		Surface: tango.SurfaceOptions{
			Title: i18n.T("app.name"), Width: theme.WindowWidth, Height: theme.WindowHeight,
			MinWidth: theme.MinWindowWidth, MinHeight: theme.MinWindowHeight,
			Resizable: true, Centered: true, AcceptFiles: true,
			Appearance: tango.Appearance{TitleBar: tango.TitleBarNone},
		},
		Flavor: NewTangoTheme,
	}, window.Draw, ui.RunnerOptions{})
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	window.BindWindow(app, surface)
	window.BindRunner(runner)
	surface.OnClosed(window.ClosePDFs)
	window.notifyAfterPost(runner.Post)(func() { open(window) })
}

func (s *Shell) chooseFiles(k kind.Kind) {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(k)
	if errors.Is(err, dialog.ErrCanceled) {
		return
	}
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	s.OpenPaths(paths)
}

func (s *Shell) OpenPaths(paths []string) {
	defer s.changed()
	var unsupported []string
	for _, p := range paths {
		if s.openLegacyCandidate(p) {
			continue
		}
		k, _ := kind.FromPath(p)
		if k == kind.XLS || k == kind.DOC || k == kind.PPT {
			if absolute, err := filepath.Abs(p); err == nil && s.queueProtectedOffice(absolute) {
				continue
			}
		}
		switch k {
		case kind.Flow, kind.Mind:
			s.openDiagram(p, k)
			continue
		case kind.PDF:
			s.openPDF(p)
			continue
		case kind.XLS:
			if err := s.openXLS(p); err != nil {
				widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
			}
			continue
		case kind.DOC:
			s.openDocument(p)
			continue
		case kind.PPT:
			s.openPPT(p)
			continue
		}
		d, err := s.ws.Open(p)
		switch {
		case errors.Is(err, workspace.ErrUnsupported):
			unsupported = append(unsupported, filepath.Base(p))
		case err != nil:
			widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		default:
			s.addRecent(d.Path)
		}
	}
	if len(unsupported) > 0 {
		widget.Toast(i18n.T("shell.open.thisFormatIsnTSupportedYet") + strings.Join(unsupported, "、"))
	}
}

func (s *Shell) addRecent(path string) {
	if err := s.st.AddRecent(path); err != nil {
		widget.Toast(i18n.T("shell.open.couldnTSaveRecentFiles") + err.Error())
	}
}

func (s *Shell) openRecent(path string, missing bool) {
	if missing {
		s.missingPath, s.missingOpen = path, true
		return
	}
	s.OpenPaths([]string{path})
}

func (s *Shell) drawMissing(c *ui.Context) {
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("home.theFileWasMovedOrDeleted"), OK: i18n.T("home.removeFromList"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() { ui.Text(c, s.missingPath).Color(s.palette().Ink).Size(13) }, layout.Pad(16))
		},
		OnOK: func() bool { s.removeRecent(s.missingPath); return true },
	}, &s.missingOpen)
}

func (s *Shell) removeRecent(path string) {
	if err := s.st.RemoveRecent(path); err != nil {
		widget.Toast(i18n.T("shell.open.couldnTUpdateRecentFiles") + err.Error())
		return
	}
	widget.Toast(i18n.T("shell.open.removedFromTheRecentListTheFileIs"))
}

func (s *Shell) captureKey(event input.Event) (handled bool) {
	if dy, ok := zoomWheelEvent(event); ok {
		s.queuedZoom = append(s.queuedZoom, dy)
		formSignal(&s.zoomInput).Notify()
		return true
	}
	defer func() {
		if handled {
			s.changed()
		}
	}()
	key, ok := event.(input.KeyEvent)
	if !ok {
		return false
	}
	if s.keyboardPointer.captures(key) {
		if key.Down {
			s.keyboardPointer.handle(key)
		}
		return true
	}
	if s.captureRibbonKey(key) {
		return true
	}
	if v := s.activeDocument(); v != nil && key.Key == input.KeyEscape && (v.mode == wordReading || v.print.open || v.wordViewFlags.fullScreen) {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if s.paletteOpen && (key.Key == input.KeyDown || key.Key == input.KeyUp) {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if x := s.activeXLS(); x != nil {
		if x.printView.open && key.Key == input.KeyEscape {
			if key.Down {
				s.queuedKeys = append(s.queuedKeys, key)
			}
			return true
		}
		if captured, editing := x.captureEditKey(key); editing {
			if captured || key.Key == input.KeyZ || key.Key == input.KeyY {
				return captured
			}
		}
	}
	if view := s.activePDF(); view != nil && view.reader.playing && key.Mods == 0 && pdfPlaybackKey(key.Key) {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if view := s.activePDF(); view != nil && !view.pdfParityDialogOpen() && !view.annotOpen && !view.deleteAllAnnots && view.inlineText == nil {
		stop := key.Key == input.KeyEscape && (view.Reading || view.FindOpen || view.printView.open || view.colorSample != nil || pdfTool(view) != "select")
		remove := (key.Key == input.KeyDelete || key.Key == input.KeyBackspace) && view.SelectedAnnot != "" && !view.annotationFieldFocused
		if stop || remove {
			if key.Down {
				s.queuedKeys = append(s.queuedKeys, key)
			}
			return true
		}
	}
	if view := s.activePDF(); view != nil {
		if view.pdfParityDialogOpen() {
			return false
		}
		if view.inlineText != nil {
			if key.Key == input.KeyEscape || key.Key == input.KeyS && (key.Mods.Has(input.ModMeta) || key.Mods.Has(input.ModCtrl)) {
				if key.Down {
					s.queuedKeys = append(s.queuedKeys, key)
				}
				return true
			}
			return false
		}
		toolKey := key.Mods == 0 && (key.Key == input.KeyV || key.Key == input.KeyH || key.Key == input.KeyN)
		if toolKey && !view.FindOpen && !view.annotationFieldFocused && !view.annotOpen && !view.signature.open && !view.stampOpen && !view.pagesDialog.extractOpen && !view.pagesDialog.deleteOpen && !view.exportOpen && !view.printView.open && !view.infoOpen {
			if key.Down {
				s.queuedKeys = append(s.queuedKeys, key)
			}
			return true
		}
	}
	if !key.Mods.Has(input.ModMeta) && !key.Mods.Has(input.ModCtrl) {
		return false
	}
	if s.wordReady() && (key.Key == input.KeyF || key.Key == input.KeyH) {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if view := s.activePDF(); view != nil && (key.Key == input.KeyF || !view.FindOpen && !view.annotationFieldFocused && !view.annotOpen && !view.printView.open && (key.Key == input.KeyA || key.Key == input.KeyC && view.Selection.Text != "")) {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	switch key.Key {
	case input.KeyP, input.KeyZ, input.KeyY, input.KeyO, input.KeyN, input.KeyW, input.KeyS, input.KeyK, input.KeyComma, input.KeyEqual, input.KeyMinus, input.Key0, input.KeyTab:
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	return false
}

func (s *Shell) handleShortcut(c *ui.Context, key input.KeyEvent) {
	if x := s.activeXLS(); x != nil && x.printView.open && key.Key == input.KeyEscape {
		x.printView.open = false
		widget.Changed(c)
		return
	}
	if s.paletteOpen {
		switch key.Key {
		case input.KeyDown:
			s.paletteIndex++
		case input.KeyUp:
			s.paletteIndex--
		case input.KeyK:
			s.paletteOpen = false
		}
		return
	}
	if s.macroModalOpen() || s.settingsOpen || s.properties.open || s.protection.open || s.lockedOffice.open || s.templates.open || s.history.restore || s.closeOpen || s.missingOpen || s.pdf.passwordOpen || s.pdf.conflictOpen || s.docSave.conflictOpen || s.docSave.text.open || s.pptSave.open || widget.MenuOpen(c) {
		return
	}
	if s.handleRibbonKey(c, key) {
		return
	}
	if v := s.activeDocument(); v != nil && key.Key == input.KeyEscape {
		if v.print.open {
			v.print.open = false
		} else if v.wordViewFlags.fullScreen {
			v.wordViewFlags.fullScreen = false
		} else if v.mode == wordReading {
			s.setWordView(v, wordPage)
		}
		widget.Changed(c)
		return
	}
	if view := s.activePDF(); view != nil {
		if view.reader.playing && key.Mods == 0 && pdfPlaybackKey(key.Key) {
			view.handlePDFPlaybackKey(key.Key)
			widget.Changed(c)
			return
		}
		if view.inlineText != nil {
			s.finishPDFInlineText(view)
			widget.Changed(c)
			if key.Key == input.KeyEscape {
				return
			}
		}
		if key.Mods == 0 {
			switch key.Key {
			case input.KeyV:
				s.run(c, "tool:select")
				return
			case input.KeyH:
				s.run(c, "tool:hand")
				return
			case input.KeyN:
				s.run(c, "tool:note")
				return
			}
		}
		switch key.Key {
		case input.KeyEscape:
			if view.colorSample != nil {
				view.colorSample = nil
				widget.Changed(c)
				return
			}
			if view.printView.open {
				view.printView.open = false
			} else if view.Reading {
				view.Reading = false
			} else if view.FindOpen {
				s.closePDFFind(view)
			} else {
				view.annotGesture = nil
				s.setPDFTool(view, "select")
			}
			widget.Changed(c)
			return
		case input.KeyF:
			s.run(c, "find")
			return
		case input.KeyC:
			copyPDFSelection(view, c.Window().WriteClipboard)
			return
		case input.KeyA:
			page := s.pdfPageText(view, view.Current)
			view.Selection = pdfview.TextSelection{Page: view.Current, Text: string(page.Runes), Rects: page.Rects(0, len(page.Runes))}
			view.SelectedAnnot = ""
			widget.Changed(c)
			return
		case input.KeyDelete, input.KeyBackspace:
			s.deletePDFAnnot(view, view.SelectedAnnot)
			widget.Changed(c)
			return
		}
	}
	d := s.ws.Active()
	switch key.Key {
	case input.KeyF:
		s.run(c, "find")
	case input.KeyH:
		if s.wordReady() {
			s.run(c, "fr:replace")
		}
	case input.KeyZ:
		if key.Mods.Has(input.ModShift) {
			s.run(c, "redo")
		} else {
			s.run(c, "undo")
		}
	case input.KeyY:
		s.run(c, "redo")
	case input.KeyO:
		s.run(c, "open")
	case input.KeyN:
		s.run(c, "new")
	case input.KeyW:
		s.run(c, "close")
	case input.KeyP:
		s.run(c, "print")
	case input.KeyS:
		if key.Mods.Has(input.ModShift) {
			s.run(c, "saveas")
		} else {
			s.run(c, "save")
		}
	case input.KeyK:
		s.run(c, "palette")
	case input.KeyComma:
		s.run(c, "settings")
	case input.KeyEqual:
		s.ws.SetZoom(d.ID, d.Zoom+workspace.ZoomStep)
	case input.KeyMinus:
		s.ws.SetZoom(d.ID, d.Zoom-workspace.ZoomStep)
	case input.Key0:
		s.ws.SetZoom(d.ID, workspace.DefaultZoom)
	case input.KeyTab:
		docs := s.ws.Docs()
		index := slices.Index(docs, d)
		step := 1
		if key.Mods.Has(input.ModShift) {
			step = -1
		}
		s.ws.Activate(docs[(index+step+len(docs))%len(docs)].ID)
	}
}

func (s *Shell) pdfDialogError(err error) {
	if err != nil && !errors.Is(err, dialog.ErrCanceled) {
		widget.Toast(err.Error())
	}
}
