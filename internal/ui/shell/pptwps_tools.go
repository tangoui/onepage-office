package shell

import (
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawPPTWPSTools(c *ui.Context, v *pptDocument) bool {
	d := &v.wps
	p := s.palette()
	switch d.mode {
	case "macro-security":
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.parity.macroSecurity"), Width: 430,
			NoCancel: true, OK: i18n.T("shell.commands.close"), Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if !s.MacrosAllowed() {
						label(c, i18n.T("macro.policyBlocked"), 13, p.Ink)
						return
					}
					disabled := s.macros.disabled
					if bindField(c, &disabled, func(signal *ui.Signal[bool]) *ui.CheckboxW {
						// TODO(signals-field)
						return ui.Checkbox(c, i18n.T("slides.parity.blockMacros"), signal)
					}).Changed() {
						s.SetMacrosDisabled(disabled)
					}
				}, layout.Pad(16))
			}}, &d.open)
	case "add-ins":
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.parity.addIns"), Width: 460,
			NoCancel: true, OK: i18n.T("shell.commands.close"), Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if s.st.Policy().DisablePlugins {
						label(c, i18n.T("policy.disabled"), 13, p.Ink)
						return
					}
					runner := s.plugins.runner
					ui.Scroll(c, func() {
						count := 0
						for _, plugin := range s.plugins.items {
							for _, button := range plugin.Buttons {
								if !button.AppliesTo(kind.PPT) {
									continue
								}
								id := plugin.ID + "/" + button.ID
								ui.Key(c, id, func() {
									if ui.Button(c, button.Label(i18n.Locale())).Clicked() {
										s.runPlugin(id)
										d.open = false
									}
								})
								count++
							}
						}
						if count == 0 {
							label(c, i18n.T("slides.parity.noAddIns"), 13, p.Ink2)
						}
					}, layout.H(150))
					if ui.Button(c, i18n.T("slides.parity.reloadAddIns")).Disabled(runner == nil).Clicked() {
						s.BindPluginRunner(runner)
						widget.Changed(c)
					}
					ui.Text(c, filepath.Join(s.st.DataDir(), "plugins")).Size(11).Color(p.Ink3)
				}, layout.Pad(16), layout.Gap(8))
			}}, &d.open)
	default:
		return false
	}
	return true
}
