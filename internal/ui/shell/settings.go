package shell

import (
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/sys/hotkey"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/store"
	"onepage-office/internal/ui/keys"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

// aboutSettingsTab 是 settingSections 里「关于」的下标（检查更新在那里）。
const aboutSettingsTab = 5

var settingSections = i18n.ByLocale(func() [][2]string {
	return [][2]string{{i18n.T("ribbon.toolbar.general"), "gear"}, {i18n.T("settings.appearance"), "moon"}, {i18n.T("settings.saveBackup"), "save"}, {i18n.T("word.review.edit"), "text"}, {i18n.T("settings.keyboardShortcuts"), "cmd"}, {i18n.T("settings.about"), "info"}, {i18n.T("m6d.translation"), "conv"}, {i18n.T("m6d.screenRecord"), "video"}, {i18n.T("ai.tab"), "ai"}}
})

var languageOptions = []ui.Option{
	{Value: "zh-CN", Label: "简体中文"},
	{Value: "zh-TW", Label: "繁體中文"},
	{Value: "en", Label: "English"},
	{Value: "ja", Label: "日本語"},
	{Value: "ko", Label: "한국어"},
}

func (s *Shell) drawLanguageSetting(c *ui.Context) {
	name := i18n.T("settings.language.label")
	s.settingRow(c, name, "", func() {
		settings := s.st.Settings()
		locked := s.st.Policy().Language != ""
		options := append([]ui.Option{{Value: "system", Label: i18n.T("settings.language.system")}}, languageOptions...)
		value := settings.Locale
		if value == "" {
			value = "system"
		}
		if locked {
			s.drawPolicyLock(c)
		}
		if !bindField(c, &value, func(signal *ui.Signal[string]) *ui.SelectW {
			// TODO(signals-field)
			return ui.Select(c, signal, options).Width(180).A11yLabel(name).Disabled(locked)
		}).Changed() {
			return
		}
		if value == "system" {
			value = ""
		}
		i18n.SetLocale(value)
		settings.Locale = value
		if err := s.st.SaveSettings(settings); err != nil {
			widget.Toast(i18n.T("settings.saveError", "error", err))
		}
		widget.Changed(c)
	})
}

func (s *Shell) openSettings(tab int) {
	s.settingsOpen, s.settingsTab = true, tab
	s.about.showLicenses = false
	s.aiSettings.reset()
	s.resetWordTranslationSettings()
	v := s.st.Settings()
	s.recordingMinutes = strconv.Itoa(int(v.ScreenRecordingLimit() / time.Minute))
	s.recordingShortcut = v.ScreenStopShortcut()
}

func (s *Shell) toggleTheme() {
	name := "dark"
	if s.palette().App != theme.Light().App {
		name = "light"
	}
	s.changeTheme(name)
}

func (s *Shell) changeTheme(name string) {
	s.SetTheme(name)
	v := s.st.Settings()
	v.Theme = name
	if err := s.st.SaveSettings(v); err != nil {
		widget.Toast(i18n.T("settings.couldnTSaveSettings") + err.Error())
	}
}

func (s *Shell) changeChrome(name string) {
	p := keys.Current()
	switch name {
	case "mac":
		p = keys.Mac
	case "win":
		p = keys.Win
	}
	s.SetChrome(p)
	v := s.st.Settings()
	v.Chrome = name
	if err := s.st.SaveSettings(v); err != nil {
		widget.Toast(i18n.T("settings.couldnTSaveSettings") + err.Error())
	}
}

func (s *Shell) drawSettings(c *ui.Context) {
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("settings.title"), Width: 680, OK: i18n.T("settings.done"), NoCancel: true, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Row(c, func() {
			ui.Column(c, func() {
				for i, section := range settingSections() {
					active := i == s.settingsTab
					box := ui.Row(c, func() {
						s.symbol(c, section[1], 15, p.Ink2)
						t := label(c, section[0], 13, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
						if active {
							t.Color(p.Ink).Weight(text.Weight(600))
						}
					}, layout.H(32), layout.Middle(), layout.Gap(8), layout.PadVH(0, 10)).Radius(6)
					if active {
						box.Bg(p.Panel).A11yState(a11y.Selected)
					}
					if buttonHit(c, box, section[0], false, p.Hover).Clicked {
						if i != aiSettingsTab {
							s.aiSettings.reset()
						}
						s.settingsTab = i
						widget.Changed(c)
					}
				}
			}, layout.W(149), layout.Shrink(0), layout.PadVH(10, 8)).Bg(p.Panel2)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			if s.settingsTab == aboutSettingsTab && s.about.showLicenses {
				ui.Column(c, func() { s.drawThirdPartyLicenses(c) },
					layout.H(400), layout.Grow(1), layout.MinW(0), layout.PadVH(16, 20))
				return
			}
			ui.Scroll(c, func() {
				label(c, settingSections()[s.settingsTab][0], 15, p.Ink).Weight(text.Weight(700)).
					Layout(layout.Margin(geom.Insets{Bottom: 6}))
				s.drawSettingsSection(c)
			}, layout.H(400), layout.Grow(1), layout.MinW(0), layout.PadVH(16, 20))
		}, layout.H(400))
	}}, &s.settingsOpen)
	if !s.settingsOpen && s.aiSettings.draft != nil {
		s.aiSettings.reset()
	}
}

func (s *Shell) drawSettingsSection(c *ui.Context) {
	p := s.palette()
	v := s.st.Settings()
	switch s.settingsTab {
	case 0:
		s.drawStartupAndFormat(c, v)
		s.drawLanguageSetting(c)
		s.drawManagedFeatures(c)
		s.drawDefaultPDFSetting(c)
	case 1:
		s.settingRow(c, i18n.T("pdf.right.theme"), "", func() {
			s.segment(c, v.Theme, [][2]string{{"system", i18n.T("settings.useSystemSetting")}, {"light", i18n.T("ribbon.toolbar.light")}, {"dark", i18n.T("settings.dark")}, {"highContrast", i18n.T("settings.highContrast")}}, s.changeTheme)
		})
		s.settingRow(c, i18n.T("settings.interfaceStyle"), "", func() {
			s.segment(c, v.Chrome, [][2]string{{"auto", i18n.T("settings.automatic")}, {"mac", "Mac"}, {"win", "Windows"}}, s.changeChrome)
		})
		s.drawAppearancePreferences(c, v)
		s.settingRow(c, i18n.T("ribbonview.ribbon"), i18n.T("settings.doubleClickATabToCollapseTheRibbon"), func() {
			title := i18n.T("settings.collapseTheRibbon")
			if s.collapsed {
				title = i18n.T("settings.expandTheRibbon")
			}
			if ui.Button(c, title).AutoInsertSpace(false).Clicked() {
				s.collapsed = !s.collapsed
			}
		})
	case 2:
		s.drawBackupPreferences(c, v)
	case 3:
		s.drawEditingPreferences(c, v)
	case 4:
		s.settingRow(c, i18n.T("accessibility.keyboardPointer"), "", func() {
			label(c, "Ctrl+Shift+F8", 12, p.Ink3).Code()
		})
		seen := map[string]bool{}
		for _, command := range s.reg.Search("") {
			if command.Shortcut == "" || command.Label == "" || seen[command.Label] {
				continue
			}
			seen[command.Label] = true
			s.settingRow(c, command.Label, widget.StageHint(command.Stage), func() {
				label(c, keys.Label(command.Shortcut, s.chrome), 12, p.Ink3).Code()
			})
		}
	case 5:
		s.drawAbout(c)
	case 6:
		s.drawWordTranslationSettings(c)
	case 7:
		s.drawScreenRecordingSettings(c)
	case aiSettingsTab:
		s.drawAISettings(c, v.AI)
	}
}

func (s *Shell) drawScreenRecordingSettings(c *ui.Context) {
	minutesLabel := i18n.T("capture.recordingLimit")
	s.settingRow(c, minutesLabel, i18n.T("capture.restoreToStop"), func() {
		bindField(c, &s.recordingMinutes, func(signal *ui.Signal[string]) *ui.InputW {
			// TODO(signals-field)
			return ui.Input(c, signal).A11yLabel(minutesLabel).Layout(layout.W(95), layout.Shrink(0))
		})
	})
	if runtime.GOOS == "linux" {
		shortcutLabel := i18n.T("capture.stopShortcut")
		s.settingRow(c, shortcutLabel, "", func() {
			bindField(c, &s.recordingShortcut, func(signal *ui.Signal[string]) *ui.InputW {
				// TODO(signals-field)
				return ui.Input(c, signal).A11yLabel(shortcutLabel).Layout(layout.W(145), layout.Shrink(0))
			})
		})
	}
	saved := false
	ui.Row(c, func() {
		ui.Spacer(c)
		saved = ui.Button(c, i18n.T("capture.saveSettings")).AutoInsertSpace(false).Primary().Clicked()
	}, layout.PadVH(14, 0))
	if saved {
		minutes, err := strconv.Atoi(strings.TrimSpace(s.recordingMinutes))
		if err != nil || minutes < 1 || minutes > store.MaxScreenRecordingMinutes {
			widget.Toast(i18n.T("capture.invalidLimit", "max", store.MaxScreenRecordingMinutes))
			return
		}
		v := s.st.Settings()
		v.ScreenRecordingMinutes = minutes
		if runtime.GOOS == "linux" {
			shortcut := strings.TrimSpace(s.recordingShortcut)
			if shortcut != "" && hotkey.Validate(shortcut) != nil {
				widget.Toast(i18n.T("capture.invalidShortcut"))
				return
			}
			v.ScreenRecordingShortcut = shortcut
			s.recordingShortcut = v.ScreenStopShortcut()
		}
		if err := s.st.SaveSettings(v); err != nil {
			widget.Toast(i18n.T("settings.saveError", "error", err))
		} else {
			widget.Toast(i18n.T("capture.settingsSaved"))
		}
	}
}

func (s *Shell) settingRow(c *ui.Context, title, desc string, control func()) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Column(c, func() {
			label(c, title, 13, p.Ink).Ellipsis().Layout(layout.MinW(0))
			if desc != "" {
				ui.Text(c, desc).Size(12).LineHeight(18).Color(p.Ink3)
			}
		}, layout.Grow(1), layout.MinW(0), layout.Gap(2))
		control()
	}, layout.Gap(16), layout.Middle(), layout.PadVH(11, 0))
	ui.Div(c, layout.H(1)).Bg(p.Hair)
}

func (s *Shell) segment(c *ui.Context, current string, options [][2]string, run func(string)) {
	p := s.palette()
	ui.Row(c, func() {
		for _, option := range options {
			on := current == option[0]
			fg, bg := p.Ink2, p.Panel
			if on {
				fg, bg = p.OnAccent, p.Accent
			}
			box := ui.Row(c, func() { label(c, option[1], 13.4, fg) }, layout.H(28), layout.PadVH(0, 13), layout.Middle()).
				Radius(14).Bg(bg)
			if on {
				box.A11yState(a11y.Selected)
			}
			if buttonHit(c, box, option[1], false, bg).Clicked {
				run(option[0])
				widget.Changed(c)
			}
		}
	}, layout.Pad(3), layout.Shrink(0)).Bg(p.Panel).Border(1, p.Line).Radius(18)
}
