package shell

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/service/updater"
	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/appinfo"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/update"
	"onepage-office/internal/ui/widget"
)

type aboutState struct {
	ctx          context.Context
	post         func(func())
	restart      func()
	openURL      func(string) error
	source       *updater.Updater
	busy         bool
	status       string
	release      *updater.Release
	licenses     []appinfo.ThirdPartyLicense
	showLicenses bool
}

func (s *Shell) StartUpdates(ctx context.Context, app *tango.App, runner *ui.Runner, manifestURL, publicKey string) {
	post := s.notifyAfterPost(runner.Post)
	source, err := update.NewSource(manifestURL, publicKey, "")
	state := aboutState{
		ctx: ctx, post: post, restart: app.Quit, source: source,
		openURL: func(url string) error { return systemshell.OpenURL(app, url) },
	}
	if err == nil {
		outcome, err := source.Confirm()
		switch {
		case err != nil:
			state.status = i18n.T("about.couldnTConfirmTheUpdate") + err.Error()
		case outcome.Status == updater.StatusRolledBack:
			state.status = i18n.T("about.updateFailedRestoredVersion") + outcome.From
			widget.Toast(state.status)
		}
	}
	post(func() { s.about = state })
	if source == nil || s.st.Policy().DisableAutoUpdate {
		return
	}
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				post(func() { s.checkForUpdates(false) })
				timer.Reset(24 * time.Hour)
			}
		}
	}()
}

func (s *Shell) checkForUpdates(manual bool) {
	a := &s.about
	if a.busy {
		return
	}
	if a.source == nil {
		widget.Toast(i18n.T("about.updateSourceHasnTBeenConfigured"))
		return
	}
	a.busy, a.status = true, i18n.T("about.checkingForUpdates")
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		release, err := a.source.Check(ctx)
		a.post(func() {
			a.busy, a.release = false, release
			switch {
			case err != nil:
				a.status = i18n.T("about.couldnTCheckForUpdates") + err.Error()
			case release == nil:
				a.status = i18n.T("about.youReUpToDate")
			default:
				a.status = i18n.T("about.newVersionAvailable") + release.Version
				if !update.CanInstall(release.Format, runtime.GOOS, os.Getenv("APPIMAGE")) {
					a.status += i18n.T("about.useYourSystemPackageManagerToUpdate")
				}
			}
			switch {
			case !manual && release != nil && update.CanInstall(release.Format, runtime.GOOS, os.Getenv("APPIMAGE")):
				// 自动检查时设置窗口没开，告诉用户去哪里安装。
				widget.Toast(a.status + i18n.T("about.installFromAbout"))
			case manual || release != nil:
				widget.Toast(a.status)
			}
		})
	}()
}

func (s *Shell) canRestartForUpdate() bool {
	for _, doc := range s.ws.Docs() {
		if doc.Dirty {
			return false
		}
		if x, ok := doc.Payload.(*xlsDocument); ok && x.edit != nil {
			return false
		}
		if pdf, ok := doc.Payload.(*pdfDocument); ok && pdf.inlineText != nil {
			return false
		}
	}
	return true
}

func (s *Shell) installUpdate() {
	a := &s.about
	release := a.release
	if a.busy || release == nil || !update.CanInstall(release.Format, runtime.GOOS, os.Getenv("APPIMAGE")) {
		return
	}
	if !s.canRestartForUpdate() {
		widget.Toast(i18n.T("about.saveYourOpenDocumentsBeforeInstallingTheUpdate"))
		return
	}
	a.busy, a.status = true, i18n.T("about.downloadingUpdate")
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
		defer cancel()
		dir, err := os.MkdirTemp("", "onepage-office-update-")
		var payload *updater.Payload
		if err == nil {
			payload, err = a.source.Download(ctx, release, dir)
		}
		if err != nil {
			if dir != "" {
				_ = os.RemoveAll(dir)
			}
			a.post(func() { a.updateFailed(err) })
			return
		}
		stopCleanup := context.AfterFunc(a.ctx, func() { _ = os.RemoveAll(dir) })
		// Apply stages the replacement synchronously. Recheck for edits on
		// the UI thread immediately before staging and quitting.
		a.post(func() {
			stopCleanup()
			defer os.RemoveAll(dir)
			if !s.canRestartForUpdate() {
				a.busy, a.status = false, i18n.T("about.saveYourOpenDocumentsBeforeInstallingTheUpdate")
				widget.Toast(a.status)
				return
			}
			if err := a.source.Apply(payload); err != nil {
				a.updateFailed(err)
				return
			}
			a.restart()
		})
	}()
}

func (a *aboutState) updateFailed(err error) {
	a.busy, a.status = false, fmt.Sprintf(i18n.T("about.updateFailed"), err)
	widget.Toast(a.status)
}

func (s *Shell) drawAbout(c *ui.Context) {
	p := s.palette()
	a := &s.about
	if a.showLicenses {
		return
	}
	ui.Column(c, func() {
		initial, _ := utf8.DecodeRuneInString(i18n.T("app.name"))
		ui.Row(c, func() { label(c, string(initial), 24, p.OnAccent).Weight(text.Weight(700)) },
			layout.Size(56, 56), layout.Center(), layout.Middle(), layout.Margin(geom.Insets{Bottom: 12})).Bg(p.Accent).Radius(14)
		label(c, i18n.T("app.name"), 16, p.Ink).Weight(text.Weight(700))
		label(c, i18n.T("about.version")+appinfo.Version+i18n.T("about.openSourceSoftware"), 12.5, p.Ink3).
			Layout(layout.Margin(geom.Insets{Top: 4, Bottom: 14}))
		if s.aboutButton(c, i18n.T("about.checkForUpdates"), a.busy) {
			s.checkForUpdates(true)
			widget.Changed(c)
		}
		if a.status != "" {
			ui.Text(c, a.status).Color(p.Ink3).Size(12.5).Layout(layout.Margin(geom.Insets{Top: 8}))
		}
		if a.release != nil && update.CanInstall(a.release.Format, runtime.GOOS, os.Getenv("APPIMAGE")) {
			if s.aboutButton(c, i18n.T("about.downloadAndRestart"), a.busy) {
				s.installUpdate()
				widget.Changed(c)
			}
		}
	}, layout.AlignItems(layout.AlignCenter), layout.Margin(geom.Insets{Top: 28, Bottom: 12}))
	s.settingRow(c, i18n.T("about.license"), "", func() { label(c, appinfo.License, 12.5, p.Ink3) })
	s.settingRow(c, i18n.T("about.thirdPartyComponents"), i18n.T("about.openSourceLibrariesForPdfRenderingSpreadsheetFile"), func() {
		if s.aboutButton(c, i18n.T("about.view"), false) {
			entries, err := appinfo.ThirdPartyLicenses()
			if err != nil {
				widget.Toast(i18n.T("about.couldnTReadTheLicense") + err.Error())
				return
			}
			a.licenses, a.showLicenses = entries, true
			widget.Changed(c)
		}
	})
	s.settingRow(c, i18n.T("about.website"), "", func() {
		if strings.HasSuffix(appinfo.Website, ".invalid") || appinfo.Website == "" {
			label(c, i18n.T("about.tbd"), 12.5, p.Ink3)
			return
		}
		if s.aboutButton(c, i18n.T("about.openWebsite"), a.openURL == nil) {
			a.openLink(appinfo.Website)
			widget.Changed(c)
		}
	})
}

func (s *Shell) drawThirdPartyLicenses(c *ui.Context) {
	a := &s.about
	p := s.palette()
	label(c, i18n.T("settings.about"), 15, p.Ink).Weight(text.Weight(700)).
		Layout(layout.Margin(geom.Insets{Bottom: 6}))
	s.settingRow(c, i18n.T("about.thirdPartyComponents"), i18n.T("about.openSourceLicenses"), func() {
		if s.aboutButton(c, i18n.T("about.backToAbout"), false) {
			a.showLicenses = false
			widget.Changed(c)
		}
	})
	ui.VirtualList(c, len(a.licenses), 61, func(i int) {
		entry := a.licenses[i]
		description := entry.Component
		if entry.Source != "" {
			description += " · " + entry.Source
		}
		ui.Row(c, func() {
			ui.Column(c, func() {
				label(c, entry.Name, 13, p.Ink).Ellipsis().Layout(layout.MinW(0))
				label(c, description, 12, p.Ink3).LineHeight(18).Ellipsis().Layout(layout.MinW(0))
			}, layout.Grow(1), layout.MinW(0), layout.Gap(2))
			if s.aboutButton(c, i18n.T("about.fullLicenseText"), a.openURL == nil) {
				a.openLink(entry.URL)
				widget.Changed(c)
			}
		}, layout.H(60), layout.Gap(16), layout.Middle(), layout.PadVH(11, 0))
		ui.Div(c, layout.H(1)).Bg(p.Hair)
	}, layout.Grow(1), layout.MinH(0))
}

func (a *aboutState) openLink(url string) {
	if err := a.openURL(url); err != nil {
		widget.Toast(i18n.T("about.couldnTOpenTheLink") + err.Error())
	}
}

func (s *Shell) aboutButton(c *ui.Context, title string, disabled bool) bool {
	p := s.palette()
	box := ui.Row(c, func() { label(c, title, 13.5, p.Ink) },
		layout.H(30), layout.PadVH(0, 14), layout.Middle()).Bg(p.Panel).Border(1, p.Line).Radius(6)
	return buttonHit(c, box, title, disabled, p.Hover).Clicked && !disabled
}
