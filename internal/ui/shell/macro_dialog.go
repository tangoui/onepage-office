package shell

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/macro"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) registerMacros(add func(command.Command)) {
	add(command.Command{ID: "macros", Label: i18n.T("macro.manager"), Enabled: s.macroReady, Run: func(string) { s.openMacroManager() }})
}

func (s *Shell) appendMacroMenu(items []widget.MenuItem) []widget.MenuItem {
	if !s.macroReady() {
		return items
	}
	return slices.Insert(items, len(items)-3, widget.MenuItem{Label: i18n.T("macro.manager"), Icon: "code", Run: s.openMacroManager})
}

func (s *Shell) openMacroManager() {
	m := &s.macros
	m.owner = s.ws.Active()
	m.entries, m.status = nil, ""
	if storage := macroStorageFor(m.owner); storage != nil {
		scripts, err := macro.DecodeScripts(storage.MacroData())
		if err != nil {
			m.status = i18n.T("macro.libraryError")
		}
		for _, script := range scripts {
			m.entries = append(m.entries, macroEntry{name: script.Name, source: script.Source})
		}
		m.loadVBAMacros(storage)
		m.open, m.editing, m.index = true, false, -1
	}
}

func (s *Shell) drawMacroNotice(c *ui.Context, tab *workspace.Doc) {
	m := &s.macros
	docs := s.ws.Docs()
	for doc := range m.permissions {
		if !slices.Contains(docs, doc) {
			delete(m.permissions, doc)
		}
	}
	if run := m.run; run != nil {
		if !slices.Contains(docs, run.doc) && !run.stopping {
			run.cancel()
			run.stopping = true
		}
		slow := run.started.Add(macro.SlowAfter)
		if time.Now().Before(slow) {
			c.WakeAt(slow)
		}
		s.macroBar(c, i18n.T("macro.running"), func() {
			if run.stopping {
				ui.Text(c, i18n.T("macro.stopping"))
				return
			}
			if !time.Now().Before(slow) && ui.Button(c, i18n.T("macro.stop")).Clicked() {
				run.cancel()
				run.stopping = true
			}
		})
		return
	}
	storage := macroStorageFor(tab)
	if !macroStorageHasScripts(storage) {
		return
	}
	permission := s.macroPermission(tab)
	switch permission.Check() {
	case macro.ErrBlocked:
		s.macroBar(c, i18n.T("macro.policyBlocked"), nil)
	case macro.ErrDisabled:
		s.macroBar(c, i18n.T("macro.disabledNotice"), func() {
			if ui.Button(c, i18n.T("macro.enable")).Clicked() {
				permission.Enable()
				s.openMacroManager()
				widget.Changed(c)
			}
		})
	}
}

func (s *Shell) macroBar(c *ui.Context, message string, actions func()) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Text(c, message).Size(13).NoWrap().Ellipsis().Color(p.Ink).Layout(layout.Grow(1), layout.MinW(0))
		if actions != nil {
			actions()
		}
	}, layout.PadVH(5, 16), layout.Gap(12), layout.Middle(), layout.Shrink(0)).Bg(p.AccentSoft)
}

func (s *Shell) drawMacroManager(c *ui.Context) {
	m := &s.macros
	if m.owner != nil && m.owner != s.ws.Active() {
		m.open = false
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("macro.manager"), Width: 720, Centered: true,
		OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if m.editing {
					s.drawMacroEditor(c)
				} else {
					s.drawMacroList(c)
				}
				if m.status != "" {
					ui.Text(c, m.status).Color(s.palette().Err).Size(13)
				}
			}, layout.PadVH(14, 16), layout.Gap(10))
		},
	}, &m.open)
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("macro.result"), Width: 550, Centered: true,
		OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.TextArea(c, m.messageSignal()).A11yLabel(i18n.T("macro.result")).ReadOnly().Rows(6).Layout(layout.Margin(geom.VH(12, 16))).Changed()
		},
	}, &m.showMessage)
}

func (s *Shell) drawMacroList(c *ui.Context) {
	m := &s.macros
	writable := macroWritable(m.owner)
	permission := s.macroPermission(m.owner)
	selected := m.index >= 0 && m.index < len(m.entries)
	editable := selected && writable && !m.entries[m.index].readOnly
	editLabel := i18n.T("macro.edit")
	if selected && m.entries[m.index].readOnly {
		editLabel = i18n.T("macro.viewCode")
	}
	ui.Row(c, func() {
		if ui.Button(c, i18n.T("macro.new")).Disabled(!writable).Clicked() {
			s.beginMacroEditor(-1)
		}
		if ui.Button(c, editLabel).Disabled(!selected || (!writable && !m.entries[m.index].readOnly)).Clicked() {
			s.beginMacroEditor(m.index)
		}
		if ui.Button(c, i18n.T("macro.delete")).Disabled(!editable).Clicked() {
			s.deleteMacro(m.index)
		}
		if ui.Button(c, i18n.T("macro.run")).Primary().Disabled(!selected || permission.Check() != nil || !writable || m.run != nil).Clicked() {
			if err := s.runManagedMacro(m.entries[m.index]); err != nil {
				m.status = macroError(err)
			} else {
				m.open = false
			}
		}
	}, layout.Gap(8))
	if len(m.entries) == 0 {
		ui.Text(c, i18n.T("macro.empty")).Color(s.palette().Ink3)
		return
	}
	ui.Scroll(c, func() {
		ui.Column(c, func() {
			for i, entry := range m.entries {
				ui.Key(c, i, func() {
					b := ui.Button(c, entry.name).Layout(layout.Stretch())
					if m.index == i {
						b.Primary()
					}
					if b.Clicked() {
						m.index = i
					}
				})
			}
		}, layout.Gap(4), layout.PadVH(6, 6))
	}, layout.H(min(180, float32(len(m.entries)*40+12)))).Border(1, s.palette().Line).Radius(6)
	if permission.Check() == macro.ErrBlocked {
		ui.Text(c, i18n.T("macro.policyBlocked")).Size(13)
	}
	if permission.Check() == macro.ErrDisabled {
		if ui.Button(c, i18n.T("macro.enable")).Clicked() {
			permission.Enable()
		}
	}
}

func (s *Shell) beginMacroEditor(index int) {
	m := &s.macros
	m.index, m.editing, m.status = index, true, ""
	m.nameSignal().Set("")
	m.sourceSignal().Set("")
	if index >= 0 {
		{
			var nextName string
			var nextSource string
			nextName, nextSource = m.entries[index].name, m.entries[index].source
			m.nameSignal().Set(nextName)
			m.sourceSignal().Set(nextSource)
		}
	}
}

func (s *Shell) drawMacroEditor(c *ui.Context) {
	m := &s.macros
	readOnly := m.index >= 0 && m.entries[m.index].readOnly
	ui.Text(c, i18n.T("macro.name")).Size(13)
	ui.Input(c, m.nameSignal()).A11yLabel(i18n.T("macro.name")).Disabled(readOnly).Changed()
	ui.Text(c, i18n.T("macro.source")).Size(13)
	editor := ui.TextArea(c, m.sourceSignal()).A11yLabel(i18n.T("macro.source")).Rows(9)
	editor.Changed()
	if readOnly {
		editor.ReadOnly()
	}
	ui.Row(c, func() {
		if ui.Button(c, i18n.T("macro.back")).Clicked() {
			m.editing, m.status = false, ""
		}
		if !readOnly && ui.Button(c, i18n.T("shell.commands.save")).Primary().Clicked() {
			s.saveMacroEditor()
		}
	}, layout.End(), layout.Gap(8))
}

func (s *Shell) saveMacroEditor() bool {
	m := &s.macros
	entry := macroEntry{name: strings.TrimSpace(m.nameSignal().Peek()), source: m.sourceSignal().Peek()}
	entries := slices.Clone(m.entries)
	if m.index < 0 {
		entries = append(entries, entry)
	} else {
		entries[m.index] = entry
	}
	if !s.saveMacroEntries(entries) {
		return false
	}
	m.editing = false
	if m.index < 0 {
		m.index = len(entries) - 1
	}
	return true
}

func (s *Shell) deleteMacro(index int) {
	if s.saveMacroEntries(slices.Delete(slices.Clone(s.macros.entries), index, index+1)) {
		s.macros.index = -1
	}
}

func (s *Shell) saveMacroEntries(entries []macroEntry) bool {
	m := &s.macros
	scripts := make([]macro.Script, 0, len(entries))
	for _, e := range entries {
		if !e.readOnly {
			scripts = append(scripts, macro.Script{Name: e.name, Source: e.source})
		}
	}
	data, err := macro.EncodeScripts(scripts)
	if err == nil {
		err = writeMacroLibrary(m.owner, data)
	}
	if err != nil {
		m.status = i18n.T("macro.libraryError")
		return false
	}
	m.entries, m.status = entries, ""
	return true
}

func (s *Shell) macroModalOpen() bool { return s.macros.open || s.macros.showMessage }

func macroError(err error) string {
	var unsupported *macro.VBAUnsupportedError
	switch {
	case errors.As(err, &unsupported):
		return i18n.T("macro.vbaUnsupported") + "\n\n" + unsupported.Error()
	case errors.Is(err, macro.ErrBlocked):
		return i18n.T("macro.policyBlocked")
	case errors.Is(err, macro.ErrDisabled):
		return i18n.T("macro.disabledNotice")
	case errors.Is(err, macro.ErrChanged):
		return i18n.T("macro.changed")
	case errors.Is(err, context.DeadlineExceeded):
		return i18n.T("macro.timedOut")
	default:
		return i18n.T("macro.runError", "error", err.Error())
	}
}

func (s *Shell) showMacroMessage(message string) {
	{
		var nextMessage string
		var nextShowMessage bool
		nextMessage, nextShowMessage = message, true
		s.macros.messageSignal().Set(nextMessage)
		s.macros.showMessage = nextShowMessage
	}
}

func joinMacroMessages(messages []string) string { return strings.Join(messages, "\n\n") }
