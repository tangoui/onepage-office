package shell

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"io"
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/ui/widget"
)

const formPageWidth, formPageHeight = 595.28, 841.89
const fieldsPerFormPage = 9
const maxFormFields = fieldsPerFormPage * 6

type formDesignField struct {
	id    int
	label string
	kind  ops.FormFieldType
}

type formDesigner struct {
	open       bool
	fields     []formDesignField
	serial     int
	page       int
	titleState *ui.Signal[string]
}

func (d *formDesigner) titleSignal() *ui.Signal[string] {
	return formSignal(&d.titleState)
}

func formFieldKind(k ops.FormFieldType) string {
	switch k {
	case ops.FormCheckbox:
		return i18n.T("addons.checkbox")
	case ops.FormMultiline:
		return i18n.T("addons.multiline")
	default:
		return i18n.T("addons.textField")
	}
}

func (s *Shell) openFormDesigner() {
	f := &s.formDesigner
	if f.titleSignal().Peek() == "" && f.serial == 0 {
		f.titleSignal().Set(i18n.T("addons.untitledForm"))
		f.add(ops.FormText)
	}
	f.open = true
}

func (v *formDesigner) add(kind ops.FormFieldType) {
	v.serial++
	v.fields = append(v.fields, formDesignField{v.serial, formFieldKind(kind), kind})
	v.page = (len(v.fields) - 1) / fieldsPerFormPage
}

func (v formDesigner) positionedFields() []ops.FormField {
	result := make([]ops.FormField, 0, len(v.fields))
	for i, field := range v.fields {
		width, height := 485.0, 27.0
		switch field.kind {
		case ops.FormCheckbox:
			width, height = 18, 18
		case ops.FormMultiline:
			height = 43
		}
		result = append(result, ops.FormField{
			ID: fmt.Sprintf("field_%d", field.id), Label: strings.TrimSpace(field.label), Type: field.kind,
			Page: i/fieldsPerFormPage + 1, X: 54, Y: formPageHeight - 113 - float64(i%fieldsPerFormPage)*76 - height,
			Width: width, Height: height,
		})
	}
	return result
}

func paintFormPage(l *paint.List, r geom.Rect, title string, fields []ops.FormField, widgets bool) {
	sc := r.W / formPageWidth
	box := func(x, y, w, h float32) geom.Rect { return geom.R(r.X+x*sc, r.Y+y*sc, w*sc, h*sc) }
	ink := color.NRGBA{R: 29, G: 33, B: 41, A: 255}
	stroke := color.NRGBA{R: 154, G: 169, B: 189, A: 255}
	fieldFill := color.NRGBA{R: 246, G: 248, B: 251, A: 255}
	l.Fill(r, geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	draw := func(value string, x, y, size float32, weight text.Weight) {
		shaped := text.Shape(value, text.Style{Size: size * sc, Weight: weight}, text.Options{MaxWidth: 485 * sc, MaxLines: 1, Ellipsis: true})
		l.Glyphs(geom.Pt(r.X+x*sc, r.Y+y*sc), shaped.Glyphs, ink)
	}
	draw(title, 54, 36, 26, 700)
	l.Fill(box(54, 76, 485, 1), geom.Rad(0), stroke)
	for _, field := range fields {
		x, y := float32(field.X), float32(formPageHeight-field.Y-field.Height)
		if field.Type == ops.FormCheckbox {
			draw(field.Label, x+28, y, 13, 400)
		} else {
			draw(field.Label, x, y-20, 13, 600)
		}
		if widgets {
			bounds := box(x, y, float32(field.Width), float32(field.Height))
			l.Fill(bounds, geom.Rad(0), fieldFill)
			l.Stroke(bounds, geom.Rad(0), max(1, sc), stroke)
		}
	}
}

func writeDesignedForm(ctx context.Context, out io.Writer, v formDesigner) error {
	fields := v.positionedFields()
	if len(fields) == 0 {
		return i18n.Error("addons.addFormField")
	}
	size := geom.Size{W: formPageWidth, H: formPageHeight}
	var pages []wordPrintFrame
	for page := range slices.Chunk(fields, fieldsPerFormPage) {
		frame := wordPrintFrame{size: size}
		paintFormPage(&frame.list, geom.R(0, 0, size.W, size.H), v.titleSignal().Peek(), page, false)
		pages = append(pages, frame)
	}
	base, err := buildWordPrintPDF(ctx, pages, false)
	if err != nil {
		return err
	}
	return ops.WriteForm(ctx, bytes.NewReader(base), out, fields)
}

func (s *Shell) drawFormDesigner(c *ui.Context) {
	v := &s.formDesigner
	if !v.open {
		return
	}
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("addons.formDesigner"), OK: i18n.T("shell.filemenu.exportAsPdf"), Width: 860,
		Body: func(c *ui.Context, _ int) {
			ui.Row(c, func() {
				ui.Column(c, func() {
					name := i18n.T("addons.formTitle")
					label(c, name, 13, p.Ink2)
					ui.Input(c, v.titleSignal()).A11yLabel(name).Changed()
					ui.Row(c, func() {
						for _, kind := range []ops.FormFieldType{ops.FormText, ops.FormMultiline, ops.FormCheckbox} {
							ui.Key(c, kind, func() {
								s.diagramButton(c, formFieldKind(kind), len(v.fields) >= maxFormFields, func() { v.add(kind) })
							})
						}
					}, layout.Gap(6), layout.NoStretch())
					ui.Scroll(c, func() { s.drawFormFields(c, v) }, layout.Grow(1), layout.MinH(0), layout.Stretch())
				}, layout.W(366), layout.Pad(16), layout.Gap(9), layout.Stretch(), layout.Shrink(0)).Bg(p.Panel)
				ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
				s.drawFormPreview(c, v)
			}, layout.H(min(590, c.Size().H-180)), layout.Stretch())
		},
		OnOK: func() bool {
			s.exportDesignedForm(*v)
			return false
		},
	}, &v.open)
}

func (s *Shell) drawFormFields(c *ui.Context, v *formDesigner) {
	p := s.palette()
	remove := -1
	for i := range v.fields {
		field := &v.fields[i]
		ui.Key(c, field.id, func() {
			kindName := formFieldKind(field.kind)
			label(c, kindName, 11, p.Ink3)
			ui.Row(c, func() {
				name := i18n.T("addons.formFieldLabel", "number", i18n.FormatNumber(i+1))
				bindField(c, &field.label, func(signal *ui.Signal[string]) *ui.InputW {
					// TODO(signals-field)
					return ui.Input(c, signal).A11yLabel(name).Layout(layout.Grow(1), layout.MinW(0))
				})
				if ui.Button(c, i18n.T("ribbon.toolbar.delete")).Disabled(len(v.fields) == 1).Clicked() {
					remove = i
				}
			}, layout.Middle(), layout.Gap(6))
		})
	}
	if remove >= 0 {
		v.fields = slices.Delete(v.fields, remove, remove+1)
		v.page = min(v.page, (len(v.fields)-1)/fieldsPerFormPage)
		widget.Changed(c)
	}
}

func (s *Shell) drawFormPreview(c *ui.Context, v *formDesigner) {
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			label(c, i18n.T("ribbon.toolbar.printPreview"), 13, p.Ink2)
			ui.Div(c, layout.Grow(1))
			pages := max(1, (len(v.fields)+fieldsPerFormPage-1)/fieldsPerFormPage)
			if pages > 1 {
				s.diagramButton(c, i18n.T("addons.previousPage"), v.page == 0, func() { v.page-- })
				label(c, fmt.Sprintf("%d / %d", v.page+1, pages), 12, p.Ink2)
				s.diagramButton(c, i18n.T("addons.nextPage"), v.page+1 >= pages, func() { v.page++ })
			}
		}, layout.Middle(), layout.Gap(7), layout.Shrink(0))
		ui.Scroll(c, func() {
			fields := v.positionedFields()
			start := v.page * fieldsPerFormPage
			if start > len(fields) {
				return
			}
			fields = fields[start:min(start+fieldsPerFormPage, len(fields))]
			const width = 338
			ui.Div(c, layout.Size(width, width*formPageHeight/formPageWidth), layout.Shrink(0)).
				Paint(func(l *paint.List, r geom.Rect) { paintFormPage(l, r, v.titleSignal().Peek(), fields, true) }).Shadow(paperShadow())
		}, layout.Grow(1), layout.AlignItems(layout.AlignCenter), layout.MinH(0), layout.PadVH(4, 8))
	}, layout.Grow(1), layout.MinW(0), layout.Stretch(), layout.Pad(12), layout.Gap(8)).Bg(p.Desk)
}

func (s *Shell) exportDesignedForm(v formDesigner) {
	if s.diagramOutput == nil {
		return
	}
	if strings.TrimSpace(v.titleSignal().Peek()) == "" || slices.ContainsFunc(v.fields, func(f formDesignField) bool { return strings.TrimSpace(f.label) == "" }) {
		widget.Toast(i18n.T("addons.requiredFormLabels"))
		return
	}
	path, err := s.diagramOutput(i18n.T("shell.filemenu.exportAsPdf"), v.titleSignal().Peek()+".pdf", ".pdf")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if path == "" {
		return
	}
	if extension(path) != ".pdf" {
		path += ".pdf"
	}
	ctx := context.Background()
	if err := atomicfile.Write(ctx, path, func(w io.Writer) error { return writeDesignedForm(ctx, w, v) }); err != nil {
		widget.Toast(i18n.T("shell.ofd.couldnTExport") + err.Error())
		return
	}
	widget.Toast(i18n.T("addons.exported"))
}
