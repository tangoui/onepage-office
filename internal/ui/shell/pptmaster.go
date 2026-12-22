package shell

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

const pptMasterMode = 4

type pptMasterEditor struct {
	master     *pptx.Master
	page       *pptx.Layout
	action     string
	bg         *ui.Signal[string]
	values     [4]*ui.Signal[string]
	major      *ui.Signal[string]
	minor      *ui.Signal[string]
	rgb        *ui.Signal[string]
	fieldForm  *ui.Signal[pptMasterEditorFieldFormValues]
	dialogForm *ui.Signal[pptMasterEditorDialogFormValues]
}

type pptMasterEditorDialogFormValues struct {
	open bool
	name string
}

type pptMasterEditorFieldFormValues struct {
	field  string
	phType string
	color  string
}

func (d *pptMasterEditor) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.dialogForm), func(v *pptMasterEditorDialogFormValues) *bool { return &v.open })
}

func (d *pptMasterEditor) nameSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.dialogForm), func(v *pptMasterEditorDialogFormValues) *string { return &v.name })
}

func (d *pptMasterEditor) fieldSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.fieldForm), func(v *pptMasterEditorFieldFormValues) *string { return &v.field })
}

func (d *pptMasterEditor) phTypeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.fieldForm), func(v *pptMasterEditorFieldFormValues) *string { return &v.phType })
}

func (d *pptMasterEditor) colorSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.fieldForm), func(v *pptMasterEditorFieldFormValues) *string { return &v.color })
}

var masterColorKeys = []string{
	"accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
	"dk1", "dk2", "lt1", "lt2", "hlink", "folHlink",
}

func (v *pptDocument) openMaster() {
	if len(v.p.Masters) == 0 {
		return
	}
	m := v.p.Masters[0]
	var page *pptx.Layout
	if current := v.current(); current != nil && current.Layout != nil && current.Layout.Master != nil {
		page = current.Layout
		m = page.Master
	}
	v.edit = nil
	v.master.selectPage(m, page)
	v.viewMode = pptMasterMode
}

func (d *pptMasterEditor) selectPage(m *pptx.Master, l *pptx.Layout) {
	*d = pptMasterEditor{master: m, page: l, fieldForm: ui.NewSignal(pptMasterEditorFieldFormValues{color: masterColorKeys[0], phType: "body"})}
	d.load()
}

func (d *pptMasterEditor) content() (dml.Paint, []pptx.Shape) {
	if d.page != nil {
		return d.page.Background, d.page.Shapes
	}
	return d.master.Background, d.master.Shapes
}

func (d *pptMasterEditor) load() {
	bg, _ := d.content()
	formSignal(&d.bg).Set("")
	if bg.Kind == "solidFill" && bg.Color.Kind == "srgbClr" {
		formSignal(&d.bg).Set(bg.Color.Value)
	}
	if t := d.master.Theme; t != nil {
		formSignal(&d.major).Set(t.MajorFont)
		formSignal(&d.minor).Set(t.MinorFont)
		formSignal(&d.rgb).Set(masterRGB(t, d.colorSignal().Peek()))
	}
}

func masterRGB(t *dml.Theme, key string) string {
	if t == nil {
		return ""
	}
	c := t.Colors[key]
	if c.Kind == "srgbClr" {
		return c.Value
	}
	return c.Fallback
}

func (s *Shell) drawPPTMaster(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.master
	p := s.palette()
	ui.Row(c, func() {
		ui.Scroll(c, func() {
			for index, m := range v.p.Masters {
				name := m.Name
				if name == "" {
					name = fmt.Sprintf(i18n.T("m6d.masterNumber"), index+1)
				}
				ui.Key(c, m, func() {
					s.pptMasterRow(c, name, d.master == m && d.page == nil, 0, func() { d.selectPage(m, nil) })
				})
				for _, l := range m.Layouts {
					ui.Key(c, l, func() {
						s.pptMasterRow(c, pptLayoutName(l), d.page == l, 16, func() { d.selectPage(m, l) })
					})
				}
			}
		}, layout.W(218), layout.Shrink(0), layout.Pad(12), layout.Gap(5)).
			Label(i18n.T("m6d.slideMaster")).Bg(p.Panel)
		ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
		ui.Column(c, func() {
			ui.Row(c, func() {
				s.pptMasterAction(c, d, "new", i18n.T("m6d.newLayout"), false)
				s.pptMasterAction(c, d, "copy", i18n.T("ribbon.toolbar.copy"), d.page == nil)
				s.pptMasterAction(c, d, "rename", i18n.T("m6d.renameLayout"), d.page == nil)
				s.pptMasterAction(c, d, "delete", i18n.T("ribbon.toolbar.delete"), d.page == nil)
				ui.Div(c, layout.Grow(1))
				if ui.Button(c, i18n.T("m6d.closeMaster")).Clicked() {
					v.viewMode = 0
					widget.Changed(c)
				}
			}, layout.Pad(12), layout.Gap(8), layout.Middle(), layout.Shrink(0)).Bg(p.Panel)
			ui.Row(c, func() {
				ui.Div(c, layout.Grow(1), layout.MinW(0)).Semantics(a11y.RoleImage, i18n.T("m6d.slideMaster")).
					Paint(func(l *paint.List, r geom.Rect) { drawMasterStage(l, r, tab, v) })
				ui.Scroll(c, func() { s.drawMasterProperties(c, tab, v) },
					layout.W(264), layout.Shrink(0), layout.Pad(14), layout.Gap(10)).
					Label(i18n.T("m6d.masterProperties")).Bg(p.Panel)
			}, layout.Grow(1), layout.MinH(0)).Bg(p.Desk)
		}, layout.Grow(1), layout.MinW(0), layout.MinH(0))
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
	if d.openSignal().Peek() {
		s.drawMasterDialog(c, tab, v)
	}
}

func (s *Shell) pptMasterRow(c *ui.Context, title string, selected bool, indent float32, change func()) {
	p := s.palette()
	bg := p.Panel
	if selected {
		bg = p.KindSoft(s.ws.Active().Kind)
	}
	row := ui.Row(c, func() {
		label(c, title, 13, p.Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
	}, layout.H(32), layout.Middle(), layout.PadVH(0, 10), layout.Margin(geom.Insets{Left: indent})).Radius(5).Bg(bg)
	if selected {
		row.A11yState(a11y.Selected)
	}
	hit := buttonHit(c, row, title, false, p.Hover)
	if hit.Hovered() {
		widget.TipAt(c, row.Rect(), title, "", "")
	}
	if hit.Clicked {
		change()
		widget.Changed(c)
	}
}

func drawMasterStage(l *paint.List, r geom.Rect, tab *workspace.Doc, v *pptDocument) {
	d := &v.master
	bg, shapes := d.content()
	template := &pptx.Layout{Master: d.master, SlideStyle: pptx.SlideStyle{ShowMasterShapes: d.page != nil && d.page.ShowMasterShapes}}
	if d.page != nil {
		template.ColorMap = d.page.ColorMap
	}
	page := &pptx.Slide{Layout: template, SlideStyle: pptx.SlideStyle{Background: bg, ShowMasterShapes: d.page != nil}, Shapes: shapes}
	area, scale := pptStageRect(r, v, tab.Zoom)
	slidepaint.Paint(l, page, v.p, scale, slidepaint.Opt{
		Origin: geom.Pt(area.X, area.Y), PlaceholderHints: true, TemplatePart: d.part(), Assets: v.images,
	})
}

func (d *pptMasterEditor) part() string {
	if d.page != nil {
		return d.page.PartName
	}
	return d.master.PartName
}

func (s *Shell) pptMasterAction(c *ui.Context, d *pptMasterEditor, action, title string, disabled bool) {
	if ui.Button(c, title).Disabled(disabled).Clicked() {
		{
			var nextAction string
			var nextOpen bool
			nextAction, nextOpen = action, true
			d.action = nextAction
			d.openSignal().Set(nextOpen)
		}
		d.nameSignal().Set("")
		if d.page != nil && action == "rename" {
			d.nameSignal().Set(pptLayoutName(d.page))
		}
		widget.Changed(c)
	}
}

func (v *pptDocument) masterChanged(tab *workspace.Doc) {
	tab.Dirty = true
	clear(v.thumbs)
	clear(v.images)
	for _, slide := range v.p.Slides {
		v.versions[slide]++
	}
}

func (s *Shell) drawMasterDialog(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.master
	title := map[string]string{"new": i18n.T("m6d.newLayout"), "copy": i18n.T("ribbon.toolbar.copy"),
		"rename": i18n.T("m6d.renameLayout"), "delete": i18n.T("ribbon.toolbar.delete")}[d.action]
	modalControl := widget.Modal(c, d.openSignal(), title)
	uiDialog := modalControl.Centered().Width(420).OkText(i18n.T("sheet.advanced.ok")).
		CancelText(i18n.T("pdf.print.cancel")).Body(func() {
		if d.action == "delete" {
			label(c, fmt.Sprintf(i18n.T("m6d.deleteLayoutPrompt"), pptLayoutName(d.page)), 13, s.palette().Ink)
			return
		}
		name := i18n.T("m6d.layoutName")
		label(c, name, 13, s.palette().Ink2)
		ui.Input(c, d.nameSignal()).A11yLabel(name).Changed()
	})
	if !uiDialog.Ok() {
		return
	}
	var err error
	switch d.action {
	case "new", "copy":
		var source *pptx.Layout
		if d.action == "copy" {
			source = d.page
		}
		var l *pptx.Layout
		l, err = v.p.CreateLayout(d.master, source, strings.TrimSpace(d.nameSignal().Peek()))
		if err == nil {
			d.selectPage(d.master, l)
		}
	case "rename":
		err = v.p.EditLayout(d.page, strings.TrimSpace(d.nameSignal().Peek()), d.page.Background, d.page.Shapes)
	case "delete":
		err = v.p.DeleteLayout(d.page)
		if err == nil {
			d.selectPage(d.master, nil)
		}
	}
	if s.reportMasterEdit(err) {
		d.openSignal().Set(false)
		v.masterChanged(tab)
	}
	widget.Changed(c)
}

func (s *Shell) reportMasterEdit(err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, pptx.ErrLayoutInUse):
		widget.Toast(i18n.T("m6d.layoutInUse"))
	case errors.Is(err, pptx.ErrLastLayout):
		widget.Toast(i18n.T("m6d.lastLayout"))
	default:
		widget.Toast(i18n.T("m6d.invalidMasterValue"))
	}
	return false
}

func (s *Shell) drawMasterProperties(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.master
	p := s.palette()
	bg, shapes := d.content()
	save := func(background dml.Paint, next []pptx.Shape) {
		var err error
		if d.page != nil {
			name := d.page.Name
			if name == "" {
				name = pptLayoutName(d.page)
			}
			err = v.p.EditLayout(d.page, name, background, next)
		} else {
			err = v.p.EditMaster(d.master, background, next)
		}
		if s.reportMasterEdit(err) {
			v.masterChanged(tab)
		}
		widget.Changed(c)
	}

	field := func(name string, value *ui.Signal[string]) {
		label(c, name, 12, p.Ink2)
		ui.Input(c, value).A11yLabel(name).Changed()
	}
	field(i18n.T("m6d.backgroundHex"), formSignal(&d.bg))
	ui.Row(c, func() {
		if ui.Button(c, i18n.T("m6d.applyBackground")).Clicked() {
			value := strings.TrimPrefix(strings.TrimSpace(formSignal(&d.bg).Peek()), "#")
			if len(value) == 6 && strings.Trim(value, "0123456789abcdefABCDEF") == "" {
				save(dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: value}}, shapes)
			} else {
				s.reportMasterEdit(errors.New("invalid background"))
			}
		}
		if ui.Button(c, i18n.T("ribbon.toolbar.reset")).Clicked() {
			formSignal(&d.bg).Set("")
			save(dml.Paint{}, shapes)
		}
	}, layout.Gap(5))

	var options []ui.Option
	index := -1
	for i, shape := range shapes {
		if sp, ok := shape.(*pptx.SpShape); ok && sp.Placeholder != nil {
			value := strconv.Itoa(i)
			name := sp.Name
			if name == "" || name == sp.Placeholder.Type {
				name = fmt.Sprintf(i18n.T("m6d.placeholderNumber"), len(options)+1)
			}
			options = append(options, ui.Option{Value: value, Label: name})
			if value == d.fieldSignal().Peek() {
				index = i
			}
		}
	}
	if len(options) > 0 {
		if index < 0 {
			d.fieldSignal().Set(options[0].Value)
			index, _ = strconv.Atoi(d.fieldSignal().Peek())
			d.loadPosition(shapes[index].(*pptx.SpShape), v.p)
		}
		if ui.Select(c, d.fieldSignal(), options).A11yLabel(i18n.T("m6d.placeholder")).Changed() {
			index, _ = strconv.Atoi(d.fieldSignal().Peek())
			d.loadPosition(shapes[index].(*pptx.SpShape), v.p)
		}
		for i, name := range []string{i18n.T("m6d.positionX"), i18n.T("m6d.positionY"), i18n.T("m6d.positionWidth"), i18n.T("m6d.positionHeight")} {
			field(name, formSignal(&d.values[i]))
		}
		if ui.Button(c, i18n.T("m6d.applyPosition")).Clicked() {
			var numbers [4]float64
			for i := range d.values {
				f, err := strconv.ParseFloat(strings.TrimSpace(formSignal(&d.values[i]).Peek()), 64)
				if err != nil || !(f >= 0 && f <= 100) || i >= 2 && f == 0 {
					s.reportMasterEdit(errors.New("invalid position"))
					return
				}
				numbers[i] = f / 100
			}
			next := slices.Clone(shapes)
			sp := *next[index].(*pptx.SpShape)
			sp.Xfrm.OffX, sp.Xfrm.OffY = int64(numbers[0]*float64(v.p.SlideWEMU)), int64(numbers[1]*float64(v.p.SlideHEMU))
			sp.Xfrm.ExtCX, sp.Xfrm.ExtCY = int64(numbers[2]*float64(v.p.SlideWEMU)), int64(numbers[3]*float64(v.p.SlideHEMU))
			next[index] = &sp
			save(bg, next)
		}
	}
	ui.Select(c, d.phTypeSignal(), []ui.Option{
		{Value: "body", Label: i18n.T("m6d.bodyPlaceholder")},
		{Value: "title", Label: i18n.T("m6d.titlePlaceholder")},
		{Value: "pic", Label: i18n.T("ribbon.toolbar.pictures")},
	}).A11yLabel(i18n.T("m6d.placeholderType")).Changed()
	if ui.Button(c, i18n.T("m6d.addPlaceholder")).Clicked() {
		next := &pptx.Slide{Shapes: slices.Clone(shapes)}
		num := 1
		for _, shape := range shapes {
			if sp, ok := shape.(*pptx.SpShape); ok && sp.Placeholder != nil {
				num = max(num, sp.Placeholder.Index+1)
			}
		}
		if d.phTypeSignal().Peek() == "title" {
			num = 0
		}
		next.AddShape(&pptx.SpShape{Name: d.phTypeSignal().Peek(), Placeholder: &pptx.PH{Type: d.phTypeSignal().Peek(), Index: num},
			Xfrm: dml.Xfrm{OffX: v.p.SlideWEMU / 10, OffY: v.p.SlideHEMU / 5,
				ExtCX: v.p.SlideWEMU * 4 / 5, ExtCY: v.p.SlideHEMU / 6},
			Text: &dml.TextBody{Paras: []dml.Para{{}}}})
		save(bg, next.Shapes)
	}
	if d.page != nil {
		return
	}
	field(i18n.T("m6d.majorFont"), formSignal(&d.major))
	field(i18n.T("m6d.minorFont"), formSignal(&d.minor))
	keys := []string{i18n.T("m6d.accent1"), i18n.T("m6d.accent2"), i18n.T("m6d.accent3"), i18n.T("m6d.accent4"),
		i18n.T("m6d.accent5"), i18n.T("m6d.accent6"), i18n.T("m6d.dark1"), i18n.T("m6d.dark2"),
		i18n.T("m6d.light1"), i18n.T("m6d.light2"), i18n.T("m6d.linkColor"), i18n.T("m6d.followedLinkColor")}
	options = nil
	for i, key := range masterColorKeys {
		options = append(options, ui.Option{Value: key, Label: keys[i]})
	}
	if ui.Select(c, d.colorSignal(), options).A11yLabel(i18n.T("m6d.themeColor")).Changed() {
		formSignal(&d.rgb).Set(masterRGB(d.master.Theme, d.colorSignal().Peek()))
	}
	field(i18n.T("m6d.themeColorHex"), formSignal(&d.rgb))
	if ui.Button(c, i18n.T("m6d.applyTheme")).Clicked() {
		var changed map[string]string
		if formSignal(&d.rgb).Peek() != masterRGB(d.master.Theme, d.colorSignal().Peek()) {
			changed = map[string]string{d.colorSignal().Peek(): strings.TrimPrefix(strings.TrimSpace(formSignal(&d.rgb).Peek()), "#")}
		}
		if s.reportMasterEdit(v.p.SetMasterTheme(d.master, formSignal(&d.major).Peek(), formSignal(&d.minor).Peek(), changed)) {
			v.masterChanged(tab)
		}
		widget.Changed(c)
	}
}

func (d *pptMasterEditor) loadPosition(s *pptx.SpShape, p *pptx.Presentation) {
	frame := s.Xfrm
	if d.page != nil {
		frame = slidepaint.ShapeTransform(&pptx.Slide{Layout: d.page}, p, s)
	}
	ratios := []float64{
		float64(frame.OffX) / float64(p.SlideWEMU), float64(frame.OffY) / float64(p.SlideHEMU),
		float64(frame.ExtCX) / float64(p.SlideWEMU), float64(frame.ExtCY) / float64(p.SlideHEMU),
	}
	for i, value := range ratios {
		formSignal(&d.values[i]).Set(strconv.FormatFloat(value*100, 'f', 2, 64))
	}
}
