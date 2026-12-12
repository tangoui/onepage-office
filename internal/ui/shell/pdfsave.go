package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) saveActivePDF(saveAs bool) {
	d := s.ws.Active()
	if v := s.activePDF(); v != nil {
		s.savePDF(d, v, saveAs, false)
	}
}

func (s *Shell) savePDF(d *workspace.Doc, v *pdfDocument, saveAs, closeAfter bool) bool {
	path := d.Path
	if saveAs {
		if s.pdf.output == nil {
			return false
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".pdf"
		out, err := s.pdf.output(i18n.T("word.save.saveAs"), name, false)
		if err != nil {
			s.pdfDialogError(err)
			return false
		}
		path = out
		if filepath.Ext(path) == "" {
			path += ".pdf"
		}
		if opened := s.ws.FindPath(path); opened != nil && opened != d {
			widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
			return false
		}
	}
	ctx := context.Background()
	var err error
	if saveAs {
		err = v.Session.SaveAs(ctx, path)
	} else {
		err = v.Session.Save(ctx)
	}
	if errors.Is(err, pdfview.ErrExternalChange) {
		s.pdf.conflict, s.pdf.conflictOpen, s.pdf.closeAfterSave = d, true, closeAfter
		return false
	}
	if err != nil {
		widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
		return false
	}
	s.pdfSaved(d, v, path)
	return true
}

func (s *Shell) pdfSaved(d *workspace.Doc, v *pdfDocument, path string) {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	d.Path, d.Title, d.Dirty = path, filepath.Base(path), v.Session.Dirty()
	if info, err := os.Stat(path); err == nil {
		v.bytes = info.Size()
	}
	s.addRecent(path)
	widget.Toast(i18n.T("word.save.allChangesSaved"))
	s.recordVersion(path)
}

func (s *Shell) drawPDFSaveConflict(c *ui.Context) {
	d := s.pdf.conflict
	if !s.pdf.conflictOpen || d == nil {
		return
	}
	v, ok := d.Payload.(*pdfDocument)
	if !ok {
		return
	}
	finish := func() {
		if s.pdf.closeAfterSave {
			s.finishClose(d)
		}
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdfview.theFileWasModifiedByAnotherProgram"), Width: 420, Centered: true, OK: i18n.T("word.save.saveAs"), Alternate: i18n.T("word.save.overwrite"),
		Body: func(c *ui.Context, _ int) { label(c, d.Title, 13, s.palette().Ink2).Layout(layout.Pad(16)) },
		OnOK: func() bool {
			if !s.savePDF(d, v, true, false) {
				return false
			}
			finish()
			return true
		},
		OnAlternate: func() bool {
			if err := v.Session.SaveAs(context.Background(), d.Path); err != nil {
				widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
				return false
			}
			s.pdfSaved(d, v, d.Path)
			finish()
			return true
		},
	}, &s.pdf.conflictOpen)
}

func (s *Shell) finishClose(d *workspace.Doc) {
	delete(s.backup.recovery, d)
	delete(s.backup.copies, d.Path)
	s.ws.ForceClose(d.ID)
	s.releaseOfficeWindow(d)
	s.releasePDF(d)
	s.releaseXLS(d)
	releaseVersionPreview(d)
	if s.pptWindows.closing {
		s.pptWindows.closing = false
		if s.allowPPTWindowClose() && s.pptWindows.surface != nil {
			s.pptWindows.surface.Close()
		}
	}
}

func (s *Shell) closePDFTabGroup(keep string, rightOnly bool) {
	seen := false
	var confirm string
	for _, d := range s.ws.Docs() {
		if d.ID == keep {
			seen = true
			continue
		}
		if d.ID == "home" || rightOnly && !seen {
			continue
		}
		if d.Dirty {
			if confirm == "" {
				confirm = d.ID
			}
			continue
		}
		s.finishClose(d)
	}
	if confirm != "" {
		s.close(confirm)
	}
}
