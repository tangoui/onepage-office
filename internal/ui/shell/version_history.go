package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/history"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type historyDrawer struct {
	path     string
	doc      *workspace.Doc
	versions []history.Version
	selected string
	confirm  history.Version
	restore  bool
	external bool
}

func (s *Shell) historyLimit() int64 {
	mb := s.st.Settings().HistoryLimitMB
	if mb == 0 {
		return history.DefaultLimit
	}
	return int64(mb) << 20
}

func (s *Shell) recordVersion(path string) {
	if doc := s.ws.FindPath(path); doc != nil {
		s.removeRecoveryCopy(doc)
	}
	if err := s.versions.Record(path, path, history.Saved, time.Now(), s.historyLimit()); err != nil {
		widget.Toast(i18n.T("shell.version_history.couldnTKeepVersionHistory") + err.Error())
	}
	if s.history.path == path {
		s.refreshHistory(path)
	}
}

func (s *Shell) refreshHistory(path string) {
	list, err := s.versions.List(path)
	if err != nil {
		widget.Toast(i18n.T("shell.version_history.couldnTReadVersionHistory") + err.Error())
	}
	s.history.versions = list
}

func (s *Shell) openHistory() {
	doc := s.ws.Active()
	if doc.Path == "" {
		widget.Toast(i18n.T("shell.version_history.saveTheFileToViewItsVersionHistory"))
		return
	}
	s.history = historyDrawer{doc: doc, path: doc.Path}
	s.refreshHistory(doc.Path)
}

func (s *Shell) drawHistory(c *ui.Context) {
	h := &s.history
	doc := s.ws.Active()
	if h.path == "" || h.path != doc.Path {
		return
	}
	h.doc = doc
	p := s.palette()
	top := float32(76)
	if !s.collapsed {
		top += 86
	}
	ui.Overlay(c, ui.OverlayOptions{Place: ui.ScreenTopRight, ShiftY: top}, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				label(c, i18n.T("shell.filemenu.versionHistory"), 14, p.Ink).Weight(text.Weight(600)).Layout(layout.Grow(1))
				x := ui.Row(c, func() { s.symbol(c, "x", 15, p.Ink2) }, layout.Size(22, 22), layout.Center(), layout.Middle()).Radius(5)
				if buttonHit(c, x, i18n.T("shell.version_history.turnOffVersionHistory"), false, p.Hover).Clicked {
					s.history = historyDrawer{}
					widget.Changed(c)
				}
			}, layout.H(49), layout.PadVH(0, 14), layout.Middle())
			ui.Div(c, layout.H(1)).Bg(p.Line)
			ui.Column(c, func() {
				ui.Paragraph(c, i18n.T("shell.version_history.keepAVersionEachTimeYouSaveAll")).Size(12).Color(p.Ink3)
			}, layout.Padding(geom.Insets{Top: 10, Bottom: 4, Left: 14, Right: 14}), layout.Shrink(0))
			ui.Scroll(c, func() {
				status := i18n.T("shell.version_history.matchesTheFileOnDisk")
				if doc.Dirty {
					status = i18n.T("pdf.unsavedChanges")
				}
				s.drawHistoryRow(c, "", i18n.T("shell.version_history.currentVersion"), status, history.Version{})
				for _, version := range h.versions {
					ui.Key(c, version.ID, func() {
						source := i18n.T("shell.commands.save")
						if version.Source == history.Backup {
							source = i18n.T("menubar.autoBackup")
						}
						s.drawHistoryRow(c, version.ID, historyTime(version.Time),
							source+" · "+historySize(version.Size), version)
					})
				}
			}, layout.Grow(1), layout.MinH(0))
		}, layout.W(300), layout.H(max(130, c.Size().H-top-30))).Bg(p.Panel).Border(1, p.Line).Shadow(paperShadow())
	})
	if h.restore {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("shell.version_history.restoreEarlierVersion"), Width: 420, Centered: true, OK: i18n.T("shell.commands.redo"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if h.external {
						ui.Paragraph(c, i18n.T("shell.version_history.anotherProgramModifiedTheFileRestoringThisVersion")).Size(13).Color(p.Err)
					}
					ui.Paragraph(c, fmt.Sprintf(i18n.T("shell.version_history.restoreToTheVersionFromTheCurrentVersion"), doc.Title, historyTime(h.confirm.Time))).Size(13).Color(p.Ink2)
				}, layout.Pad(16), layout.Gap(8))
			},
			OnOK: func() bool {
				return s.restoreVersion(doc, h.confirm, h.external)
			},
		}, &h.restore)
	}
}

func (s *Shell) drawHistoryRow(c *ui.Context, id, title, subtitle string, v history.Version) {
	h, p, accent := &s.history, s.palette(), s.accent()
	selected := h.selected == id
	box := ui.Column(c, func() {
		row := ui.Row(c, func() {
			dot := ui.Div(c, layout.Size(9, 9), layout.Margin(geom.Insets{Top: 5}), layout.Shrink(0)).Border(2, accent).Radius(5)
			if selected {
				dot.Bg(accent)
			}
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, title, 13, p.Ink).Weight(text.Weight(600))
					if id == "" {
						label(c, i18n.T("shell.version_history.editing"), 10.5, accent)
					}
				}, layout.Gap(6), layout.Middle())
				label(c, subtitle, 12, p.Ink3)
			}, layout.Gap(2), layout.Grow(1))
		}, layout.PadVH(10, 14), layout.Gap(10), layout.Shrink(0))
		if buttonHit(c, row, title, false, p.Hover).Clicked {
			h.selected = id
			widget.Changed(c)
		}
		if selected && id != "" {
			ui.Row(c, func() {
				if ui.Button(c, i18n.T("ribbon.toolbar.preview")).Clicked() {
					s.openHistoryPreview(h.doc, v)
					widget.Changed(c)
				}
				if ui.Button(c, i18n.T("shell.version_history.restoreThisVersion")).Clicked() {
					h.confirm, h.restore, h.external = v, true, false
					widget.Changed(c)
				}
			}, layout.Padding(geom.Insets{Left: 33, Bottom: 10}), layout.Gap(6))
		}
	})
	if selected {
		box.Bg(p.KindSoft(h.doc.Kind))
	}
}

func historyTime(t time.Time) string {
	t = t.Local()
	if t.Format(time.DateOnly) == time.Now().Format(time.DateOnly) {
		return i18n.T("home.today") + t.Format("15:04")
	}
	if t.Format(time.DateOnly) == time.Now().AddDate(0, 0, -1).Format(time.DateOnly) {
		return i18n.T("home.yesterday") + t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

func historySize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
	}
	return fmt.Sprintf("%d B", size)
}

func (s *Shell) drawHistoryLimit(c *ui.Context) {
	value := strconv.FormatInt(s.historyLimit()>>20, 10)
	s.settingRow(c, i18n.T("shell.version_history.versionHistorySizeLimit"), i18n.T("shell.version_history.localVersionHistoryPerFile"), func() {
		input := bindField(c, &s.historyLimitText, func(signal *ui.Signal[string]) *ui.InputW {
			// TODO(signals-field)
			return ui.Input(c, signal).A11yLabel(i18n.T("shell.version_history.versionHistorySizeLimit")).Layout(layout.W(72))
		})
		if s.historyLimitText == "" {
			s.historyLimitText = value
		}
		apply := func() {
			mb, err := strconv.Atoi(s.historyLimitText)
			if err != nil || mb < 1 || mb > 100000 {
				widget.Toast(i18n.T("shell.version_history.enterASizeFrom1To100000Mb"))
				return
			}
			settings := s.st.Settings()
			settings.HistoryLimitMB = mb
			if err := s.st.SaveSettings(settings); err != nil {
				widget.Toast(i18n.T("settings.couldnTSaveSettings") + err.Error())
			}
		}
		if input.Submitted() {
			apply()
		}
		label(c, "MB", 12, s.palette().Ink3)
		if ui.Button(c, i18n.T("pdf.redact.apply")).Clicked() {
			apply()
		}
	})
}

func (s *Shell) restoreVersion(doc *workspace.Doc, v history.Version, overwrite bool) bool {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "onepage-office-history-*")
	if err != nil {
		widget.Toast(i18n.T("shell.version_history.couldnTRestore") + err.Error())
		return false
	}
	defer os.RemoveAll(dir)
	current := filepath.Join(dir, filepath.Base(doc.Path))
	var origin os.FileInfo
	switch payload := doc.Payload.(type) {
	case *wordDocument:
		origin = payload.origin
	case *xlsDocument:
		if !payload.commitBeforeSave() || payload.calculating {
			widget.Toast(i18n.T("shell.version_history.waitForTheWorkbookToFinishCalculating"))
			return false
		}
		origin = payload.source.info
	case *pptDocument:
		origin = payload.origin
	case *pdfDocument:
		origin = payload.Session.SourceInfo()
	default:
		return false
	}
	err = s.writeBackupCopy(ctx, doc, current)
	if overwrite {
		origin = nil
	}
	if err == nil {
		err = s.versions.Restore(ctx, doc.Path, v.ID, current, origin, time.Now(), s.historyLimit())
	}
	if errors.Is(err, history.ErrExternalChange) {
		s.history.external = true
		return false
	}
	if err != nil {
		widget.Toast(i18n.T("shell.version_history.couldnTRestore") + err.Error())
		return false
	}
	path := doc.Path
	s.finishClose(doc)
	s.OpenPaths([]string{path})
	s.history.doc = s.ws.FindPath(path)
	s.history.selected = ""
	s.refreshHistory(path)
	widget.Toast(i18n.T("shell.version_history.versionFrom") + historyTime(v.Time) + i18n.T("shell.version_history.restored"))
	return true
}
