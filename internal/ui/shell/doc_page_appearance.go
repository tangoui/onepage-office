package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	wordlayout "onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type wordBorderDialog struct {
	open                bool
	style, color, width string
}

func (s *Shell) wordBackgroundMenu(c *ui.Context, v *wordDocument, bounds geom.Rect) {
	var items []widget.MenuItem
	for _, option := range []struct{ name, color string }{
		{i18n.T("word.appearance.noBackgroundColor"), ""}, {i18n.T("word.appearance.white"), "FFFFFF"}, {i18n.T("word.appearance.lightGray"), "F2F3F5"}, {i18n.T("word.appearance.lightBlue"), "DBEAFE"},
		{i18n.T("word.appearance.lightGreen"), "DCFCE7"}, {i18n.T("word.appearance.lightYellow"), "FEF3C7"}, {i18n.T("word.appearance.lightPink"), "FCE7F3"},
	} {
		items = append(items, widget.MenuItem{Label: option.name,
			Checked: option.color == v.editor.Document.PageBackground,
			Run: func() {
				v.editor.SetPageBackground(option.color)
				s.wordChanged(v)
				widget.Changed(c)
			}})
	}
	items = append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: i18n.T("doc.dropdown.moreBackgroundColors"), Run: func() {
		s.openWordPageExtras(v, "color")
		widget.Changed(c)
	}}, widget.MenuItem{Label: i18n.T("ribbon.toolbar.watermark"), Sub: func() []widget.MenuItem { return s.wordWatermarkMenuItems(v) }})
	widget.OpenMenu(c, i18n.T("ribbon.toolbar.background"), items, geom.Pt(bounds.X, bounds.Bottom()+3))
}

func (s *Shell) openWordBorder(v *wordDocument) {
	settings := v.editor.Document.Sections[v.editor.SectionIndex()].PageBorder
	if settings.Style == "" {
		settings.Style = "single"
	}
	if settings.Color == "" {
		settings.Color = "2B6CF0"
	}
	if settings.SizeEighthPt == 0 {
		settings.SizeEighthPt = 8
	}
	v.border = wordBorderDialog{open: true, style: settings.Style, color: settings.Color,
		width: strconv.FormatFloat(float64(settings.SizeEighthPt)/8, 'f', -1, 64)}
}

func (s *Shell) drawWordBorder(c *ui.Context, v *wordDocument) {
	state := &v.border
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.pageBorders"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordSelectValue(c, i18n.T("word.appearance.style"), func() string { return state.style }, func(next string) { state.style = next }, wordOptions([]string{"none", "single", "double", "dashed"}, []string{i18n.T("ribbon.toolbar.none"), i18n.T("word.appearance.singleLine"), i18n.T("word.appearance.doubleLine"), i18n.T("word.appearance.dashedLine")}))
				wordTextValue(c, i18n.T("word.appearance.color"), func() string { return state.color }, func(next string) { state.color = next })
				wordTextValue(c, i18n.T("word.appearance.widthPt"), func() string { return state.width }, func(next string) { state.width = next })
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			width, err := strconv.ParseFloat(state.width, 64)
			value := strings.TrimPrefix(state.color, "#")
			_, colorErr := strconv.ParseUint(value, 16, 24)
			if state.style != "none" && (err != nil || !(width >= .25 && width <= 12) || len(value) != 6 || colorErr != nil) {
				widget.Toast(i18n.T("word.appearance.enterAValidColorAndLineWidth"))
				return false
			}
			s.changeWordPage(v, func(section *docx.Section) {
				section.PageBorder = docx.Border{Style: state.style, Color: strings.ToUpper(value), SizeEighthPt: int(width * 8), SpacePt: 20}
			})
			return true
		},
	}, &state.open)
}

func (p wordPainter) pageAppearance(page wordlayout.Page, r geom.Rect) {
	if p.view == nil || p.view.editor == nil {
		return
	}
	d := p.view.editor.Document
	if d.PageBackground != "" && d.PageBackground != "auto" {
		p.list.Fill(r, geom.Rad(0), wordColor(d.PageBackground, white))
	}
	if page.Section < 0 || page.Section >= len(d.Sections) {
		return
	}
	section := d.Sections[page.Section]
	if p.showGrid {
		p.drawManuscriptGrid(page, r, section.Grid)
	}
	border := section.PageBorder
	if border.Style == "" || border.Style == "none" || border.Style == "nil" {
		return
	}
	inset := float32(border.SpacePt) * p.scale
	stroke := max(.5, float32(border.SizeEighthPt)/8*p.scale)
	ink := wordColor(border.Color, p.ink)
	outline := r.Inset(geom.All(inset))
	switch border.Style {
	case "double":
		p.list.Stroke(outline, geom.Rad(0), stroke, ink)
		p.list.Stroke(outline.Inset(geom.All(stroke*3)), geom.Rad(0), stroke, ink)
	case "dashed":
		for _, edge := range [][2]geom.Point{{{X: outline.X, Y: outline.Y}, {X: outline.Right(), Y: outline.Y}}, {{X: outline.X, Y: outline.Bottom()}, {X: outline.Right(), Y: outline.Bottom()}}, {{X: outline.X, Y: outline.Y}, {X: outline.X, Y: outline.Bottom()}}, {{X: outline.Right(), Y: outline.Y}, {X: outline.Right(), Y: outline.Bottom()}}} {
			dx, dy := edge[1].X-edge[0].X, edge[1].Y-edge[0].Y
			length := dx + dy
			for x := float32(0); x < length; x += stroke * 6 {
				end := min(length, x+stroke*3)
				p.list.Line(geom.Pt(edge[0].X+dx*x/length, edge[0].Y+dy*x/length), geom.Pt(edge[0].X+dx*end/length, edge[0].Y+dy*end/length), stroke, ink)
			}
		}
	default:
		p.list.Stroke(outline, geom.Rad(0), stroke, ink)
	}
}
