package shell

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
	"onepage-office/internal/ui/widget"
)

type preferenceDialogs struct {
	openFolder func(string) error
	pickFolder func(string) (string, error)
	defaultPDF func() error
}

func (s *Shell) bindPreferenceDialogs(app *tango.App, surface *tango.Surface) {
	s.preferences = preferenceDialogs{
		openFolder: func(path string) error { return systemshell.OpenPath(app, path) },
		pickFolder: func(path string) (string, error) {
			paths, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("settings.backupLocation"), Directory: path, PickFolders: true, CanCreateDirs: true})
			if err != nil {
				return "", err
			}
			if len(paths) == 0 {
				return "", dialog.ErrCanceled
			}
			return paths[0], nil
		},
		defaultPDF: func() error {
			_, err := dialog.Message(app, dialog.MessageOptions{Parent: surface, Title: i18n.T("settings.defaultPdfApp"), Message: defaultPDFInstructions()})
			return err
		},
	}
}

func defaultPDFInstructions() string {
	switch runtime.GOOS {
	case "darwin":
		return i18n.T("settings.defaultPdf.mac")
	case "windows":
		return i18n.T("settings.defaultPdf.windows")
	default:
		return i18n.T("settings.defaultPdf.linux")
	}
}

func (s *Shell) savePreference(c *ui.Context, update func(*store.Settings)) {
	v := s.st.Settings()
	update(&v)
	if err := s.st.SaveSettings(v); err != nil {
		widget.Toast(i18n.T("settings.saveError", "error", err))
	}
	widget.Changed(c)
}

func (s *Shell) selectPreference(c *ui.Context, name, value string, options []ui.Option, update func(*store.Settings, string)) {
	s.settingRow(c, name, "", func() {
		if bindField(c, &value, func(signal *ui.Signal[string]) *ui.SelectW {
			// TODO(signals-field)
			return ui.Select(c, signal, options).Width(180).A11yLabel(name)
		}).Changed() {
			s.savePreference(c, func(v *store.Settings) { update(v, value) })
		}
	})
}

func (s *Shell) switchPreference(c *ui.Context, name, description string, off bool, update func(*store.Settings, bool)) {
	value := !off
	s.settingRow(c, name, description, func() {
		if bindField(c, &value, func(signal *ui.Signal[bool]) *ui.SwitchW {
			// TODO(signals-field)
			return ui.Switch(c, signal).A11yLabel(name)
		}).Changed() {
			s.savePreference(c, func(v *store.Settings) { update(v, !value) })
		}
	})
}

func (s *Shell) drawStartupAndFormat(c *ui.Context, v store.Settings) {
	s.selectPreference(c, i18n.T("settings.openOnStartup"), strconv.FormatBool(v.OpenLastFile), []ui.Option{
		{Value: "false", Label: i18n.T("settings.home")},
		{Value: "true", Label: i18n.T("settings.lastFile")},
	}, func(v *store.Settings, value string) { v.OpenLastFile = value == "true" })
	if s.drawManagedSaveFormat(c) {
		return
	}
	format := v.DefaultSaveFormat
	if format == "" {
		format = policy.OfficeOpenXML
	}
	s.selectPreference(c, i18n.T("settings.defaultFileFormat"), format, []ui.Option{
		{Value: policy.OfficeOpenXML, Label: i18n.T("policy.officeOpenXML")},
		{Value: policy.OpenDocument, Label: i18n.T("policy.openDocument")},
	}, func(v *store.Settings, value string) { v.DefaultSaveFormat = value })
}

func (s *Shell) StartupFile() string {
	if s.st.Settings().OpenLastFile {
		for _, recent := range s.st.Recents(kind.Home) {
			if !recent.Missing {
				return recent.Path
			}
		}
	}
	return ""
}

func (s *Shell) drawDefaultPDFSetting(c *ui.Context) {
	s.settingRow(c, i18n.T("settings.defaultPdfApp"), "", func() {
		if ui.Button(c, i18n.T("settings.setAsDefault")).AutoInsertSpace(false).Disabled(s.preferences.defaultPDF == nil).Clicked() {
			s.preferenceDialogError(s.preferences.defaultPDF())
		}
	})
}

func (s *Shell) drawAppearancePreferences(c *ui.Context, v store.Settings) {
	size := v.InterfaceFontSize
	if size == 0 {
		size = 14
	}
	s.selectPreference(c, i18n.T("settings.interfaceFontSize"), strconv.Itoa(size), ui.Opts("12", "14", "16"),
		func(v *store.Settings, value string) { v.InterfaceFontSize, _ = strconv.Atoi(value) })
	s.selectPreference(c, i18n.T("settings.ribbonButtons"), strconv.FormatBool(v.RibbonIconsOnly), []ui.Option{
		{Value: "false", Label: i18n.T("settings.iconsAndText")},
		{Value: "true", Label: i18n.T("settings.iconsOnly")},
	}, func(v *store.Settings, value string) { v.RibbonIconsOnly = value == "true" })
}

func (s *Shell) drawBackupPreferences(c *ui.Context, v store.Settings) {
	s.switchPreference(c, i18n.T("menubar.autoBackup"), i18n.T("settings.backUpYourWorkOnThisDeviceWhile"), v.DisableAutoBackup,
		func(v *store.Settings, off bool) { v.DisableAutoBackup = off })
	var intervals []ui.Option
	for _, n := range []int{1, 5, 10, 15} {
		value := strconv.Itoa(n)
		intervals = append(intervals, ui.Option{Value: value, Label: i18n.T("settings.backupMinutes", "minutes", value)})
	}
	s.selectPreference(c, i18n.T("settings.backupInterval"), strconv.Itoa(max(1, v.BackupMinutes)), intervals,
		func(v *store.Settings, value string) { v.BackupMinutes, _ = strconv.Atoi(value) })
	s.settingRow(c, i18n.T("settings.keepVersionHistory"), i18n.T("settings.keepAllVersionsFor24HoursOnePer"), func() {})
	s.drawHistoryLimit(c)
	dir := s.backupDirectory(v)
	s.settingRow(c, i18n.T("settings.backupLocation"), "", func() {
		ui.Row(c, func() {
			if ui.Button(c, i18n.T("settings.openFolder")).AutoInsertSpace(false).Disabled(s.preferences.openFolder == nil).Clicked() {
				err := os.MkdirAll(dir, 0700)
				if err == nil {
					err = s.preferences.openFolder(dir)
				}
				s.preferenceDialogError(err)
			}
			if ui.Button(c, i18n.T("settings.changeFolder")).AutoInsertSpace(false).Disabled(s.preferences.pickFolder == nil).Clicked() {
				path, err := s.preferences.pickFolder(dir)
				if err == nil {
					path, err = filepath.Abs(path)
				}
				if err == nil {
					err = s.changeBackupDirectory(path)
				}
				s.preferenceDialogError(err)
				widget.Changed(c)
			}
		}, layout.Gap(6), layout.Shrink(0))
	})
	ui.Text(c, dir).Size(interfaceTextSize(c, 12)).Color(s.palette().Ink3).
		Layout(layout.MinW(0), layout.Margin(geom.Insets{Top: 6}))
}

func (s *Shell) drawEditingPreferences(c *ui.Context, v store.Settings) {
	s.switchPreference(c, i18n.T("settings.checkSpellingAsYouType"), "", v.DisableLiveSpelling,
		func(v *store.Settings, off bool) { v.DisableLiveSpelling = off })
	s.switchPreference(c, i18n.T("settings.automaticallyUseChineseQuotationMarks"), "", v.DisableChineseQuotes,
		func(v *store.Settings, off bool) { v.DisableChineseQuotes = off })
	s.switchPreference(c, i18n.T("settings.automaticNumberedLists"), i18n.T("settings.typedListMarkers"), v.DisableAutoLists,
		func(v *store.Settings, off bool) { v.DisableAutoLists = off })
}

func (s *Shell) preferenceDialogError(err error) {
	if err != nil && !errors.Is(err, dialog.ErrCanceled) {
		widget.Toast(err.Error())
	}
}
