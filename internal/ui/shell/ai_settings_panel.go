package shell

import (
	"onepage-office/internal/ui/widget"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/store"
)

const aiSettingsTab = 8

func (s *Shell) drawAISettings(c *ui.Context, v store.AISettings) {
	d := &s.aiSettings
	locked := s.st.Policy().DisableAI
	if locked {
		d.reset()
		ui.Text(c, i18n.T("ai.managed")).Size(13).Color(s.palette().Ink2)
		s.drawPolicyLock(c)
		for _, p := range v.Providers {
			name := p.Name
			if p.ID == v.DefaultID {
				name = i18n.T("ai.defaultName", "name", name)
			}
			s.settingRow(c, name, p.Endpoint, func() {
				ui.Text(c, p.Model).Size(12).Color(s.palette().Ink2).Ellipsis().Layout(layout.MaxW(150))
			})
		}
		return
	}
	if d.draft == nil && len(v.Providers) != 0 {
		status := d.status
		d.selectProvider(aiDefaultProvider(v))
		d.status = status
	}
	if task := d.active; task != nil {
		if result := task.done.Get(c); result != nil {
			d.stop()
			d.applyProbe(task.kind, *result)
		}
	}
	ui.Column(c, func() {
		s.drawAIProviderPicker(c, v)
		if d.draft == nil {
			ui.Text(c, i18n.T("ai.empty")).Size(13).Color(s.palette().Ink2)
			s.drawAIStatus(c)
			s.drawAIInstall(c)
			return
		}
		if d.pending != "" {
			ui.Text(c, i18n.T("ai.remoteConsent", "endpoint", d.consent)).Size(13).Color(s.palette().Ink)
			if strings.HasPrefix(d.consent, "http://") {
				ui.Text(c, i18n.T("ai.insecure")).Size(12).Color(s.palette().Ink2)
			}
			ui.Row(c, func() {
				aiButton(c, "ai.cancel", false, func() { d.pending, d.consent = "", "" })
				aiButton(c, "ai.continue", false, func() { s.startAIProbe(d.pending, d.consent) })
			}, layout.Gap(6))
			return
		}
		if d.deleting {
			ui.Text(c, i18n.T("ai.deletePrompt", "name", d.draft.original.Name)).Size(13).Color(s.palette().Ink)
			ui.Row(c, func() {
				aiButton(c, "ai.cancel", false, func() { d.deleting = false })
				aiButton(c, "ai.confirmDelete", false, s.deleteAIProvider)
			}, layout.Gap(6))
			return
		}
		s.drawAIProviderFields(c, d.draft)
		s.drawAIProviderActions(c, v.DefaultID)
		s.drawAIStatus(c)
		s.drawAIInstall(c)
	}, layout.Gap(7))
}

func (s *Shell) drawAIProviderPicker(c *ui.Context, v store.AISettings) {
	d := &s.aiSettings
	ui.Row(c, func() {
		if len(v.Providers) > 0 {
			options := make([]ui.Option, 0, len(v.Providers))
			for _, p := range v.Providers {
				title := p.Name
				if p.ID == v.DefaultID {
					title = i18n.T("ai.defaultName", "name", title)
				}
				options = append(options, ui.Option{Value: p.ID, Label: title})
			}
			selected := d.draft.original.ID
			if bindField(c, &selected, func(signal *ui.Signal[string]) *ui.SelectW {
				// TODO(signals-field)
				return ui.Select(c, signal, options).A11yLabel(i18n.T("ai.services")).Placeholder(i18n.T("ai.services")).
					Disabled(d.active != nil).Layout(layout.Grow(1), layout.MinW(0))
			}).Changed() {
				if i := aiProviderIndex(&v, selected); i >= 0 {
					d.selectProvider(v.Providers[i])
				}
			}
		}
		aiButton(c, "ai.add", d.active != nil || d.draft != nil && d.draft.original.ID == "", func() {
			d.selectProvider(ai.Provider{})
		})
	}, layout.Gap(8), layout.Middle())
}

func (s *Shell) drawAIProviderFields(c *ui.Context, draft *aiProviderDraft) {
	d := &s.aiSettings
	p := draft.providerSignal()
	busy := d.active != nil
	s.aiSettingField(c, "ai.name", func(title string) {
		aiField(c, title, ui.Field(p, func(v *ai.Provider) *string { return &v.Name }), busy).Changed()
	})
	s.aiSettingField(c, "ai.kind", func(title string) {
		options := []ui.Option{
			{Value: "openai", Label: i18n.T("ai.openai")},
			{Value: "ollama", Label: i18n.T("ai.ollama")},
			{Value: "lmstudio", Label: i18n.T("ai.lmstudio")},
		}
		ui.Select(c, ui.Field(p, func(v *ai.Provider) *string { return &v.Kind }), options).A11yLabel(title).Disabled(busy).Layout(layout.Grow(1), layout.MinW(0)).Changed()
	})
	s.aiSettingField(c, "ai.endpoint", func(title string) {
		placeholder := "https://"
		switch p.Peek().Kind {
		case "ollama":
			placeholder = "http://localhost:11434/v1"
		case "lmstudio":
			placeholder = "http://localhost:1234/v1"
		}
		previous, _ := ai.NormalizeEndpoint(p.Peek().Endpoint)
		if aiField(c, title, ui.Field(p, func(v *ai.Provider) *string { return &v.Endpoint }), busy).Placeholder(placeholder).Changed() {
			d.models, d.status, d.detail, d.elapsed = nil, "", "", ""
			current, _ := ai.NormalizeEndpoint(p.Peek().Endpoint)
			if current != previous {
				draft.keySignal().Set("")
			}
		}
	})
	s.aiSettingField(c, "ai.key", func(title string) {
		placeholder := "ai.keyOptional"
		if draft.original.ID != "" {
			placeholder = "ai.keyKeep"
		}
		aiField(c, title, draft.keySignal(), busy || draft.clearKeySignal().Peek()).Password().VisibilityToggle(false).Placeholder(i18n.T(placeholder)).Changed()
		if draft.original.ID != "" {
			if ui.Checkbox(c, i18n.T("ai.clearKey"), draft.clearKeySignal()).Disabled(busy).Changed() && draft.clearKeySignal().Peek() {
				draft.keySignal().Set("")
			}
		}
	})
	s.aiSettingField(c, "ai.model", func(title string) {
		aiField(c, title, ui.Field(p, func(v *ai.Provider) *string { return &v.Model }), busy).Changed()
		aiButton(c, "ai.models", busy, func() { s.startAIProbe(aiFetchModels, "") })
	})
	if len(d.models) > 0 {
		s.aiSettingField(c, "ai.modelList", func(title string) {
			options := make([]ui.Option, 0, len(d.models))
			for _, model := range d.models {
				options = append(options, ui.Option{Value: model, Label: model})
			}
			ui.Select(c, ui.Field(p, func(v *ai.Provider) *string { return &v.Model }), options).A11yLabel(title).Placeholder(title).Disabled(busy).
				Layout(layout.Grow(1), layout.MinW(0)).Changed()
		})
	}
	s.aiSettingField(c, "ai.tokens", func(title string) { aiField(c, title, draft.tokensSignal(), busy).Changed() })
	if endpoint, err := ai.NormalizeEndpoint(p.Peek().Endpoint); err == nil {
		if !ai.IsLocal(endpoint) && strings.HasPrefix(endpoint, "http://") {
			ui.Text(c, i18n.T("ai.insecure")).Size(12).Color(s.palette().Ink2)
		}
		if draft.original.ID != "" && draft.original.Endpoint != endpoint {
			ui.Text(c, i18n.T("ai.keyEndpointChanged")).Size(12).Color(s.palette().Ink2)
		}
	}
}

func (s *Shell) drawAIProviderActions(c *ui.Context, defaultID string) {
	d := &s.aiSettings
	ui.Row(c, func() {
		if task := d.active; task != nil {
			ui.Text(c, i18n.T(string(task.kind))).Size(13).Color(s.palette().Ink2)
			aiButton(c, "ai.cancel", false, func() {
				d.stop()
				d.status = "ai.canceled"
			})
			return
		}
		aiButton(c, "ai.test", false, func() { s.startAIProbe(aiTestModel, "") })
		if id := d.draft.original.ID; id != "" {
			if id != defaultID {
				aiButton(c, "ai.makeDefault", false, s.setDefaultAIProvider)
			}
			aiButton(c, "ai.delete", false, func() { d.deleting = true })
		}
		ui.Spacer(c)
		if ui.Button(c, i18n.T("ai.save")).Primary().Size(ui.Small).AutoInsertSpace(false).Clicked() {
			s.saveAIProvider()
			widget.Changed(c)
		}
	}, layout.Gap(6), layout.Middle())
}

func (s *Shell) drawAIStatus(c *ui.Context) {
	d := &s.aiSettings
	if d.status == "" {
		return
	}
	status := i18n.T(d.status, "elapsed", d.elapsed)
	if strings.HasPrefix(d.elapsed, "HTTP ") {
		status += " (" + d.elapsed + ")"
	}
	ui.Text(c, status).Size(13).Color(s.palette().Ink)
	if d.detail != "" {
		ui.Text(c, d.detail).Size(12).Color(s.palette().Ink2)
	}
}

func (s *Shell) drawAIInstall(c *ui.Context) {
	ui.Div(c, layout.H(1)).Bg(s.palette().Hair)
	ui.Text(c, i18n.T("ai.install")).Size(12).Color(s.palette().Ink3)
	if s.aiServices.openURL != nil && ui.Link(c, i18n.T("ai.ollamaLink")).Clicked() {
		if s.aiServices.openURL() != nil {
			s.aiSettings.status = "ai.errorLink"
		}
		widget.Changed(c)
	}
}

func (s *Shell) aiSettingField(c *ui.Context, key string, control func(string)) {
	title := i18n.T(key)
	ui.Row(c, func() {
		label(c, title, 13, s.palette().Ink).Ellipsis().Layout(layout.W(156), layout.Shrink(0))
		control(title)
	}, layout.Gap(8), layout.Middle())
}

func aiField(c *ui.Context, title string, value *ui.Signal[string], disabled bool) *ui.InputW {
	return ui.Input(c, value).A11yLabel(title).Size(ui.Small).Disabled(disabled).Layout(layout.Grow(1), layout.MinW(0))
}

func aiButton(c *ui.Context, key string, disabled bool, action func()) {
	if ui.Button(c, i18n.T(key)).Size(ui.Small).Disabled(disabled).AutoInsertSpace(false).Clicked() {
		action()
		widget.Changed(c)
	}
}
