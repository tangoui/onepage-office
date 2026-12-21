package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/store"
	"onepage-office/internal/ui/widget"
)

type pptTextBoxDialog struct {
	open        bool
	presetState *ui.Signal[store.PPTTextBoxPreset]
}

func (d *pptTextBoxDialog) presetSignal() *ui.Signal[store.PPTTextBoxPreset] {
	return formSignal(&d.presetState)
}

func (s *Shell) pptCustomTextBoxMenu(c *ui.Context, v *pptDocument) []widget.MenuItem {
	presets, err := s.st.PPTTextBoxPresets()
	if err != nil {
		widget.Toast(err.Error())
	}
	items := []widget.MenuItem{{Label: i18n.T("slides.dropdown.textbox.add"), Icon: "textbox", Run: func() {
		v.textboxPreset = pptTextBoxDialog{open: true}
	}}}
	if len(presets) > 0 {
		items = append(items, widget.MenuItem{Separator: true})
	}
	for _, preset := range presets {
		items = append(items, widget.MenuItem{Label: preset.Name, Icon: "textbox", Run: func() {
			if v.insertText(preset.Text, false) {
				if preset.Vertical {
					v.format("vertical", "vert")
				}
				v.changed(s.ws.Active())
				widget.Changed(c)
			}
		}})
	}
	return items
}

func (s *Shell) drawPPTTextBoxPreset(c *ui.Context, v *pptDocument) {
	d := &v.textboxPreset
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("slides.dropdown.textbox.add"), Width: 440,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				title := i18n.T("slides.dropdown.textbox.name")
				wordField(c, title, func() {
					ui.Input(c, ui.Field(d.presetSignal(), func(v *store.PPTTextBoxPreset) *string { return &v.Name })).A11yLabel(title).Layout(layout.Stretch()).Changed()
				})
				ui.TextArea(c, ui.Field(d.presetSignal(), func(v *store.PPTTextBoxPreset) *string { return &v.Text })).Rows(3).A11yLabel(i18n.T("ribbon.toolbar.text")).Changed()
				ui.Checkbox(c, i18n.T("word.insert.verticalTextBox"), ui.Field(d.presetSignal(), func(v *store.PPTTextBoxPreset) *bool { return &v.Vertical })).Changed()
			}, layout.Pad(16), layout.Gap(7))
		},
		OnOK: func() bool {
			ui.Field(d.presetSignal(), func(v *store.PPTTextBoxPreset) *string { return &v.Name }).Set(strings.TrimSpace(d.presetSignal().Peek().Name))
			if d.presetSignal().Peek().Name == "" {
				return false
			}
			if err := s.st.SavePPTTextBoxPreset(d.presetSignal().Peek()); err != nil {
				widget.Toast(err.Error())
				return false
			}
			return true
		},
	}, &d.open)
}
