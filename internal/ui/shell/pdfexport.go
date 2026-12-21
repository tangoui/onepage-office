package shell

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/widget"
)

var pdfExportFormats = i18n.ByLocale(func() []string {
	return []string{i18n.T("pdf.export.plainTextSummary"), i18n.T("pdf.export.markdownForAi"), i18n.T("pdf.export.fdfForImportingIntoOtherPdfApps"), i18n.T("pdf.export.excelSpreadsheet")}
})

func pdfAnnotationSummary(items []pdfAnnotation, markdown bool) string {
	var entries []string
	for _, a := range items {
		row := fmt.Sprintf(i18n.T("pdf.export.page"), a.page+1, pdfAnnotLabels()[a.Type], a.Author)
		if markdown {
			row = "### " + row
		}
		if a.Contents != "" {
			label := i18n.T("pdf.export.comment")
			if a.Type == "highlight" || a.Type == "underline" || a.Type == "strike" {
				label = i18n.T("pdf.advanced.originalText")
			}
			row += "\n  " + label + "：" + a.Contents
		}
		if a.Comment != "" {
			row += i18n.T("pdf.export.comment2") + a.Comment
		}
		entries = append(entries, row)
	}
	return strings.Join(entries, "\n\n")
}

func pdfAnnotationWorkbook(items []pdfAnnotation) ([]byte, error) {
	out := excelize.NewFile()
	defer out.Close()
	if err := out.SetSheetName("Sheet1", i18n.T("ribbon.toolbar.comment")); err != nil {
		return nil, err
	}
	row := []any{i18n.T("ribbon.toolbar.pageNumber"), i18n.T("pdf.export.type"), i18n.T("shell.properties.author"), i18n.T("word.insert.content"), i18n.T("pdf.export.comment")}
	if err := out.SetSheetRow(i18n.T("ribbon.toolbar.comment"), "A1", &row); err != nil {
		return nil, err
	}
	for i, a := range items {
		row := []any{a.page + 1, pdfAnnotLabels()[a.Type], a.Author, a.Contents, a.Comment}
		if err := out.SetSheetRow(i18n.T("ribbon.toolbar.comment"), fmt.Sprintf("A%d", i+2), &row); err != nil {
			return nil, err
		}
	}
	data, err := out.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func (s *Shell) drawPDFExport(c *ui.Context, v *pdfDocument) {
	if !v.exportOpen {
		return
	}
	formats := pdfExportFormats()
	choices := formats
	if !s.aiEnabled() {
		choices = []string{formats[0], formats[2], formats[3]}
	}
	if v.exportFormat == "" || !s.aiEnabled() && v.exportFormat == formats[1] {
		v.exportFormat = formats[0]
	}
	format := v.exportFormat
	copyText := format == formats[0] || format == formats[1]
	ok := i18n.T("shell.commands.save")
	if copyText {
		ok = i18n.T("ribbon.toolbar.copy")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.exportComments"), OK: ok,
		Body: func(c *ui.Context, _ int) {
			ui.Row(c, func() {
				label(c, i18n.T("ribbon.toolbar.format"), 13, s.palette().Ink2)
				bindField(c, &v.exportFormat, func(signal *ui.Signal[string]) *ui.SelectW {
					// TODO(signals-field)
					return ui.Select(c, signal, ui.Opts(choices...)).A11yLabel(i18n.T("pdf.export.exportFormat"))
				})
			}, layout.Gap(8), layout.Middle(), layout.PadVH(10, 16))
			preview := pdfAnnotationSummary(v.annotations, format == formats[1])
			if preview == "" {
				preview = i18n.T("pdf.export.noComments")
			}
			bindField(c, &preview, func(signal *ui.Signal[string]) *ui.TextAreaW {
				// TODO(signals-field)
				return ui.TextArea(c, signal).A11yLabel(i18n.T("pdf.export.commentPreview")).ReadOnly().Layout(layout.H(240), layout.Margin(geom.VH(12, 16)))
			})
		}, OnOK: func() bool {
			if copyText {
				c.Window().WriteClipboard(pdfAnnotationSummary(v.annotations, format == formats[1]))
				widget.Toast(fmt.Sprintf(i18n.T("pdf.export.copiedComments"), len(v.annotations)))
				return true
			}
			return s.savePDFAnnotationExport(v, format == formats[2])
		},
	}, &v.exportOpen)
}

func (s *Shell) savePDFAnnotationExport(v *pdfDocument, fdf bool) bool {
	if s.pdf.exportOutput == nil {
		return false
	}
	ext := ".xlsx"
	if fdf {
		ext = ".fdf"
	}
	d := s.ws.Active()
	name := strings.TrimSuffix(d.Title, filepath.Ext(d.Title)) + i18n.T("pdf.export.comments") + ext
	path, err := s.pdf.exportOutput(name, ext)
	if err != nil {
		s.pdfDialogError(err)
		return false
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	ctx := context.Background()
	var raw []byte
	if fdf {
		err = v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			raw, err = engine.ExportFDF(ctx, doc)
			return err
		})
	} else {
		raw, err = pdfAnnotationWorkbook(v.annotations)
	}
	if err == nil {
		err = atomicfile.Write(ctx, path, func(w io.Writer) error { _, err := w.Write(raw); return err })
	}
	if err != nil {
		widget.Toast(err.Error())
		return false
	}
	widget.Toast(i18n.T("shell.ai.savedAs") + filepath.Base(path))
	return true
}
