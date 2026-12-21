package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	convert "onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfConvertView struct {
	open, finished, busy bool
	format               convert.Format
	title                string
	progress             string
	output               string
	cancel               context.CancelFunc
	form                 *ui.Signal[pdfConvertViewFormValues]
}

type pdfConvertViewFormValues struct {
	rangeMode   string
	pageRange   string
	mode        string
	imageFormat string
	dpi         string
	destination string
	recognize   bool
	overlay     bool
	longImage   bool
}

func (d *pdfConvertView) rangeModeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *string { return &v.rangeMode })
}

func (d *pdfConvertView) pageRangeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *string { return &v.pageRange })
}

func (d *pdfConvertView) modeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *string { return &v.mode })
}

func (d *pdfConvertView) imageFormatSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *string { return &v.imageFormat })
}

func (d *pdfConvertView) dpiSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *string { return &v.dpi })
}

func (d *pdfConvertView) destinationSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *string { return &v.destination })
}

func (d *pdfConvertView) recognizeSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *bool { return &v.recognize })
}

func (d *pdfConvertView) overlaySignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *bool { return &v.overlay })
}

func (d *pdfConvertView) longImageSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pdfConvertViewFormValues) *bool { return &v.longImage })
}

func (s *Shell) choosePDFForWord() {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) > 0 {
		path, err := filepath.Abs(paths[0])
		if err != nil {
			s.pdfDialogError(err)
			return
		}
		s.pdf.convertWordPath = path
		s.openPDF(path)
		if s.ws.Active().Path == path && s.pdfEditable() {
			s.finishHomePDFConversion(path, s.activePDF())
		}
	}
}

func (s *Shell) finishHomePDFConversion(path string, v *pdfDocument) {
	if s.pdf.convertWordPath == path && v.fixed == nil {
		s.pdf.convertWordPath = ""
		s.openPDFConversion(v, convert.Word, false)
	}
}

var pdfConversionFormats = i18n.ByLocale(func() map[convert.Format][2]string {
	return map[convert.Format][2]string{
		convert.Word: {"Word", "docx"}, convert.Excel: {"Excel", "xlsx"},
		convert.PowerPoint: {"PPT", "pptx"}, convert.Images: {i18n.T("ribbon.toolbar.pictures"), "png"}, convert.Text: {i18n.T("word.save.plainText"), "txt"},
	}
})

func (s *Shell) registerPDFConversions(add func(command.Command)) {
	for kind, title := range pdfConversionFormats() {
		add(command.Command{ID: "pd:conv:" + string(kind), Label: i18n.T("pdf.convert.pdfTo") + title[0],
			Enabled: s.pdfEditable, Run: func(string) {
				s.openPDFConversion(s.activePDF(), kind, false)
			}})
	}
}

func (s *Shell) openPDFConversion(v *pdfDocument, format convert.Format, long bool) {
	info := pdfConversionFormats()[format]
	doc := s.ws.Active()
	name := strings.TrimSuffix(doc.Title, filepath.Ext(doc.Title)) + "." + info[1]
	if v.conversion.busy {
		return
	}
	v.conversion = pdfConvertView{open: true, format: format, title: i18n.T("pdf.convert.pdfTo") + info[0], form: ui.NewSignal(pdfConvertViewFormValues{rangeMode: i18n.T("word.print.allPages"), imageFormat: "PNG", dpi: "150", longImage: long, recognize: true, destination: filepath.Join(filepath.Dir(doc.Path), name)})}
	switch format {
	case convert.Word:
		v.conversion.modeSignal().Set(i18n.T("pdf.convert.preserveLayoutBestForPrinting"))
	case convert.Excel:
		v.conversion.modeSignal().Set(i18n.T("pdf.convert.convertTablesOnly"))
	}
}

func (s *Shell) openPDFConversionMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("ribbon.toolbar.toImages"):
		items = []widget.MenuItem{
			{Label: i18n.T("pdf.convert.oneImagePerPage"), Icon: "image", Run: func() { s.openPDFConversion(v, convert.Images, false) }},
			{Label: i18n.T("pdf.convert.singleImageAllPagesStitchedTogether"), Run: func() { s.openPDFConversion(v, convert.Images, true) }},
		}
	case i18n.T("ribbon.toolbar.moreConversions"):
		items = []widget.MenuItem{
			{Label: i18n.T("pdf.convert.toPlainText"), Run: func() { s.openPDFConversion(v, convert.Text, false) }},
		}
		if s.aiEnabled() {
			items = append(items, widget.MenuItem{Label: i18n.T("pdf.convert.toMarkdownForAi"), Icon: "ai", Run: s.openAI})
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) drawPDFConversion(c *ui.Context, v *pdfDocument) {
	d := &v.conversion
	if !d.open && !d.finished {
		return
	}
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		widget.Dialog(c, &widget.DialogSpec{Title: d.title, Width: 460, Centered: true, OK: i18n.T("pdf.convert.startConversion"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if d.busy {
						s.pdfDialogNote(c, d.progress)
						if ui.Button(c, i18n.T("pdf.convert.cancelConversion")).Clicked() {
							d.cancel()
						}
						return
					}
					s.pdfFormRow(c, i18n.T("pdf.convert.pageRange"), func() {
						ui.Select(c, d.rangeModeSignal(), ui.Opts(i18n.T("word.print.allPages"), i18n.T("word.watermark.currentPage"), i18n.T("word.print.custom"))).A11yLabel(i18n.T("pdf.convert.pageRange")).Layout(layout.Grow(1)).Changed()
					})
					if d.rangeModeSignal().Peek() == i18n.T("word.print.custom") {
						s.pdfFormRow(c, "", func() {
							ui.Input(c, d.pageRangeSignal()).A11yLabel(i18n.T("pdf.convert.customPageRange")).Placeholder(i18n.T("pdf.convert.forExample12")).Layout(layout.Grow(1)).Changed()
						})
					}
					switch d.format {
					case convert.Word:
						s.pdfFormRow(c, i18n.T("pdf.convert.conversionMode"), func() {
							ui.Select(c, d.modeSignal(), ui.Opts(i18n.T("pdf.convert.preserveLayoutBestForPrinting"), i18n.T("pdf.convert.flowingTextEasierToEdit"))).A11yLabel(i18n.T("pdf.convert.conversionMode")).Layout(layout.Grow(1)).Changed()
						})
					case convert.Excel:
						s.pdfFormRow(c, i18n.T("pdf.convert.detectTables"), func() {
							ui.Select(c, d.modeSignal(), ui.Opts(i18n.T("pdf.convert.convertTablesOnly"), i18n.T("pdf.convert.fullPageOneWorksheetPerPage"))).A11yLabel(i18n.T("pdf.convert.detectTables")).Layout(layout.Grow(1)).Changed()
						})
					case convert.PowerPoint:
						ui.Checkbox(c, i18n.T("pdf.convert.overlayEditableText"), d.overlaySignal()).Changed()
					case convert.Images:
						s.pdfFormRow(c, i18n.T("ribbon.toolbar.format"), func() {
							ui.Select(c, d.imageFormatSignal(), ui.Opts("PNG", "JPG", "TIFF")).A11yLabel(i18n.T("ribbon.toolbar.format")).Layout(layout.Grow(1)).Changed()
						})
						s.pdfFormRow(c, i18n.T("pdf.convert.resolution"), func() {
							ui.Select(c, d.dpiSignal(), []ui.Option{{Label: i18n.T("pdf.convert.standard150Dpi"), Value: "150"}, {Label: i18n.T("pdf.convert.high300Dpi"), Value: "300"}, {Label: i18n.T("pdf.convert.veryHigh600Dpi"), Value: "600"}}).A11yLabel(i18n.T("pdf.convert.resolution")).Layout(layout.Grow(1)).Changed()
						})
					}
					ui.Checkbox(c, i18n.T("pdf.convert.automaticallyRecognizeTextInScannedPagesOcr"), d.recognizeSignal()).Changed()
					s.pdfFormRow(c, i18n.T("pdf.convert.saveTo"), func() {
						ui.Input(c, d.destinationSignal()).A11yLabel(i18n.T("pdf.convert.saveTo")).Layout(layout.Grow(1)).Changed()
						if s.pdf.output != nil && ui.Button(c, i18n.T("word.compare.browse")).Clicked() {
							path, err := s.pdf.output(d.title, filepath.Base(d.destinationSignal().Peek()), false)
							if err == nil && path != "" {
								d.destinationSignal().Set(path)
							}
						}
					})
				}, layout.Pad(16), layout.Gap(9))
			}, OnOK: func() bool {
				if !d.busy {
					s.startPDFConversion(v)
				}
				return false
			}}, &d.open)
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.convert.conversionComplete"), Width: 400, Centered: true, OK: i18n.T("shell.protection.open"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					s.pdfDialogNote(c, fmt.Sprintf(i18n.T("pdf.convert.wasSavedOpenItNow"), filepath.Base(d.output)))
				}, layout.Pad(16))
			},
			OnOK: func() bool { s.OpenPaths([]string{d.output}); return true }}, &d.finished)
	})
}

func (s *Shell) startPDFConversion(v *pdfDocument) {
	d := &v.conversion
	var pages []int
	switch d.rangeModeSignal().Peek() {
	case i18n.T("word.watermark.currentPage"):
		pages = []int{v.Current}
	case i18n.T("word.print.custom"):
		for _, page := range parsePDFRange(d.pageRangeSignal().Peek(), len(v.Sizes)) {
			pages = append(pages, page-1)
		}
		if len(pages) == 0 {
			widget.Toast(i18n.T("pdf.annot.invalidPageRange"))
			return
		}
	}
	path := strings.TrimSpace(d.destinationSignal().Peek())
	if path == "" {
		widget.Toast(i18n.T("pdf.convert.chooseASaveLocation"))
		return
	}
	format := strings.ToLower(d.imageFormatSignal().Peek())
	ext := pdfConversionFormats()[d.format][1]
	if d.format == convert.Images {
		ext = format
	}
	if !strings.EqualFold(filepath.Ext(path), "."+ext) {
		path = strings.TrimSuffix(path, filepath.Ext(path)) + "." + ext
	}
	if samePDFPath(path, s.ws.Active().Path) || s.ws.FindPath(path) != nil {
		widget.Toast(i18n.T("shell.ofd.chooseADifferentSaveLocation"))
		return
	}
	dpi, _ := strconv.Atoi(d.dpiSignal().Peek())
	opt := convert.Options{Kind: d.format, Pages: pages, DPI: dpi, ImageFormat: format,
		Flowing: d.modeSignal().Peek() == i18n.T("pdf.convert.flowingTextEasierToEdit"), WholePage: d.modeSignal().Peek() == i18n.T("pdf.convert.fullPageOneWorksheetPerPage"), Overlay: d.overlaySignal().Peek(), LongImage: d.longImageSignal().Peek()}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel, d.busy, d.progress = cancel, true, i18n.T("shell.ai.converting")
	post := s.pdf.post
	if post == nil {
		post = func(f func()) { f() }
	}
	update := func(message string) { post(func() { d.progress = message }) }
	opt.Progress = func(i, total int) { update(fmt.Sprintf(i18n.T("pdf.convert.convertingPage"), i, total)) }
	recognize := d.recognizeSignal().Peek()
	var source engine.Doc
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		source, err = engine.CopyDocument(ctx, doc)
		return err
	}); err != nil {
		cancel()
		d.busy, d.cancel = false, nil
		widget.Toast(err.Error())
		return
	}
	work := func() {
		defer cancel()
		defer source.Close()
		var files []string
		err := func(doc engine.Doc) error {
			if recognize && opt.Kind != convert.Images {
				recognized, err := s.scanPDFForConversion(ctx, doc, pages, update)
				if err != nil {
					return err
				}
				if recognized != nil {
					defer recognized.Close()
					doc = recognized
				}
			}
			var err error
			files, err = convert.Convert(ctx, doc, path, opt)
			return err
		}(source)
		post(func() {
			d.busy, d.cancel = false, nil
			if v.closed {
				return
			}
			if err != nil {
				widget.Toast(err.Error())
				return
			}
			d.open = false
			if len(files) > 0 && (opt.Kind == convert.Word || opt.Kind == convert.Excel || opt.Kind == convert.PowerPoint) {
				d.output, d.finished = files[0], true
			}
			widget.Toast(i18n.T("pdf.convert.conversionComplete"))
		})
	}
	if s.pdf.post == nil {
		work()
	} else {
		go work()
	}
}
