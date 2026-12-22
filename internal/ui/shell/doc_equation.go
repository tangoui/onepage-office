package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	wordlayout "onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

var wordEquations = i18n.ByLocale(func() []struct{ name, input string } {
	return []struct{ name, input string }{
		{i18n.T("word.equation.quadraticFormula"), `x = \frac{-b ± \sqrt{b^2-4ac}}{2a}`},
		{i18n.T("word.equation.pythagoreanTheorem"), "a^2 + b^2 = c^2"},
		{i18n.T("word.equation.areaOfACircle"), "S = πr^2"},
		{i18n.T("ribbon.toolbar.sum"), `\sum{i=1}{n}{x_i}`},
		{i18n.T("word.equation.fraction"), `\frac{a}{b}`},
	}
})

func (s *Shell) drawWordEquation(c *ui.Context, v *wordDocument) {
	p := &v.insert
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.equation"), Width: 520, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("word.equation.linearInput"), func() string { return p.equationInput }, func(next string) { p.equationInput = next })
				ui.Row(c, func() {
					for _, option := range wordEquations()[3:] {
						if ui.Button(c, option.name).Clicked() {
							p.equationInput += option.input
						}
					}
					if ui.Button(c, i18n.T("word.equation.radical")).Clicked() {
						p.equationInput += `\sqrt{x}`
					}
				}, layout.Gap(8))
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			eq, err := docx.ParseEquation(p.equationInput)
			if err != nil {
				widget.Toast(err.Error())
				return false
			}
			if p.equationTarget == nil {
				v.editor.InsertInline(eq)
			} else {
				v.editor.ReplaceEquation(p.equationTarget, eq)
			}
			p.equationTarget = nil
			s.wordChanged(v)
			return true
		},
	}, &p.equationOpen)
}

func (p wordPainter) drawEquation(box *wordlayout.MathBox, x, baseline float32) {
	for _, label := range box.Labels {
		font := wordlayout.FontSpec{Family: "Cambria Math", Italic: true}
		glyphs := (docShaper{}).Shape([]rune(label.Text), font, label.Size)
		span := wordlayout.Span{Run: -1, SizePt: label.Size, Glyphs: glyphs}
		drawWordGlyphs(p.list, span, wordlayout.Run{Font: font},
			0, x+float32(label.X)*p.scale, baseline+float32(label.Baseline)*p.scale, p.scale, p.ink)
	}
	for _, rule := range box.Rules {
		rx, ry := x+float32(rule.X)*p.scale, baseline+float32(rule.Y)*p.scale
		p.list.Line(geom.Pt(rx, ry), geom.Pt(rx+float32(rule.Width)*p.scale, ry), max(.7, p.scale), p.ink)
	}
}
