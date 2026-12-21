package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/textformat"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type wordSaveState struct {
	pick                     func(name string) (string, error)
	mergePick                func() (string, error)
	importPick               func() (string, error)
	attachmentPick           func() (string, error)
	objectPick               func() (string, error)
	mediaPick                func(bool) (string, error)
	mediaOpen                func(string) error
	mediaTemp                string
	attachmentSave           func(string) (string, error)
	conflict                 *workspace.Doc
	conflictOpen, closeAfter bool
	text                     wordTextSave
}

func (s *Shell) bindWordSave(app *tango.App, surface *tango.Surface) {
	s.bindWordMailMerge(app, surface)
	s.bindWordMedia(app, surface)
	s.docSave.attachmentPick = func() (string, error) {
		files, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("doc.parity.addAttachment")})
		if err == nil && len(files) > 0 {
			return files[0], nil
		}
		if err == nil {
			err = dialog.ErrCanceled
		}
		return "", err
	}
	s.docSave.attachmentSave = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: i18n.T("word.save.saveAs"), Filename: name, CanCreateDirs: true})
	}
	s.docSave.objectPick = func() (string, error) {
		files, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("doc.parity.object"),
			Filters: []dialog.FileFilter{{Name: i18n.T("doc.parity.officeObjectFiles"), Patterns: []string{"*.docx", "*.xlsx", "*.pptx"}}}})
		if err == nil && len(files) > 0 {
			return files[0], nil
		}
		if err == nil {
			err = dialog.ErrCanceled
		}
		return "", err
	}
	s.docSave.importPick = func() (string, error) {
		files, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("doc.parity.insertDocument"),
			Filters: []dialog.FileFilter{{Name: i18n.T("doc.parity.importFiles"), Patterns: []string{
				"*.docx", "*.docm", "*.odt", "*.rtf", "*.txt", "*.html", "*.htm",
			}}}})
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", dialog.ErrCanceled
		}
		return files[0], nil
	}
	s.docSave.pick = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: i18n.T("word.save.saveAs"), Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{
				{Name: i18n.T("word.save.wordDocument"), Patterns: []string{"*.docx", "*.docm"}},
				{Name: i18n.T("legacy.filter.word"), Patterns: []string{"*.doc"}},
				{Name: i18n.T("word.save.opendocumentText"), Patterns: []string{"*.odt"}},
				{Name: i18n.T("word.save.rtfDocument"), Patterns: []string{"*.rtf"}},
				{Name: i18n.T("word.save.plainText"), Patterns: []string{"*.txt"}},
				{Name: i18n.T("word.save.htmlWebPage"), Patterns: []string{"*.html", "*.htm"}},
				{Name: "PDF", Patterns: []string{"*.pdf"}},
			}})
	}
}

func (s *Shell) canSaveDocument() bool {
	return s.activeDiagram() != nil || s.pdfEditable() || s.wordReady() || s.xlsReady() || s.activePPT() != nil
}

func (s *Shell) canSaveAsDocument() bool {
	return s.activePDF() != nil || s.canSaveDocument()
}

func (s *Shell) saveActiveDocument(saveAs bool) {
	if v := s.activePDF(); v != nil && v.fixed != nil {
		if saveAs {
			s.exportOfficePDF()
		}
		return
	}
	doc := s.ws.Active()
	if v := s.activeDiagram(); v != nil {
		s.saveDiagram(doc, v, saveAs)
		return
	}
	if v := s.activePPT(); v != nil {
		s.savePPT(doc, v, saveAs, false, false)
		return
	}
	if v := s.activeDocument(); v != nil && v.editor != nil {
		s.saveWord(doc, v, saveAs, false, false)
	} else if s.xlsReady() {
		s.saveXLS(s.activeXLS(), saveAs, false)
	} else if s.activePDF() != nil {
		s.saveActivePDF(saveAs)
	}
}

func (s *Shell) saveWord(doc *workspace.Doc, v *wordDocument, saveAs, overwrite, closeAfter bool) bool {
	if shared, ok := doc.Payload.(*wordDocument); ok {
		v = shared
	}
	path := doc.Path
	formatExt := wordTextExtension(v.textFormat)
	if formatExt != "" && formatExt != extension(path) && !(formatExt == ".html" && extension(path) == ".htm") {
		saveAs = true
	}
	macroExt := wordMacroExtension(v.editor.Document)
	if promptLegacySave(doc, saveAs, ".docx") || path == "" || checkMacroSave(path, macroExt) != nil {
		if s.docSave.pick == nil {
			return false
		}
		var err error
		defaultExt := extension(path)
		if formatExt != "" {
			defaultExt = formatExt
		}
		if doc.ConvertOnSave || !writableWordExtension(defaultExt) {
			defaultExt = ".docx"
		}
		defaultExt = s.managedSaveExtension(kind.DOC, defaultExt)
		if macroExt != "" && checkMacroSave("document"+defaultExt, macroExt) != nil {
			defaultExt = macroExt
		}
		base := strings.TrimSuffix(doc.Title, filepath.Ext(doc.Title))
		defaultName := base + defaultExt
		path, err = s.docSave.pick(defaultName)
		if err != nil {
			s.pdfDialogError(err)
			return false
		}
		if saveAs && !closeAfter && strings.EqualFold(filepath.Ext(path), ".pdf") {
			return s.saveOfficePDFPath(doc, path)
		}
		if !writableWordExtension(extension(path)) {
			path += extension(defaultName)
		}
		path, err = filepath.Abs(path)
		if err != nil {
			widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
			return false
		}
		if other := s.ws.FindPath(path); other != nil && other != doc {
			widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
			return false
		}
	}
	if path == doc.Path && !overwrite && v.origin != nil {
		existing, err := os.Stat(path)
		if err != nil || !os.SameFile(v.origin, existing) || existing.Size() != v.origin.Size() ||
			!existing.ModTime().Equal(v.origin.ModTime()) {
			s.docSave.conflict, s.docSave.conflictOpen, s.docSave.closeAfter = doc, true, closeAfter
			return false
		}
	}
	if extension(path) == ".txt" && saveAs {
		encoding := v.textEncoding
		if encoding == "" {
			encoding = textformat.UTF8
		}
		s.docSave.text = wordTextSave{open: true, doc: doc, path: path, closeAfter: closeAfter, encodingState: ui.NewSignal[string](string(encoding))}
		return false
	}
	return s.finishWordSave(doc, v, path, v.textEncoding, closeAfter)
}

func (s *Shell) finishWordSave(doc *workspace.Doc, v *wordDocument, path string, encoding textformat.Encoding, closeAfter bool) bool {
	if extension(path) == ".doc" && path == doc.Path && doc.PartialContent {
		widget.Toast(i18n.T("legacy.document.saveCopy"))
		return false
	}
	if err := writeWordFile(context.Background(), path, v.editor.Document, encoding, s.officePasswords[doc]); err != nil {
		widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
		return false
	}
	v.origin, _ = os.Stat(path)
	v.editor.MarkSaved()
	v.textFormat, v.textEncoding = textformat.Sniff(path, nil), encoding
	doc.Path, doc.Title, doc.Dirty = path, filepath.Base(path), false
	doc.ConvertOnSave = false
	s.refreshOtherWordWindows(doc)
	s.addRecent(path)
	widget.Toast(i18n.T("word.save.allChangesSaved"))
	s.recordVersion(path)
	if closeAfter {
		s.finishClose(doc)
	}
	return true
}

func (s *Shell) drawWordSaveConflict(c *ui.Context) {
	state := &s.docSave
	doc := state.conflict
	if !state.conflictOpen || doc == nil {
		return
	}
	v, ok := doc.Payload.(*wordDocument)
	if !ok {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdfview.theFileWasModifiedByAnotherProgram"), Width: 420, Centered: true, OK: i18n.T("word.save.saveAs"), Alternate: i18n.T("word.save.overwrite"),
		Body:        func(c *ui.Context, _ int) { label(c, doc.Title, 13, s.palette().Ink2).Layout(layout.Pad(16)) },
		OnOK:        func() bool { return s.saveWord(doc, v, true, true, state.closeAfter) || state.text.open },
		OnAlternate: func() bool { return s.saveWord(doc, v, false, true, state.closeAfter) },
	}, &state.conflictOpen)
	if !state.conflictOpen {
		state.conflict = nil
	}
}
