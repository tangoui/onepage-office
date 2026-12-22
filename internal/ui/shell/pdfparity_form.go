package shell

import (
	"context"
	"image/color"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/form"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

type pdfFormView struct {
	open, highlight, autoExpand bool
	data                        *form.FormGroup
	draft                       pdfFillDraft
	bounds                      [][]engine.Rect
	revision                    int
}

// pdfFillDraft keeps the values editable until the form is submitted.
type pdfFillDraft struct {
	text  []*ui.Signal[form.TextField]
	date  []*ui.Signal[form.DateField]
	check []*ui.Signal[form.CheckBox]
	radio []*ui.Signal[form.RadioButtonGroup]
	combo []*ui.Signal[form.ComboBox]
	list  []*ui.Signal[form.ListBox]
}

func pdfFillFields[T any](fields []*T) []*ui.Signal[T] {
	drafts := make([]*ui.Signal[T], len(fields))
	for i, field := range fields {
		drafts[i] = ui.NewSignal(*field)
	}
	return drafts
}

func pdfSubmittedFields[T any](drafts []*ui.Signal[T]) []*T {
	fields := make([]*T, len(drafts))
	for i, draft := range drafts {
		field := draft.Peek()
		fields[i] = &field
	}
	return fields
}

func newPDFFillDraft(f form.Form) pdfFillDraft {
	return pdfFillDraft{
		text: pdfFillFields(f.TextFields), date: pdfFillFields(f.DateFields),
		check: pdfFillFields(f.CheckBoxes), radio: pdfFillFields(f.RadioButtonGroups),
		combo: pdfFillFields(f.ComboBoxes), list: pdfFillFields(f.ListBoxes),
	}
}

func (d pdfFillDraft) submission(data *form.FormGroup) *form.FormGroup {
	result := *data
	result.Forms = slices.Clone(data.Forms)
	f := &result.Forms[0]
	f.TextFields = pdfSubmittedFields(d.text)
	f.DateFields = pdfSubmittedFields(d.date)
	f.CheckBoxes = pdfSubmittedFields(d.check)
	f.RadioButtonGroups = pdfSubmittedFields(d.radio)
	f.ComboBoxes = pdfSubmittedFields(d.combo)
	f.ListBoxes = pdfSubmittedFields(d.list)
	return &result
}

func (s *Shell) registerPDFFormFilling(add func(command.Command)) {
	add(command.Command{ID: "pd:form-fill", Label: i18n.T("pdf.parity.formFill"), Enabled: s.pdfEditable,
		Run: func(string) {
			v := s.activePDF()
			err := v.Session.WithDoc(func(doc engine.Doc) error {
				var err error
				v.formView.data, err = engine.ReadFillableForm(context.Background(), doc)
				return err
			})
			if err != nil || v.formView.data == nil || len(v.formView.data.Forms) == 0 {
				widget.Toast(i18n.T("pdf.parity.noFillableForm"))
				return
			}
			if v.formView.autoExpand {
				s.flags["pdfSide"] = true
				v.SideTab = 0
			}
			v.formView.draft = newPDFFillDraft(v.formView.data.Forms[0])
			v.formView.open = true
		}})
	add(command.Command{ID: "pd:form-highlight", Label: i18n.T("pdf.parity.formHighlight"), Enabled: s.pdfEditable,
		Run: func(string) {
			v := s.activePDF()
			v.formView.highlight = !v.formView.highlight
		}, Checked: func() bool { return s.pdfEditable() && s.activePDF().formView.highlight }})
}

func (s *Shell) drawPDFFormFilling(c *ui.Context, v *pdfDocument) {
	d := &v.formView
	if !d.open {
		return
	}
	f := &d.draft
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.parity.formFill"), Width: 530, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Scroll(c, func() {
				ui.Column(c, func() {
					for _, draft := range f.text {
						field := draft.Peek()
						title := pdfFieldName(field.AltName, field.Name, field.ID)
						ui.Key(c, "text/"+field.ID, func() {
							s.pdfFormRow(c, title, func() {
								if field.Multiline {
									ui.TextArea(c, ui.Field(draft, func(v *form.TextField) *string { return &v.Value })).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1), layout.H(72)).Changed()
								} else {
									ui.Input(c, ui.Field(draft, func(v *form.TextField) *string { return &v.Value })).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1)).Changed()
								}
							})
						})
					}
					for _, draft := range f.date {
						field := draft.Peek()
						title := pdfFieldName(field.AltName, field.Name, field.ID)
						ui.Key(c, "date/"+field.ID, func() {
							s.pdfFormRow(c, title, func() {
								ui.Input(c, ui.Field(draft, func(v *form.DateField) *string { return &v.Value })).Placeholder(field.Format).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1)).Changed()
							})
						})
					}
					for _, draft := range f.check {
						field := draft.Peek()
						ui.Key(c, "check/"+field.ID, func() {
							ui.Checkbox(c, pdfFieldName(field.AltName, field.Name, field.ID), ui.Field(draft, func(v *form.CheckBox) *bool { return &v.Value })).Disabled(field.Locked).Changed()
						})
					}
					for _, draft := range f.radio {
						field := draft.Peek()
						s.drawPDFFormSelect(c, "radio/"+field.ID, pdfFieldName(field.AltName, field.Name, field.ID), ui.Field(draft, func(v *form.RadioButtonGroup) *string { return &v.Value }), field.Options, field.Locked)
					}
					for _, draft := range f.combo {
						field := draft.Peek()
						if field.Editable {
							title := pdfFieldName(field.AltName, field.Name, field.ID)
							ui.Key(c, "combo/"+field.ID, func() {
								s.pdfFormRow(c, title, func() {
									ui.Input(c, ui.Field(draft, func(v *form.ComboBox) *string { return &v.Value })).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1)).Changed()
								})
							})
						} else {
							s.drawPDFFormSelect(c, "combo/"+field.ID, pdfFieldName(field.AltName, field.Name, field.ID), ui.Field(draft, func(v *form.ComboBox) *string { return &v.Value }), field.Options, field.Locked)
						}
					}
					for _, draft := range f.list {
						field := draft.Peek()
						title := pdfFieldName(field.AltName, field.Name, field.ID)
						ui.Key(c, "list/"+field.ID, func() {
							s.pdfFormRow(c, title, func() {
								if field.Multi {
									ui.MultiSelect(c, ui.Field(draft, func(v *form.ListBox) *[]string { return &v.Values }), ui.Opts(field.Options...)).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1)).Changed()
									return
								}
								value := ""
								if len(field.Values) != 0 {
									value = field.Values[0]
								}
								selection := controlDraft(c, "pdf-list-selection", value)
								if ui.Select(c, selection, ui.Opts(field.Options...)).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1)).Changed() {
									ui.Field(draft, func(v *form.ListBox) *[]string { return &v.Values }).Set([]string{selection.Peek()})
								}
							})
						})
					}
				}, layout.Pad(16), layout.Gap(8))
			}, layout.H(300))
		}, OnOK: func() bool {
			return s.runPDFRewrite(v, i18n.T("pdf.parity.formFilled"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.FillPDFForm(ctx, doc, d.draft.submission(d.data))
			})
		}}, &d.open)
}

func (s *Shell) drawPDFFormChoice(c *ui.Context, key, title string, value *string, choices []string, locked bool) {
	ui.Key(c, key, func() {
		s.pdfFormRow(c, title, func() {
			bindField(c, value, func(signal *ui.Signal[string]) *ui.SelectW {
				// TODO(signals-field)
				return ui.Select(c, signal, ui.Opts(choices...)).A11yLabel(title).Disabled(locked).Layout(layout.Grow(1))
			})
		})
	})
}

func (s *Shell) drawPDFFormSelect(c *ui.Context, key, title string, value *ui.Signal[string], choices []string, locked bool) {
	ui.Key(c, key, func() {
		s.pdfFormRow(c, title, func() {
			ui.Select(c, value, ui.Opts(choices...)).A11yLabel(title).Disabled(locked).Layout(layout.Grow(1)).Changed()
		})
	})
}

func pdfFieldName(alt, name, id string) string {
	if alt != "" {
		return alt
	}
	if name != "" {
		return name
	}
	return id
}

func (s *Shell) preparePDFFormHighlight(v *pdfDocument) {
	d := &v.formView
	if !d.highlight || d.bounds != nil && d.revision == v.Revision {
		return
	}
	err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		d.bounds, err = engine.PDFFormBounds(context.Background(), doc)
		return err
	})
	d.revision = v.Revision
	if err != nil {
		d.highlight = false
		s.pdfDialogError(err)
	}
}

func paintPDFFormHighlight(l *paint.List, d pdfFormView, box pdfview.PageBox, r geom.Rect) {
	if d.highlight && box.Index < len(d.bounds) {
		for _, field := range d.bounds[box.Index] {
			l.Fill(box.DisplayRect(r, field), geom.Rad(0), color.NRGBA{R: 70, G: 134, B: 238, A: 50})
		}
	}
}
