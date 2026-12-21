package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/convert/markdown"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/perftrace"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

type xlsSource struct{ info os.FileInfo }

func readXLSSource(path string) (xlsSource, error) {
	info, err := os.Stat(path)
	return xlsSource{info}, err
}

func (src xlsSource) check(path string) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return pdfview.ErrExternalChange
	}
	if err != nil {
		return err
	}
	if src.info == nil || !os.SameFile(info, src.info) || info.Size() != src.info.Size() || !info.ModTime().Equal(src.info.ModTime()) {
		return pdfview.ErrExternalChange
	}
	return nil
}

func (s *Shell) openXLS(name string) error {
	path, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	if open := s.ws.FindPath(path); open != nil && open.Payload != nil {
		s.ws.Activate(open.ID)
		s.addRecent(path)
		return nil
	}
	source, err := readXLSSource(path)
	if err != nil {
		return err
	}
	book, err := loadSheetFile(perftrace.WithObserver(context.Background(), s.frameObserve), path)
	if err != nil {
		return err
	}
	if err := source.check(path); err != nil {
		_ = book.Close()
		return err
	}
	doc, err := s.ws.Open(path)
	if err != nil {
		_ = book.Close()
		return err
	}
	x := newXLSDocument(doc, book)
	x.source = source
	doc.Payload = x
	s.addRecent(path)
	return nil
}

type xlsSaveState struct {
	conflict, csv bool
	closeAfter    bool
	path          string
}

func (x *xlsDocument) commitBeforeSave() bool {
	if x.edit == nil {
		return true
	}
	e := x.edit
	if err := x.setCellInput(e.sheetName, e.position, e.cell.Snapshot().String()); err != nil {
		xlsToast(err)
		return false
	}
	x.edit = nil
	e.cell.Close()
	e.bar.Close()
	return true
}

func (s *Shell) saveXLS(x *xlsDocument, saveAs, closeAfter bool) bool {
	if x == nil || x.book == nil || !x.commitBeforeSave() {
		return false
	}
	if x.calculating {
		x.afterCalc = func() {
			if s.saveXLS(x, saveAs, closeAfter) && closeAfter {
				s.finishXLSClose(x)
			}
		}
		if closeAfter {
			s.xlsSaveDoc = x
		}
		return false
	}
	path := x.doc.Path
	macroExt := sheetMacroExtension(x.book)
	if promptLegacySave(x.doc, saveAs, ".xlsx") || path == "" || checkMacroSave(path, macroExt) != nil {
		if s.xlsOutput == nil {
			return false
		}
		base := strings.TrimSuffix(x.doc.Title, filepath.Ext(x.doc.Title))
		defaultExt := ".xlsx"
		if extension(path) == ".ods" {
			defaultExt = ".ods"
		}
		defaultExt = s.managedSaveExtension(kind.XLS, defaultExt)
		if macroExt != "" && checkMacroSave("workbook"+defaultExt, macroExt) != nil {
			defaultExt = macroExt
		}
		out, err := s.xlsOutput(base + defaultExt)
		if err != nil {
			if !errors.Is(err, dialog.ErrCanceled) {
				xlsToast(err)
			}
			return false
		}
		path, err = filepath.Abs(out)
		if err != nil {
			xlsToast(err)
			return false
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".pdf":
			return saveAs && !closeAfter && s.saveOfficePDFPath(x.doc, path)
		case "":
			path += defaultExt
		case ".xlsx", ".xlsm", ".xls", ".csv", ".ods":
		default:
			widget.Toast(i18n.T("sheet.io.selectAnXlsxCsvOdsOrPdfFile"))
			return false
		}
		if open := s.ws.FindPath(path); open != nil && open != x.doc {
			widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
			return false
		}
	}
	if path == x.doc.Path {
		if err := x.source.check(path); err != nil {
			if errors.Is(err, pdfview.ErrExternalChange) {
				x.save = xlsSaveState{conflict: true, closeAfter: closeAfter, path: path}
				s.xlsSaveDoc = x
			} else {
				xlsToast(err)
			}
			return false
		}
	}
	if strings.EqualFold(filepath.Ext(path), ".csv") && (saveAs || len(x.book.Sheets()) > 1) {
		x.save = xlsSaveState{csv: true, closeAfter: closeAfter, path: path}
		s.xlsSaveDoc = x
		return false
	}
	err := s.writeXLS(x, path)
	xlsToast(err)
	return err == nil
}

func (s *Shell) writeXLS(x *xlsDocument, path string) error {
	if err := writeSheetFile(context.Background(), path, x.book, s.officePasswords[x.doc]); err != nil {
		return fmt.Errorf(i18n.T("sheet.io.couldnTSave"), err)
	}
	var err error
	x.source, err = readXLSSource(path)
	if err != nil {
		return err
	}
	x.doc.Path, x.doc.Title, x.doc.Dirty = path, filepath.Base(path), x.book.Dirty()
	x.doc.ConvertOnSave = strings.EqualFold(filepath.Ext(path), ".xls")
	s.addRecent(path)
	widget.Toast(i18n.T("word.save.allChangesSaved"))
	s.recordVersion(path)
	return nil
}

func (s *Shell) releaseXLS(doc *workspace.Doc) {
	x, ok := doc.Payload.(*xlsDocument)
	if !ok {
		return
	}
	x.review.stopSpeech()
	if x.calcWait != nil {
		<-x.calcWait
	}
	if x.edit != nil {
		x.edit.cell.Close()
		x.edit.bar.Close()
		x.edit = nil
	}
	if x.book != nil {
		_ = x.book.Close()
		x.book = nil
	}
	doc.Payload = nil
}

func (s *Shell) finishXLSClose(x *xlsDocument) {
	s.finishClose(x.doc)
}

func (s *Shell) drawXLSSave(c *ui.Context) {
	x := s.xlsSaveDoc
	if x == nil {
		return
	}
	if x.book == nil {
		s.xlsSaveDoc = nil
		return
	}
	finish := func() bool {
		if err := s.writeXLS(x, x.save.path); err != nil {
			xlsToast(err)
			return false
		}
		if x.save.closeAfter {
			s.finishXLSClose(x)
		}
		return true
	}
	if x.save.conflict {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("pdfview.theFileWasModifiedByAnotherProgram"), Width: 420, Centered: true,
			OK: i18n.T("word.save.saveAs"), Alternate: i18n.T("word.save.overwrite"),
			Body: func(c *ui.Context, _ int) { label(c, x.doc.Title, 13, s.palette().Ink2).Layout(layout.Pad(16)) },
			OnOK: func() bool {
				if s.saveXLS(x, true, x.save.closeAfter) {
					if x.save.closeAfter {
						s.finishXLSClose(x)
					}
					return true
				}
				return x.save.csv
			},
			OnAlternate: finish,
		}, &x.save.conflict)
	} else if x.save.csv {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("sheet.io.saveCurrentWorksheetOnly"), Width: 420, Centered: true, OK: i18n.T("sheet.io.continueSaving"),
			Body: func(c *ui.Context, _ int) {
				ui.Text(c, i18n.T("sheet.io.csvSavesOnlyTheValuesFromTheCurrent")).
					Color(s.palette().Ink2).Layout(layout.Pad(16))
			},
			OnOK: finish,
		}, &x.save.csv)
	}
	if !x.save.conflict && !x.save.csv && x.afterCalc == nil {
		s.xlsSaveDoc = nil
	}
}

func (s *Shell) openXLSAI(x *xlsDocument) {
	s.openXLSAIMarkdown(x, "", sheet.Range{})
}

func (s *Shell) openXLSDataAI(x *xlsDocument) {
	ws, _ := x.current()
	s.pdf.ai.word, s.pdf.ai.ppt = nil, nil
	s.openXLSAIMarkdown(x, ws.Name(), x.dataRegion())
}

func (s *Shell) openXLSAIMarkdown(x *xlsDocument, worksheet string, region sheet.Range) {
	if !s.aiEnabled() {
		return
	}
	if !x.commitBeforeSave() {
		return
	}
	if x.calculating {
		pending := x.afterCalc
		x.afterCalc = func() {
			if pending != nil {
				pending()
			}
			if x.book != nil {
				s.openXLSAIMarkdown(x, worksheet, region)
			}
		}
		return
	}
	dir, err := os.MkdirTemp("", "onepage-office-xls-ai-")
	if err != nil {
		xlsToast(err)
		return
	}
	path := filepath.Join(dir, "workbook.xlsx")
	cleanup := func() {
		_ = os.Remove(path)
		_ = os.Remove(dir)
	}
	if err := x.book.WriteCopy(context.Background(), path); err != nil {
		cleanup()
		xlsToast(err)
		return
	}
	s.ws.OpenPanel(kind.AI)
	a := &s.pdf.ai
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.path, a.output, a.failure, a.preview, a.pending = x.doc.Path, "", "", nil, true
	if a.path == "" {
		a.path = x.doc.Title + ".xlsx"
	}
	options, post := a.optionsSignal().Peek(), s.pdf.post
	work := func() {
		defer cleanup()
		convert := markdown.Convert
		if worksheet != "" {
			convert = func(ctx context.Context, path string, options markdown.Options) (string, error) {
				return markdown.WorkbookRange(ctx, path, worksheet, region, options)
			}
		}
		result, err := convert(ctx, path, options)
		complete := func() {
			if ctx.Err() != nil {
				return
			}
			a.output, a.pending = result, false
			if err != nil {
				a.failure = err.Error()
			}
		}
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}
