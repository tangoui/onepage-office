package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfRibbonBatch struct {
	open, busy  bool
	mode        string
	files       []string
	err         string
	prefixState *ui.Signal[string]
}

func (d *pdfRibbonBatch) prefixSignal() *ui.Signal[string] {
	return formSignal(&d.prefixState)
}

func (s *Shell) registerPDFRibbonBatch(add func(command.Command)) {
	for _, mode := range []string{"batchPrint", "batchRename"} {
		add(command.Command{ID: "pd:parity:" + mode, Label: i18n.T("pdf.parity." + mode),
			Enabled: func() bool { return s.pdfEditable() && (mode != "batchPrint" || s.pdf.print != nil) },
			Run: func(string) {
				v := s.activePDF()
				if !v.ribbonBatch.busy {
					v.ribbonBatch = pdfRibbonBatch{open: true, mode: mode}
				}
			}})
	}
}

func (s *Shell) drawPDFRibbonBatch(c *ui.Context, v *pdfDocument) {
	d := &v.ribbonBatch
	if !d.open {
		return
	}
	isRename := d.mode == "batchRename"
	title := i18n.T("pdf.parity." + d.mode)
	action := title
	if !isRename {
		action = i18n.T("shell.commands.print")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 510, Centered: true, OK: action,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if ui.Button(c, i18n.T("batch.files")).Disabled(s.opener == nil || d.busy).Clicked() {
					files, err := s.opener(kind.PDF)
					if err != nil {
						s.pdfDialogError(err)
					} else if len(files) != 0 {
						d.files, d.err = files, ""
						widget.Changed(c)
					}
				}
				if isRename {
					ui.Input(c, d.prefixSignal()).A11yLabel(i18n.T("pdf.parity.renamePrefix")).Placeholder(i18n.T("pdf.parity.renamePrefix")).Changed()
				}
				plan, _ := ops.PlanPDFRename(d.files, d.prefixSignal().Get(c))
				ui.Scroll(c, func() {
					for i, file := range d.files {
						name := filepath.Base(file)
						if isRename && len(plan) == len(d.files) {
							name = fmt.Sprintf("%s  →  %s", name, filepath.Base(plan[i].Target))
						}
						label(c, name, 13, s.palette().Ink2).Ellipsis()
					}
				}, layout.H(130)).Bg(s.palette().Panel2)
				if d.err != "" {
					ui.Paragraph(c, d.err).Color(s.palette().Err).Size(12)
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			if len(d.files) == 0 || d.busy {
				return false
			}
			if !isRename {
				s.startPDFBatchPrint(v)
				widget.Changed(c)
				return false
			}
			plan, err := ops.PlanPDFRename(d.files, d.prefixSignal().Peek())
			for _, p := range plan {
				if s.ws.FindPath(p.Source) != nil {
					err = i18n.Error("pdf.parity.renameOpenDocument")
					break
				}
			}
			if err == nil {
				err = ops.RenamePDFs(context.Background(), plan)
			}
			if err != nil {
				d.err = err.Error()
				return false
			}
			widget.Toast(i18n.T("pdf.parity.renamed"))
			return true
		}}, &d.open)
}

func (s *Shell) startPDFBatchPrint(v *pdfDocument) {
	d := &v.ribbonBatch
	d.busy, d.err = true, ""
	files := slices.Clone(d.files)
	work := func() {
		data, err := preparePDFBatchPrint(context.Background(), files)
		finish := func() {
			d.busy = false
			if !d.open || v.closed {
				return
			}
			if err == nil {
				err = s.pdf.print(data, 1)
			}
			if err != nil {
				d.err = err.Error()
				return
			}
			d.open = false
		}
		if s.pdf.post != nil {
			s.pdf.post(finish)
		} else {
			finish()
		}
	}
	if s.pdf.post != nil {
		go work()
	} else {
		work()
	}
}

func preparePDFBatchPrint(ctx context.Context, files []string) ([]byte, error) {
	e, err := compiledPDFEngine()
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		doc, err := e.Open(ctx, file, "")
		if err != nil {
			return nil, err
		}
		al := engine.SecurityOf(doc).Print
		if err := doc.Close(); err != nil {
			return nil, err
		}
		if !al {
			return nil, i18n.Error("pdf.parity.cannotBatchPrint")
		}
	}
	dir, err := os.MkdirTemp("", "onepage-pdf-print-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	job := filepath.Join(dir, "print.pdf")
	if err := ops.MergeWithBookmarks(ctx, job, false, files...); err != nil {
		return nil, err
	}
	return os.ReadFile(job)
}
