package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

func (v *pptDocument) openEquation(id int) bool {
	shape, ok := v.view().Shape(id).(*pptx.SpShape)
	if !ok || shape.Equation == nil {
		return false
	}
	v.wps.mode, v.wps.open, v.wps.equationID, v.wps.value = "equation", true, id, shape.Equation.Linear()
	return true
}

func (s *Shell) drawPPTEquation(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	state := &v.wps
	title := i18n.T("ribbon.toolbar.equation")
	if state.mode == "latex" {
		title = i18n.T("slides.dropdown.insert.latex")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 520, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("word.equation.linearInput"), func() string { return state.value }, func(next string) { state.value = next })
				ui.Row(c, func() {
					for _, option := range wordEquations()[3:] {
						if ui.Button(c, option.name).Clicked() {
							state.value += option.input
						}
					}
					if ui.Button(c, i18n.T("word.equation.radical")).Clicked() {
						state.value += `\sqrt{x}`
					}
				}, layout.Gap(8))
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			view := v.view()
			shape := &pptx.SpShape{Name: i18n.T("ribbon.toolbar.equation"), Xfrm: v.fraction(.2, .35, .6, .3),
				Geom: "rect", Fill: dml.Paint{Kind: "noFill"}}
			if state.equationID != 0 {
				existing, ok := view.Shape(state.equationID).(*pptx.SpShape)
				if !ok || existing.Equation == nil {
					return true
				}
				if existing.Equation.Linear() == state.value {
					return true
				}
				*shape = *existing
			}
			if err := shape.SetEquation(state.value); err != nil {
				widget.Toast(i18n.T("slides.parity.invalidEquation"))
				return false
			}
			view.Checkpoint()
			if state.equationID == 0 {
				view.Add(shape)
			} else {
				*view.Shape(state.equationID).(*pptx.SpShape) = *shape
				v.current().Touch()
			}
			v.edit = nil
			v.changed(tab)
			return true
		},
	}, &state.open)
}
