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
	open   bool
	preset store.PPTTextBoxPreset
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
				wordTextField(c, i18n.T("slides.dropdown.textbox.name"), &d.preset.Name)
				bindField(c, &d.preset.Text, func(signal *ui.Signal[string]) *ui.TextAreaW {
					// TODO(signals-field)
					return ui.TextArea(c, signal).Rows(3).A11yLabel(i18n.T("ribbon.toolbar.text"))
				})
				bindField(c, &d.preset.Vertical, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("word.insert.verticalTextBox"), signal)
				})
			}, layout.Pad(16), layout.Gap(7))
		},
		OnOK: func() bool {
			d.preset.Name = strings.TrimSpace(d.preset.Name)
			if d.preset.Name == "" {
				return false
			}
			if err := s.st.SavePPTTextBoxPreset(d.preset); err != nil {
				widget.Toast(err.Error())
				return false
			}
			return true
		},
	}, &d.open)
}
