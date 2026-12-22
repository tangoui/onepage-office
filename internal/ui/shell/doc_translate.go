package shell

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/clipboard"
	"github.com/tangoui/tango/sys/securestore"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/translate"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

const translationSettingsTab = 6

type wordTranslationSettings struct {
	app  *tango.App
	form *ui.Signal[wordTranslationSettingsFormValues]
}

type wordTranslationSettingsFormValues struct {
	url string
	key string
}

func (d *wordTranslationSettings) urlSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordTranslationSettingsFormValues) *string { return &v.url })
}

func (d *wordTranslationSettings) keySignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordTranslationSettingsFormValues) *string { return &v.key })
}

func (s *Shell) bindWordTranslation(app *tango.App) {
	s.translation.app = app
}

func (s *Shell) resetWordTranslationSettings() {
	{
		var nextUrl string
		var nextKey string
		nextUrl, nextKey = s.st.Settings().TranslationURL, ""
		s.translation.urlSignal().Set(nextUrl)
		s.translation.keySignal().Set(nextKey)
	}
}

func (s *Shell) translationSecretName(endpoint string) string {
	return fmt.Sprintf("translation-%x", sha256.Sum256([]byte(s.st.DataDir()+"\x00"+endpoint)))
}

func (s *Shell) drawWordTranslationSettings(c *ui.Context) {
	if !s.TranslationAllowed() {
		s.settingRow(c, i18n.T("policy.translation"), "", func() {
			label(c, i18n.T("policy.disabled"), 13, s.palette().Ink2)
			s.drawPolicyLock(c)
		})
		return
	}
	cfg := &s.translation
	ui.Column(c, func() {
		p := s.palette()
		title := i18n.T("m6d.translationURL")
		label(c, title, 13, p.Ink2)
		ui.Input(c, cfg.urlSignal()).A11yLabel(title).Changed()
		title = i18n.T("m6d.translationAPIKey")
		label(c, title, 13, p.Ink2)
		ui.Input(c, cfg.keySignal()).Password().A11yLabel(title).Changed()
		ui.Text(c, i18n.T("m6d.translationSettingsHint")).Size(12).Color(p.Ink3)
		if ui.Button(c, i18n.T("shell.commands.save")).Clicked() {
			s.saveWordTranslationSettings()
			widget.Changed(c)
		}
	}, layout.Gap(8))
}

func (s *Shell) saveWordTranslationSettings() {
	if !s.TranslationAllowed() {
		return
	}
	cfg := &s.translation
	endpoint, err := translate.Endpoint(cfg.urlSignal().Peek())
	if err != nil && !errors.Is(err, translate.ErrUnconfigured) {
		widget.Toast(i18n.T("m6d.translationInvalidURL"))
		return
	}
	if endpoint != "" && cfg.keySignal().Peek() != "" {
		if cfg.app == nil || securestore.SetString(cfg.app, s.translationSecretName(endpoint), cfg.keySignal().Peek()) != nil {
			widget.Toast(i18n.T("m6d.translationKeyFailed"))
			return
		}
	}
	settings := s.st.Settings()
	settings.TranslationURL = endpoint
	if err := s.st.SaveSettings(settings); err != nil {
		widget.Toast(i18n.T("settings.couldnTSaveSettings") + err.Error())
		return
	}
	{
		var nextUrl string
		var nextKey string
		nextUrl, nextKey = endpoint, ""
		cfg.urlSignal().Set(nextUrl)
		cfg.keySignal().Set(nextKey)
	}
	widget.Toast(i18n.T("m6d.translationSaved"))
}

type translationResult struct {
	text string
	err  error
}

type wordTranslationState struct {
	hasSelection  bool
	scope, target string
	result        string
	cancel        context.CancelFunc
	done          *ui.Signal[*translationResult]
	openState     *ui.Signal[bool]
}

func (d *wordTranslationState) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (s *Shell) registerWordTranslation(add func(command.Command)) {
	add(command.Command{ID: "d:translate", Label: i18n.T("m6d.translation"), Enabled: func() bool { return s.wordReady() && s.TranslationAllowed() },
		Run: func(string) {
			v := s.activeDocument()
			v.translation.stop()
			v.translation = wordTranslationState{hasSelection: !v.editor.Selection.Empty(), scope: "all", target: "en", openState: ui.NewSignal[bool](true)}
			if v.translation.hasSelection {
				v.translation.scope = "selection"
			}
		}})
}

func (s *Shell) drawWordTranslation(c *ui.Context, v *wordDocument) {
	d := &v.translation
	if !d.openSignal().Get(c) {
		return
	}
	if d.done != nil {
		if result := d.done.Get(c); result != nil {
			d.stop()
			if result.err != nil {
				widget.Toast(i18n.T("m6d.translationFailed"))
			} else {
				d.result = result.text
			}
		}
	}
	address := s.st.Settings().TranslationURL
	modalControl := widget.Modal(c, d.openSignal(), i18n.T("m6d.translation"))
	modal := modalControl.Centered().Width(540).NoFooter().MaskClosable(false)
	modal.Body(func() {
		ui.Column(c, func() {
			if address == "" {
				ui.Text(c, i18n.T("m6d.translationUnconfigured")).Size(13).Color(s.palette().Ink2)
				if ui.Button(c, i18n.T("m6d.openTranslationSettings")).Clicked() {
					d.openSignal().Set(false)
					s.openSettings(translationSettingsTab)
					widget.Changed(c)
				}
				return
			}
			scope := []ui.Option{{Value: "all", Label: i18n.T("m6d.translateAll")}}
			if d.hasSelection {
				scope = append(scope, ui.Option{Value: "selection", Label: i18n.T("m6d.translateSelection")})
			}
			wordSelectValue(c, i18n.T("m6d.translateScope"), func() string { return d.scope }, func(next string) { d.scope = next }, scope)
			wordSelectValue(c, i18n.T("m6d.translateTo"), func() string { return d.target }, func(next string) { d.target = next },
				wordOptions([]string{"en", "zh", "ja", "ko", "de", "fr", "es"},
					[]string{i18n.T("m6d.languageEnglish"), i18n.T("m6d.languageChinese"), i18n.T("m6d.languageJapanese"),
						i18n.T("m6d.languageKorean"), i18n.T("m6d.languageGerman"), i18n.T("m6d.languageFrench"), i18n.T("m6d.languageSpanish")}))
			if d.result != "" {
				ui.Scroll(c, func() { ui.Text(c, d.result).Size(14) }, layout.H(170), layout.Pad(8)).
					Label(i18n.T("m6d.translationResult")).Bg(s.palette().Panel2)
			}
			ui.Row(c, func() {
				if d.done != nil {
					ui.Text(c, i18n.T("m6d.translating")).Size(13)
					if ui.Button(c, i18n.T("pdf.print.cancel")).Clicked() {
						d.stop()
					}
					return
				}
				if ui.Button(c, i18n.T("m6d.translateAction")).Clicked() {
					s.startWordTranslation(v, address)
					widget.Changed(c)
				}
				if d.result != "" && s.translation.app != nil && ui.Button(c, i18n.T("ribbon.toolbar.copy")).Clicked() {
					if err := clipboard.WriteText(s.translation.app, d.result); err != nil {
						widget.Toast(i18n.T("m6d.translationFailed"))
					}
				}
			}, layout.Middle(), layout.Gap(8))
		}, layout.Gap(11))
	})
	if !d.openSignal().Peek() {
		d.stop()
	}
}

func (s *Shell) startWordTranslation(v *wordDocument, endpoint string) {
	if !s.TranslationAllowed() {
		return
	}
	d := &v.translation
	text := v.editor.DocumentText()
	if d.scope == "selection" {
		text = v.editor.SelectedText()
	}
	if strings.TrimSpace(text) == "" {
		widget.Toast(i18n.T("m6d.noSpeechText"))
		return
	}
	app, keyName, target := s.translation.app, s.translationSecretName(endpoint), d.target
	ctx, cancel := context.WithCancel(context.Background())
	done := ui.NewSignal[*translationResult](nil)
	d.cancel, d.done, d.result = cancel, done, ""
	go func() {
		client := translate.Client{Endpoint: endpoint}
		if app != nil {
			client.APIKey, _ = securestore.GetString(app, keyName)
		}
		result, err := client.Translate(ctx, text, target)
		done.Set(&translationResult{text: result, err: err})
	}()
}

func (d *wordTranslationState) stop() {
	if d.cancel != nil {
		d.cancel()
	}
	d.cancel, d.done = nil, nil
}
