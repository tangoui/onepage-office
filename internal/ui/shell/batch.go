package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/batch"
	convert "onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type batchView struct {
	open, busy, finished bool
	inputs               []string
	operation, format    *ui.Signal[string]
	directory            *ui.Signal[string]
	err                  string
	progress             batch.Progress
	report               batch.Report
	cancel               context.CancelFunc
	form                 *ui.Signal[batchViewFormValues]
}

type batchViewFormValues struct {
	watermark string
	password  string
}

func (d *batchView) watermarkSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *batchViewFormValues) *string { return &v.watermark })
}

func (d *batchView) passwordSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *batchViewFormValues) *string { return &v.password })
}

func (s *Shell) registerBatch(add func(command.Command)) {
	add(command.Command{ID: "batch", Label: i18n.T("batch.title"), Run: func(string) {
		d := &s.pdf.batch
		if !d.busy {
			*d = batchView{operation: ui.NewSignal(string(batch.Convert)), format: ui.NewSignal(string(convert.Word))}
		}
		d.open = true
	}})
}

func (s *Shell) drawBatch(c *ui.Context) {
	d := &s.pdf.batch
	title := i18n.T("batch.title")
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 620, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.busy || d.finished {
					s.drawBatchProgress(c, d)
				} else {
					s.drawBatchOptions(c, d)
				}
				if d.err != "" {
					ui.Paragraph(c, d.err).Color(s.palette().Err).Size(13)
				}
			}, layout.Pad(16), layout.Gap(9))
		},
		OnOK: func() bool { return !d.busy },
	}, &d.open)
	if !d.open {
		d.passwordSignal().Set("")
	}
}

func (s *Shell) drawBatchOptions(c *ui.Context, d *batchView) {
	p := s.palette()
	ui.Row(c, func() {
		if ui.Button(c, i18n.T("batch.files")).Disabled(s.opener == nil).Clicked() {
			paths, err := s.opener(kind.PDF)
			if err != nil {
				s.pdfDialogError(err)
			} else if len(paths) > 0 {
				d.inputs = paths
			}
		}
		if ui.Button(c, i18n.T("batch.folder")).Disabled(s.pdf.output == nil).Clicked() {
			folder, err := s.pdf.output(i18n.T("batch.folder"), "", true)
			if err != nil {
				s.pdfDialogError(err)
			} else {
				d.inputs, err = batch.FolderInputs(folder)
				if err != nil {
					s.pdfDialogError(err)
				}
			}
		}
		label(c, fmt.Sprintf(i18n.T("batch.selected"), len(d.inputs)), 13, p.Ink2)
	}, layout.Gap(8), layout.Middle())
	if len(d.inputs) > 0 {
		ui.Scroll(c, func() {
			for _, path := range d.inputs {
				label(c, filepath.Base(path), 12, p.Ink2).Ellipsis()
			}
		}, layout.H(float32(min(90, len(d.inputs)*18)))).Bg(p.Panel2)
	}
	s.batchSelect(c, i18n.T("batch.operation"), formSignal(&d.operation), []ui.Option{
		{Value: string(batch.Convert), Label: i18n.T("batch.convert")},
		{Value: string(batch.Watermark), Label: i18n.T("batch.watermark")},
		{Value: string(batch.Compress), Label: i18n.T("home.compressPdf")},
		{Value: string(batch.Encrypt), Label: i18n.T("shell.filemenu.encryptDocument")},
		{Value: string(batch.Merge), Label: i18n.T("home.mergePdf")},
	})
	switch batch.Operation(formSignal(&d.operation).Peek()) {
	case batch.Convert:
		s.batchSelect(c, i18n.T("ribbon.toolbar.format"), formSignal(&d.format), []ui.Option{
			{Value: string(convert.Word), Label: "DOCX"}, {Value: string(convert.Excel), Label: "XLSX"},
			{Value: string(convert.PowerPoint), Label: "PPTX"}, {Value: string(convert.Text), Label: "TXT"},
		})
	case batch.Watermark:
		s.m6PDFFormRow(c, i18n.T("batch.watermarkText"), func() {
			ui.Input(c, d.watermarkSignal()).A11yLabel(i18n.T("batch.watermarkText")).Layout(layout.Grow(1)).Changed()
		})
	case batch.Encrypt:
		s.m6PDFFormRow(c, i18n.T("shell.protection.passwordToOpen"), func() {
			ui.Input(c, d.passwordSignal()).Password().A11yLabel(i18n.T("shell.protection.passwordToOpen")).Layout(layout.Grow(1)).Changed()
		})
	}
	var choose func() ([]string, error)
	if s.pdf.output != nil {
		choose = func() ([]string, error) {
			path, err := s.pdf.output(i18n.T("batch.destination"), "", true)
			return []string{path}, err
		}
	}
	s.pdfPathRow(c, i18n.T("batch.destination"), formSignal(&d.directory), choose)
	disabled := len(d.inputs) == 0 || strings.TrimSpace(formSignal(&d.directory).Peek()) == "" ||
		batch.Operation(formSignal(&d.operation).Peek()) == batch.Encrypt && d.passwordSignal().Peek() == "" ||
		batch.Operation(formSignal(&d.operation).Peek()) == batch.Watermark && strings.TrimSpace(d.watermarkSignal().Peek()) == ""
	if ui.Button(c, i18n.T("batch.start")).Primary().Disabled(disabled).Clicked() {
		s.startBatch(d)
	}
}

func (s *Shell) batchSelect(c *ui.Context, name string, value *ui.Signal[string], options []ui.Option) {
	s.m6PDFFormRow(c, name, func() {
		ui.Select(c, value, options).A11yLabel(name).Layout(layout.Grow(1)).Changed()
	})
}

func (s *Shell) drawBatchProgress(c *ui.Context, d *batchView) {
	total := max(1, d.progress.Total)
	title := fmt.Sprintf(i18n.T("batch.progress"), d.progress.Done, d.progress.Total)
	percent := float64(d.progress.Done) * 100 / float64(total)
	// Show each completed step on the same frame as its updated count.
	ui.Key(c, percent, func() {
		ui.Progress(c, percent).A11yLabel(title)
	})
	label(c, title, 13, s.palette().Ink2)
	if d.busy {
		if d.progress.Path != "" {
			label(c, filepath.Base(d.progress.Path), 12, s.palette().Ink2).Ellipsis()
		}
		if ui.Button(c, i18n.T("batch.cancel")).Disabled(d.cancel == nil).Clicked() {
			d.cancel()
			d.cancel = nil
		}
		return
	}
	if d.report.Canceled {
		label(c, i18n.T("batch.canceled"), 13, s.palette().Ink)
	}
	label(c, fmt.Sprintf(i18n.T("batch.results"), len(d.report.Outputs), len(d.report.Failures)), 13, s.palette().Ink)
	if d.report.OutputDir != "" {
		ui.Paragraph(c, d.report.OutputDir).Size(12).Copyable()
		if s.revealPath != nil && ui.Button(c, i18n.T("batch.showOutput")).Clicked() {
			s.pdfDialogError(s.revealPath(d.report.OutputDir))
		}
	}
	if len(d.report.Failures) > 0 {
		ui.Scroll(c, func() {
			for _, failed := range d.report.Failures {
				ui.Paragraph(c, fmt.Sprintf(i18n.T("batch.fileError"), failed.Path, failed.Err.Error())).Size(12).Color(s.palette().Err)
			}
		}, layout.H(140))
	}
}

func (s *Shell) startBatch(d *batchView) {
	req := batch.Request{Inputs: d.inputs, OutputDir: formSignal(&d.directory).Peek(),
		Operation: batch.Operation(formSignal(&d.operation).Peek()), Format: convert.Format(formSignal(&d.format).Peek()), Watermark: d.watermarkSignal().Peek(), Password: d.passwordSignal().Peek()}
	ctx, cancel := context.WithCancel(context.Background())
	d.busy, d.finished, d.err, d.cancel = true, false, "", cancel
	d.passwordSignal().Set("")
	d.progress = batch.Progress{Total: len(req.Inputs)}
	post := s.pdf.post
	if post == nil {
		post = func(fn func()) { fn() }
	}
	work := func() {
		defer cancel()
		var eng engine.Engine
		var result batch.Report
		var err error
		if req.Operation == batch.Convert || req.Operation == batch.Watermark {
			eng, err = compiledPDFEngine()
		}
		if err == nil {
			result, err = batch.Run(ctx, eng, req, func(p batch.Progress) { post(func() { d.progress = p }) })
		}
		post(func() {
			d.busy, d.finished, d.cancel, d.report = false, true, nil, result
			if err != nil {
				d.err = fmt.Sprintf(i18n.T("batch.error"), err.Error())
			}
		})
	}
	if s.pdf.post == nil {
		work()
	} else {
		go work()
	}
}
