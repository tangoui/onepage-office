package shell

import (
	"context"
	"image/color"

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
	bounds                      [][]engine.Rect
	revision                    int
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
	f := &d.data.Forms[0]
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.parity.formFill"), Width: 530, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Scroll(c, func() {
				ui.Column(c, func() {
					for _, field := range f.TextFields {
						title := pdfFieldName(field.AltName, field.Name, field.ID)
						ui.Key(c, "text/"+field.ID, func() {
							s.pdfFormRow(c, title, func() {
								if field.Multiline {
									bindField(c, &field.Value, func(signal *ui.Signal[string]) *ui.TextAreaW {
										// TODO(signals-field)
										return ui.TextArea(c, signal).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1), layout.H(72))
									})
								} else {
									bindField(c, &field.Value, func(signal *ui.Signal[string]) *ui.InputW {
										// TODO(signals-field)
										return ui.Input(c, signal).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1))
									})
								}
							})
						})
					}
					for _, field := range f.DateFields {
						title := pdfFieldName(field.AltName, field.Name, field.ID)
						ui.Key(c, "date/"+field.ID, func() {
							s.pdfFormRow(c, title, func() {
								bindField(c, &field.Value, func(signal *ui.Signal[string]) *ui.InputW {
									// TODO(signals-field)
									return ui.Input(c, signal).Placeholder(field.Format).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1))
								})
							})
						})
					}
					for _, field := range f.CheckBoxes {
						ui.Key(c, "check/"+field.ID, func() {
							bindField(c, &field.Value, func(signal *ui.Signal[bool]) *ui.CheckboxW {
								// TODO(signals-field)
								return ui.Checkbox(c, pdfFieldName(field.AltName, field.Name, field.ID), signal).Disabled(field.Locked)
							})
						})
					}
					for _, field := range f.RadioButtonGroups {
						s.drawPDFFormChoice(c, "radio/"+field.ID, pdfFieldName(field.AltName, field.Name, field.ID), &field.Value, field.Options, field.Locked)
					}
					for _, field := range f.ComboBoxes {
						if field.Editable {
							title := pdfFieldName(field.AltName, field.Name, field.ID)
							ui.Key(c, "combo/"+field.ID, func() {
								s.pdfFormRow(c, title, func() {
									bindField(c, &field.Value, func(signal *ui.Signal[string]) *ui.InputW {
										// TODO(signals-field)
										return ui.Input(c, signal).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1))
									})
								})
							})
						} else {
							s.drawPDFFormChoice(c, "combo/"+field.ID, pdfFieldName(field.AltName, field.Name, field.ID), &field.Value, field.Options, field.Locked)
						}
					}
					for _, field := range f.ListBoxes {
						title := pdfFieldName(field.AltName, field.Name, field.ID)
						ui.Key(c, "list/"+field.ID, func() {
							s.pdfFormRow(c, title, func() {
								if field.Multi {
									bindField(c, &field.Values, func(signal *ui.Signal[[]string]) *ui.MultiSelectW {
										// TODO(signals-field)
										return ui.MultiSelect(c, signal, ui.Opts(field.Options...)).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1))
									})
									return
								}
								value := ""
								if len(field.Values) != 0 {
									value = field.Values[0]
								}
								if bindField(c, &value, func(signal *ui.Signal[string]) *ui.SelectW {
									// TODO(signals-field)
									return ui.Select(c, signal, ui.Opts(field.Options...)).A11yLabel(title).Disabled(field.Locked).Layout(layout.Grow(1))
								}).Changed() {
									field.Values = []string{value}
								}
							})
						})
					}
				}, layout.Pad(16), layout.Gap(8))
			}, layout.H(300))
		}, OnOK: func() bool {
			return s.runPDFRewrite(v, i18n.T("pdf.parity.formFilled"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.FillPDFForm(ctx, doc, d.data)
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
