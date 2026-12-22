package shell

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfFormEditor struct {
	open               bool
	mode               string
	nextType           string
	font, textColor    *ui.Signal[string]
	background, border *ui.Signal[string]
	area               engine.Rect
	page               int
	err                string
	fields             []engine.PDFFieldWidget
	form               *ui.Signal[pdfFormEditorFormValues]
}

type pdfFormEditorFormValues struct {
	label     string
	fieldType string
	options   string
	target    string
	size      string
	width     string
}

func (d *pdfFormEditor) labelSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfFormEditorFormValues) *string { return &v.label })
}

func (d *pdfFormEditor) fieldTypeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfFormEditorFormValues) *string { return &v.fieldType })
}

func (d *pdfFormEditor) optionsSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfFormEditorFormValues) *string { return &v.options })
}

func (d *pdfFormEditor) targetSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfFormEditorFormValues) *string { return &v.target })
}

func (d *pdfFormEditor) sizeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfFormEditorFormValues) *string { return &v.size })
}

func (d *pdfFormEditor) widthSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfFormEditorFormValues) *string { return &v.width })
}

func (v *pdfDocument) pdfFieldEditor() *pdfFormEditor {
	d := &v.formEditor
	if formSignal(&d.font).Peek() == "" {
		formSignal(&d.font).Set("Helvetica")
		d.sizeSignal().Set("12")
		formSignal(&d.textColor).Set("#20242b")
		formSignal(&d.background).Set("#f6f8fb")
		formSignal(&d.border).Set("#9aa9bd")
		d.widthSignal().Set("1")
	}
	return d
}

func (s *Shell) registerPDFFormEditing(add func(command.Command)) {
	add(command.Command{ID: "pd:form-add", Label: i18n.T("pdf.parity.addField"), Enabled: s.pdfEditable,
		Run: func(string) {
			s.armPDFFormField(s.activePDF(), "text")
		}, Checked: func() bool { return s.pdfEditable() && pdfTool(s.activePDF()) == "addField" }})
	for _, action := range []struct{ mode, label string }{
		{"font", "ribbon.toolbar.font"},
		{"color", "ribbon.toolbar.fontColor"},
		{"background", "pdf.parity.fieldBackground"},
		{"border", "ribbon.toolbar.border"},
	} {
		add(command.Command{ID: "pd:form-style:" + action.mode, Label: i18n.T(action.label), Enabled: s.pdfEditable,
			Run: func(string) {
				s.openPDFFormStyle(s.activePDF(), action.mode)
			}})
	}
	add(command.Command{ID: "pd:form-exit", Label: i18n.T("pdf.dropdown.exitFormEditing"), Enabled: s.pdfEditable, Run: func(string) {
		v := s.activePDF()
		s.setPDFTool(v, "select")
		s.ws.Active().RibbonTab = "ribbon.tab.home"
	}})
}

func (s *Shell) armPDFFormField(v *pdfDocument, typ string) {
	v.pdfFieldEditor().nextType = typ
	v.advanced.editing = false
	s.setPDFTool(v, "addField")
}

func (s *Shell) openPDFFormStyle(v *pdfDocument, mode string) bool {
	d := v.pdfFieldEditor()
	{
		var nextPage int
		var nextTarget string
		var nextErr string
		nextPage, nextTarget, nextErr = v.Current, "", ""
		d.page = nextPage
		d.targetSignal().Set(nextTarget)
		d.err = nextErr
	}
	err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		d.fields, err = engine.PDFFields(context.Background(), doc, d.page)
		return err
	})
	if err != nil {
		widget.Toast(err.Error())
		return false
	}
	if len(d.fields) == 0 {
		widget.Toast(i18n.T("pdf.parity.noPageFields"))
		return false
	}
	d.chooseField(d.fields[0])
	d.mode, d.open = mode, true
	return true
}

func (s *Shell) pdfFormFieldMenu(v *pdfDocument) []widget.MenuItem {
	var items []widget.MenuItem
	for _, field := range []struct{ key, typ string }{
		{"addons.textField", "text"}, {"addons.checkbox", "checkbox"},
		{"pdf.parity.fieldRadio", "radio"}, {"pdf.parity.fieldCombo", "combo"},
		{"pdf.parity.fieldList", "list"}, {"pdf.parity.fieldButton", "button"},
		{"addons.multiline", "multiline"}, {"pdf.parity.fieldSignature", "signature"}, {"pdf.parity.fieldDate", "date"},
	} {
		items = append(items, widget.MenuItem{Label: i18n.T(field.key), Run: func() {
			s.armPDFFormField(v, field.typ)
		}})
	}
	return items
}

func (s *Shell) pdfFormColorMenu(v *pdfDocument, mode string) []widget.MenuItem {
	return []widget.MenuItem{
		{Label: i18n.T("pdf.dropdown.moreColors"), Icon: "fill", Run: func() { s.openPDFFormStyle(v, mode) }},
		{Label: i18n.T("pdf.dropdown.eyedropper"), Run: func() {
			s.armPDFColorSample(v, func(col color.NRGBA) {
				if !s.openPDFFormStyle(v, mode) {
					return
				}
				d := &v.formEditor
				value := fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
				switch mode {
				case "color":
					formSignal(&d.textColor).Set(value)
				case "background":
					formSignal(&d.background).Set(value)
				case "border":
					formSignal(&d.border).Set(value)
				}
			})
		}},
	}
}

func (s *Shell) armPDFColorSample(v *pdfDocument, apply func(color.NRGBA)) {
	s.setPDFTool(v, "select")
	v.colorSample = apply
	widget.Toast(i18n.T("pdf.dropdown.samplePageColor"))
}

func (s *Shell) samplePDFColor(v *pdfDocument, page int, x, y float32) {
	bitmap, key := s.pdfRaster(v, page)
	if bitmap != nil && !key.Clip.Empty() {
		point := image.Pt(int(x*float32(key.Width)), int(y*float32(key.Height)))
		if point.In(key.Clip) {
			s.finishPDFColorSample(v, bitmap.At(point.X-key.Clip.Min.X, point.Y-key.Clip.Min.Y))
			return
		}
		bitmap = nil
	}
	if bitmap == nil {
		if err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			bitmap, err = doc.Render(context.Background(), page, 1, engine.RenderOpt{Annotations: !v.HideAnnots})
			return err
		}); err != nil {
			widget.Toast(err.Error())
			return
		}
	}
	b := bitmap.Bounds()
	p := image.Pt(b.Min.X+int(x*float32(b.Dx())), b.Min.Y+int(y*float32(b.Dy())))
	if p.In(b) {
		s.finishPDFColorSample(v, bitmap.At(p.X, p.Y))
	}
}

func (s *Shell) finishPDFColorSample(v *pdfDocument, c color.Color) {
	apply := v.colorSample
	v.colorSample = nil
	apply(color.NRGBAModel.Convert(c).(color.NRGBA))
}

func (s *Shell) finishPDFFieldSelection(v *pdfDocument, g *pdfGesture) bool {
	if g.tool != "addField" {
		return false
	}
	area := pdfRect(g.start, g.end)
	if g.start == g.end {
		area.Max = engine.Point{X: area.Min.X + 160, Y: area.Min.Y + 24}
	}
	w, h := v.Sizes[g.page][0], v.Sizes[g.page][1]
	area.Min.X, area.Min.Y = max(0, area.Min.X), max(0, area.Min.Y)
	area.Max.X, area.Max.Y = min(w, area.Max.X), min(h, area.Max.Y)
	if area.Max.X-area.Min.X < 12 || area.Max.Y-area.Min.Y < 12 {
		return true
	}
	d := v.pdfFieldEditor()
	{
		var nextOpen bool
		var nextMode string
		var nextLabel string
		var nextFieldType string
		nextOpen, nextMode, nextLabel, nextFieldType = true, "add", "", d.nextType
		d.open = nextOpen
		d.mode = nextMode
		d.labelSignal().Set(nextLabel)
		d.fieldTypeSignal().Set(nextFieldType)
	}
	if d.fieldTypeSignal().Peek() == "" {
		d.fieldTypeSignal().Set("text")
	}
	d.err = ""
	d.optionsSignal().Set("")
	d.page, d.area = g.page, area
	return true
}

func (s *Shell) drawPDFFormEditor(c *ui.Context, v *pdfDocument) {
	d := &v.formEditor
	if !d.open {
		return
	}
	title := i18n.T(map[string]string{"add": "pdf.parity.addField", "font": "ribbon.toolbar.font",
		"color": "ribbon.toolbar.fontColor", "background": "pdf.parity.fieldBackground", "border": "ribbon.toolbar.border"}[d.mode])
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 435, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.mode == "add" {
					name := i18n.T("pdf.parity.fieldName")
					ui.Input(c, d.labelSignal()).A11yLabel(name).Placeholder(name).Changed()
					ui.Select(c, d.fieldTypeSignal(), []ui.Option{
						{Label: i18n.T("addons.textField"), Value: "text"},
						{Label: i18n.T("addons.multiline"), Value: "multiline"},
						{Label: i18n.T("addons.checkbox"), Value: "checkbox"},
						{Label: i18n.T("pdf.parity.fieldRadio"), Value: "radio"},
						{Label: i18n.T("pdf.parity.fieldCombo"), Value: "combo"},
						{Label: i18n.T("pdf.parity.fieldList"), Value: "list"},
						{Label: i18n.T("pdf.parity.fieldButton"), Value: "button"},
						{Label: i18n.T("pdf.parity.fieldSignature"), Value: "signature"},
						{Label: i18n.T("pdf.parity.fieldDate"), Value: "date"},
					}).A11yLabel(i18n.T("pdf.parity.fieldType")).Changed()
					if d.fieldTypeSignal().Peek() == "radio" || d.fieldTypeSignal().Peek() == "combo" || d.fieldTypeSignal().Peek() == "list" {
						options := i18n.T("pdf.parity.fieldChoices")
						ui.Input(c, d.optionsSignal()).A11yLabel(options).Placeholder(options).Changed()
					}
				} else {
					options := make([]ui.Option, 0, len(d.fields))
					for _, field := range d.fields {
						options = append(options, ui.Option{Value: strconv.Itoa(field.ID), Label: field.Name})
					}
					if ui.Select(c, d.targetSignal(), options).A11yLabel(i18n.T("pdf.parity.fieldName")).Changed() {
						for _, field := range d.fields {
							if d.targetSignal().Peek() == strconv.Itoa(field.ID) {
								d.chooseField(field)
								break
							}
						}
					}
				}
				if d.mode == "font" || d.mode == "add" && d.fieldTypeSignal().Peek() != "checkbox" {
					s.drawPDFFormSelect(c, "field-font", i18n.T("ribbon.toolbar.font"), formSignal(&d.font), []string{"Helvetica", "Times-Roman", "Courier"}, false)
					size := i18n.T("ribbon.toolbar.fontSize")
					s.pdfFormRow(c, size, func() {
						ui.Input(c, d.sizeSignal()).A11yLabel(size).Layout(layout.Grow(1)).Changed()
					})
				}
				if d.mode == "color" || d.mode == "add" && d.fieldTypeSignal().Peek() != "checkbox" {
					s.drawPDFFieldColor(c, i18n.T("ribbon.toolbar.fontColor"), formSignal(&d.textColor))
				}
				if d.mode == "background" || d.mode == "add" {
					s.drawPDFFieldColor(c, i18n.T("pdf.parity.fieldBackground"), formSignal(&d.background))
				}
				if d.mode == "border" || d.mode == "add" {
					s.drawPDFFieldColor(c, i18n.T("pdf.parity.fieldBorderColor"), formSignal(&d.border))
					width := i18n.T("pdf.parity.fieldBorderWidth")
					s.pdfFormRow(c, width, func() {
						ui.Input(c, d.widthSignal()).A11yLabel(width).Layout(layout.Grow(1)).Changed()
					})
				}
				if d.err != "" {
					ui.Paragraph(c, d.err).Size(12).Color(s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			name := strings.TrimSpace(d.labelSignal().Peek())
			if d.mode == "add" && name == "" {
				return false
			}
			style, valid := d.style()
			if !valid {
				d.err = i18n.T("pdf.parity.invalidFieldStyle")
				return false
			}
			area := d.area
			if d.mode == "add" && d.fieldTypeSignal().Peek() == "checkbox" {
				side := min(area.Max.X-area.Min.X, area.Max.Y-area.Min.Y)
				area.Max.X, area.Max.Y = area.Min.X+side, area.Min.Y+side
			}
			err := v.Session.Rewrite(context.Background(), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				if d.mode != "add" {
					id, _ := strconv.Atoi(d.targetSignal().Peek())
					return engine.EditPDFFieldStyle(ctx, doc, d.page, id, style)
				}
				var options []string
				for _, choice := range strings.Split(d.optionsSignal().Peek(), ",") {
					if choice = strings.TrimSpace(choice); choice != "" {
						options = append(options, choice)
					}
				}
				return engine.AddPDFField(ctx, doc, d.page, area, engine.PDFFieldSpec{Name: name, Kind: d.fieldTypeSignal().Peek(), Options: options, Style: style})
			})
			if err != nil {
				d.err = err.Error()
				return false
			}
			s.applyPDFPageOp(v, nil)
			s.setPDFTool(v, "select")
			return true
		}}, &d.open)
}

func (s *Shell) drawPDFFieldColor(c *ui.Context, title string, value *ui.Signal[string]) {
	s.pdfFormRow(c, title, func() {
		ui.Input(c, value).A11yLabel(title).Placeholder("#RRGGBB").Layout(layout.Grow(1)).Changed()
	})
}

func (d *pdfFormEditor) chooseField(widget engine.PDFFieldWidget) {
	st := widget.Style
	d.targetSignal().Set(strconv.Itoa(widget.ID))
	{
		var nextFont string
		var nextSize string
		nextFont, nextSize = st.Font, strconv.FormatFloat(st.Size, 'f', -1, 64)
		formSignal(&d.font).Set(nextFont)
		d.sizeSignal().Set(nextSize)
	}
	d.widthSignal().Set(strconv.FormatFloat(st.Width, 'f', -1, 64))
	format := func(c color.NRGBA) string {
		if c.A == 0 {
			return ""
		}
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	formSignal(&d.textColor).Set(format(st.Text))
	formSignal(&d.background).Set(format(st.Background))
	formSignal(&d.border).Set(format(st.Border))
}

func (d pdfFormEditor) style() (engine.PDFFieldStyle, bool) {
	st := engine.PDFFieldStyle{Font: formSignal(&d.font).Peek()}
	var err1, err2 error
	st.Size, err1 = strconv.ParseFloat(d.sizeSignal().Peek(), 64)
	st.Width, err2 = strconv.ParseFloat(d.widthSignal().Peek(), 64)
	if err1 != nil || err2 != nil {
		return st, false
	}
	for _, field := range []struct {
		value string
		dest  *color.NRGBA
	}{{formSignal(&d.textColor).Peek(), &st.Text}, {formSignal(&d.background).Peek(), &st.Background}, {formSignal(&d.border).Peek(), &st.Border}} {
		value := strings.TrimSpace(field.value)
		if value == "" {
			continue
		}
		if len(value) != 7 || value[0] != '#' {
			return st, false
		}
		v, err := strconv.ParseUint(value[1:], 16, 24)
		if err != nil {
			return st, false
		}
		*field.dest = color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
	}
	return st, true
}
