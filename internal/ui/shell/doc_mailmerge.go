package shell

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/mailmerge"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type wordMailMerge struct {
	source  string
	data    *mailmerge.Recipients
	matches []int
	index   int
	preview string
	form    *ui.Signal[wordMailMergeFormValues]
}

type wordMailMergeFormValues struct {
	open   bool
	path   string
	field  string
	filter string
	query  string
}

func (d *wordMailMerge) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *wordMailMergeFormValues) *bool { return &v.open })
}

func (d *wordMailMerge) pathSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordMailMergeFormValues) *string { return &v.path })
}

func (d *wordMailMerge) fieldSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordMailMergeFormValues) *string { return &v.field })
}

func (d *wordMailMerge) filterSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordMailMergeFormValues) *string { return &v.filter })
}

func (d *wordMailMerge) querySignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordMailMergeFormValues) *string { return &v.query })
}

func (s *Shell) bindWordMailMerge(app *tango.App, parent *tango.Surface) {
	s.docSave.mergePick = func() (string, error) {
		files, err := dialog.Open(app, dialog.FileOptions{
			Parent: parent, Title: i18n.T("m6d.selectRecipients"), Filters: []dialog.FileFilter{
				{Name: i18n.T("m6d.recipientFiles"), Patterns: []string{"*.xlsx", "*.xls", "*.csv", "*.ods"}},
			},
		})
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", dialog.ErrCanceled
		}
		return files[0], nil
	}
}

func (s *Shell) registerWordMailMerge(add func(command.Command)) {
	add(command.Command{ID: "d:merge", Label: i18n.T("m6d.mailMerge"), Enabled: s.wordReady,
		Run: func(string) { s.activeDocument().merge.openSignal().Set(true) }})
}

func (s *Shell) pickMailMergeSource(v *wordDocument) {
	if s.docSave.mergePick == nil {
		return
	}
	name, err := s.docSave.mergePick()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	s.loadMailMergeSource(v, name)
}

func (s *Shell) loadMailMergeSource(v *wordDocument, name string) {
	data, err := mailmerge.Open(context.Background(), name, "")
	if err != nil {
		widget.Toast(i18n.T("m6d.recipientReadError"))
		return
	}
	v.merge = wordMailMerge{source: name, data: data, form: ui.NewSignal(wordMailMergeFormValues{open: true, path: name, field: data.Fields[0]})}
	v.merge.refilter()
	v.merge.updatePreview(v.editor.Document)
}

func (d *wordMailMerge) refilter() {
	d.matches = d.data.Filter(d.filterSignal().Peek(), d.querySignal().Peek())
	d.index = 0
}

func (d *wordMailMerge) updatePreview(template *docx.Document) {
	d.preview = ""
	if len(d.matches) == 0 {
		return
	}
	record := d.data.Records[d.matches[d.index]]
	copy, err := template.MergeRecords(context.Background(), []map[string]string{record})
	if err != nil {
		d.preview = i18n.T("m6d.recipientReadError")
		return
	}
	var paragraphs []string
	for _, block := range copy.Body {
		if p, ok := block.(*docx.Paragraph); ok && p.Text() != "" {
			paragraphs = append(paragraphs, p.Text())
		}
		if len(paragraphs) == 5 {
			break
		}
	}
	d.preview = strings.Join(paragraphs, "\n")
}

func (s *Shell) drawWordMailMerge(c *ui.Context, v *wordDocument) {
	d := &v.merge
	if !d.openSignal().Get(c) {
		return
	}
	modalControl := widget.Modal(c, d.openSignal(), i18n.T("m6d.mailMerge"))
	modal := modalControl.Centered().Width(590).MaskClosable(false).
		CancelText(i18n.T("pdf.print.cancel")).OkText(i18n.T("m6d.done")).Body(func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				if ui.Button(c, i18n.T("m6d.selectRecipients")).Clicked() {
					s.pickMailMergeSource(v)
					widget.Changed(c)
				}
				if d.source != "" {
					label(c, filepath.Base(d.source), 13, s.palette().Ink2).Ellipsis().Layout(layout.MinW(0), layout.Grow(1))
				}
			}, layout.Gap(10), layout.Middle())
			ui.Row(c, func() {
				ui.Input(c, d.pathSignal()).Placeholder(i18n.T("m6d.recipientPath")).A11yLabel(i18n.T("m6d.recipientPath")).
					Layout(layout.Grow(1), layout.MinW(0)).Changed()
				if ui.Button(c, i18n.T("m6d.loadRecipients")).Disabled(strings.TrimSpace(d.pathSignal().Peek()) == "").Clicked() {
					s.loadMailMergeSource(v, strings.TrimSpace(d.pathSignal().Peek()))
					widget.Changed(c)
				}
			}, layout.Gap(8), layout.Middle())
			if d.data == nil {
				return
			}
			s.drawWordMergeFields(c, v)
			s.drawWordMergePreview(c, v)
			ui.Row(c, func() {
				for i, title := range []string{i18n.T("m6d.mergeNewDoc"), i18n.T("m6d.mergeSeparate"), i18n.T("m6d.mergePDF")} {
					if ui.Button(c, title).Disabled(len(d.matches) == 0).Clicked() {
						s.finishWordMailMerge(v, i)
						widget.Changed(c)
					}
				}
			}, layout.Gap(6))
		}, layout.Gap(10))
	})
	if modal.Ok() {
		d.openSignal().Set(false)
	}
}

func (s *Shell) drawWordMergeFields(c *ui.Context, v *wordDocument) {
	d := &v.merge
	fields := wordOptions(d.data.Fields, nil)
	ui.Row(c, func() {
		ui.Select(c, d.fieldSignal(), fields).A11yLabel(i18n.T("m6d.mergeField")).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		if ui.Button(c, i18n.T("m6d.insertMergeField")).Disabled(v.editor.Document.Settings.ReadOnly).Clicked() {
			v.editor.InsertInline(docx.NewMergeField(d.fieldSignal().Peek(), v.editor.CurrentFont()))
			s.wordChanged(v)
			d.updatePreview(v.editor.Document)
			widget.Changed(c)
		}
	}, layout.Gap(8))
	ui.Row(c, func() {
		opts := append([]ui.Option{{Value: "", Label: i18n.T("m6d.allFields")}}, fields...)
		fieldChanged := ui.Select(c, d.filterSignal(), opts).A11yLabel(i18n.T("m6d.filterField")).Layout(layout.W(178)).Changed()
		queryChanged := ui.Input(c, d.querySignal()).Placeholder(i18n.T("m6d.filterRecipients")).A11yLabel(i18n.T("m6d.filterRecipients")).
			Layout(layout.Grow(1), layout.MinW(0)).Changed()
		if fieldChanged || queryChanged {
			d.refilter()
			d.updatePreview(v.editor.Document)
			widget.Changed(c)
		}
	}, layout.Gap(8))
}

func (s *Shell) drawWordMergePreview(c *ui.Context, v *wordDocument) {
	d := &v.merge
	ui.Row(c, func() {
		change := func(step int) {
			d.index += step
			d.updatePreview(v.editor.Document)
			widget.Changed(c)
		}
		if ui.Button(c, i18n.T("ribbon.toolbar.previous")).Disabled(d.index == 0).Clicked() {
			change(-1)
		}
		count := len(d.matches)
		label(c, fmt.Sprintf(i18n.T("m6d.recipientNumber"), min(d.index+1, count), count), 13, s.palette().Ink2)
		if ui.Button(c, i18n.T("ribbon.toolbar.next")).Disabled(d.index+1 >= count).Clicked() {
			change(1)
		}
	}, layout.Gap(8), layout.Middle())
	ui.Scroll(c, func() {
		if len(d.matches) == 0 {
			label(c, i18n.T("m6d.noRecipients"), 13, s.palette().Ink2)
			return
		}
		record := d.data.Records[d.matches[d.index]]
		for _, field := range d.data.Fields {
			ui.Row(c, func() {
				label(c, field, 13, s.palette().Ink).Ellipsis().Layout(layout.W(140))
				label(c, record[field], 13, s.palette().Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
			}, layout.Gap(10))
		}
		if d.preview != "" {
			ui.Div(c, layout.H(1)).Bg(s.palette().Line)
			for _, line := range strings.Split(d.preview, "\n") {
				label(c, line, 13, s.palette().Ink).Ellipsis().Layout(layout.MinW(0))
			}
		}
	}, layout.H(144), layout.Pad(10), layout.Gap(5)).Label(i18n.T("m6d.mergePreview")).Bg(s.palette().Panel2)
}

func (s *Shell) finishWordMailMerge(v *wordDocument, choice int) {
	d := &v.merge
	if d.data == nil || len(d.matches) == 0 {
		return
	}
	ctx := context.Background()
	var records []map[string]string
	for _, index := range d.matches {
		records = append(records, d.data.Records[index])
	}
	template := v.editor.Document
	if choice == 0 {
		out, err := template.MergeRecords(ctx, records)
		if err != nil {
			widget.Toast(i18n.T("m6d.mergeFailed"))
			return
		}
		tab := s.ws.New(kind.DOC)
		tab.Payload, tab.Dirty = newWordDocumentFor(out), true
		d.openSignal().Set(false)
		return
	}
	if s.pdf.output == nil {
		return
	}
	combinedPDF := choice == 2
	title := i18n.T("m6d.mergeSeparate")
	if combinedPDF {
		title = i18n.T("m6d.mergePDF")
	}
	name, err := s.pdf.output(title, i18n.T("m6d.mergedFilename")+".pdf", !combinedPDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if combinedPDF {
		if !strings.EqualFold(filepath.Ext(name), ".pdf") {
			name += ".pdf"
		}
		var out *docx.Document
		out, err = template.MergeRecords(ctx, records)
		if err == nil {
			tab := &workspace.Doc{Kind: kind.DOC, Payload: newWordDocumentFor(out)}
			_, err = s.writeOfficePDFDocument(ctx, tab, name)
		}
	} else {
		err = mailmerge.SaveSeparate(ctx, template, records, name, i18n.T("m6d.mergedFilename"))
	}
	if err != nil {
		widget.Toast(i18n.T("m6d.mergeFailed"))
		return
	}
	widget.Toast(i18n.T("m6d.mergeWritten"))
	d.openSignal().Set(false)
}
