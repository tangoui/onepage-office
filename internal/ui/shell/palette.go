package shell

import (
	"image/color"
	"onepage-office/internal/ui/icons"
	"onepage-office/internal/ui/ribbon"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/widget"
)

type paletteItem struct {
	group, title, detail, stage string
	icon, shortcut              string
	kind                        kind.Kind
	run                         func()
}

func (s *Shell) openPalette() {
	s.paletteOpen, s.paletteNew, s.paletteQuery, s.paletteIndex = true, true, "", 0
	s.paletteScroll = 0
}

func (s *Shell) paletteItems() []paletteItem {
	var items []paletteItem
	query := strings.ToLower(strings.TrimSpace(s.paletteQuery))
	openPaths := map[string]bool{}
	for _, d := range s.ws.Docs() {
		if d.Path != "" {
			openPaths[d.Path] = true
		}
		if d.Kind != kind.Home && (d.Kind != kind.AI || s.aiEnabled()) && strings.Contains(strings.ToLower(d.DisplayTitle()), query) {
			items = append(items, paletteItem{group: i18n.T("palette.openFiles"), title: d.DisplayTitle(), kind: d.Kind, run: func() { s.ws.Activate(d.ID) }})
		}
	}
	for _, r := range s.st.Recents(kind.Home) {
		title := filepath.Base(r.Path)
		if !openPaths[r.Path] && strings.Contains(strings.ToLower(title), query) {
			items = append(items, paletteItem{group: i18n.T("home.recentFiles"), title: title, detail: displayDirectory(r.Path), kind: r.Kind,
				run: func() { s.openRecent(r.Path, r.Missing) }})
		}
	}
	if query == "" {
		for _, tool := range homeTools() {
			if tool.k == kind.AI && !s.aiEnabled() || tool.title == i18n.T("home.splitPdf") || tool.title == i18n.T("home.pdfToWord") {
				continue
			}
			items = append(items, paletteItem{group: i18n.T("palette.common"), title: tool.title, icon: tool.icon, stage: tool.stage})
		}
	}
	for _, cmd := range s.reg.Search(query) {
		if isAICommand(cmd.ID) && !s.aiEnabled() || cmd.Label == "" || query == "" && (cmd.Stage != "" || cmd.ID == "palette") {
			continue
		}
		items = append(items, paletteItem{group: i18n.T("palette.common"), title: cmd.Label, detail: widget.StageHint(cmd.Stage), stage: cmd.Stage,
			icon: paletteCommandIcon(cmd.ID), shortcut: cmd.Shortcut,
			run: func() { _ = s.reg.Run(cmd.ID) }})
	}
	return items
}

func (s *Shell) drawPalette(c *ui.Context) {
	if !s.paletteOpen {
		return
	}
	p := s.palette()
	var panel *ui.Box
	mask := widget.ModalMask(c, func() {
		panel = ui.Column(c, func() {
			activate := func(item paletteItem) {
				if item.stage == "" && item.run != nil {
					s.paletteOpen = false
					item.run()
					widget.Changed(c)
				}
			}
			ui.Row(c, func() {
				entry := bindField(c, &s.paletteQuery, func(signal *ui.Signal[string]) *ui.InputW {
					// TODO(signals-field)
					return ui.Input(c, signal).Borderless().Bg(p.Panel).
						Placeholder(i18n.T("palette.findACommandOrFileTryMergeSignature")).A11yLabel(i18n.T("palette.findACommandOrFile")).
						Layout(layout.Grow(1))
				})
				if s.paletteNew {
					entry.Focus()
					s.paletteNew = false
				}
				if entry.Changed() {
					s.paletteIndex = 0
					s.paletteScroll = 0
					s.paletteResetScroll = true
				}
				if entry.Submitted() {
					items := s.paletteItems()
					if len(items) != 0 {
						activate(items[min(max(s.paletteIndex, 0), len(items)-1)])
					}
				}
			}, layout.H(52), layout.Middle(), layout.PadVH(0, 8), layout.Shrink(0))
			items := s.paletteItems()
			s.paletteIndex = min(max(0, s.paletteIndex), max(0, len(items)-1))
			ui.Div(c, layout.H(1)).Bg(p.Line)
			scroll := ui.Scroll(c, func() {
				group := ""
				top := float64(0)
				for i, item := range items {
					if item.group != group {
						group = item.group
						label(c, group, 10.9, p.Ink3).Layout(layout.Margin(geom.Insets{Top: 9, Bottom: 3, Left: 16}))
						top += 27
					}
					const overscan = 66
					visible := top+33 >= s.paletteScroll-overscan && top < s.paletteScroll+380+overscan
					top += 33
					box := ui.Row(c, func() {
						if !visible {
							return
						}
						if item.kind == kind.Home {
							if item.icon != "" {
								s.symbol(c, item.icon, 16, p.Ink2)
							} else {
								ui.Div(c, layout.Size(16, 16), layout.Shrink(0))
							}
						} else {
							s.drawBadge(c, item.kind, 21, 18, 8.96)
						}
						label(c, item.title, 13.8, p.Ink).Ellipsis().Layout(layout.MinW(0))
						if item.detail != "" {
							label(c, item.detail, 12, p.Ink3).Ellipsis().Layout(layout.MinW(0))
						} else if item.stage != "" {
							label(c, widget.StageHint(item.stage), 12, p.Ink3)
						}
						if item.shortcut != "" {
							ui.Div(c, layout.Grow(1))
							label(c, item.shortcut, 12, p.Ink3)
						}
					}, layout.H(33), layout.Gap(10), layout.Middle(), layout.PadVH(0, 16))
					if i == s.paletteIndex {
						box.Bg(p.AccentSoft).A11yState(a11y.Selected)
					}
					if hit := buttonHit(c, box, item.title, item.stage != "", p.AccentSoft); hit.Clicked && item.stage == "" {
						activate(item)
					}
				}
				if len(items) == 0 {
					ui.Row(c, func() {
						label(c, i18n.T("palette.noResultsTryMergeSignatureSumOrBold"), 12.8, p.Ink3)
					},
						layout.H(55), layout.Center(), layout.Middle())
				}
			}, layout.MaxH(380), layout.Padding(geom.Insets{Bottom: 6}))
			if s.paletteResetScroll {
				s.paletteResetScroll = false
				scroll.ScrollTo(0, 0)
			}
			_, offset := scroll.Offset()
			if offset != s.paletteScroll {
				s.paletteScroll = offset
				widget.Changed(c)
			}
		}, layout.W(min(580, c.Size().W*.92)), layout.Self(layout.AlignCenter)).
			Bg(p.Panel).Border(1, p.Line).Radius(12).Clip().Semantics(a11y.RoleDialog, i18n.T("shell.commands.findACommand")).
			Shadow([]paint.Shadow{{Y: 24, Blur: 60, Spread: -20, Color: color.NRGBA{A: 115}}})
	}, layout.PadVH(80, 0))
	if c.EscapeAt(mask.ID()) || panel.Rect().W != 0 && c.PointerDownOutside(panel.Rect()) {
		s.paletteOpen = false
		widget.Changed(c)
	}
}

// paletteCommandIcons covers commands that have no ribbon button of their
// own (menus, home tools, toolbar modes); everything else reuses the icon of
// the ribbon button with the same action.
var paletteCommandIcons = map[string]string{
	"save": "save", "saveas": "saveas", "print": "print", "undo": "undo", "redo": "redo", "conv": "conv",
	"ai": "ai", "share": "share", "open": "open", "settings": "gear", "checkupdate": "info", "close": "close",
	"new": "new", "theme": "moon", "find": "find", "fr:find": "find", "fr:replace": "find",
	"fr:goto": "find", "pd:dual": "side", "pd:read": "read", "pd:export": "extract",
	"zoomto": "fit", "sign": "sign", "stamp": "stamp", "brush": "brush", "palette": "cmd",
	"macros": "play", "plugin": "box", "batch": "zip", "capture": "crop",
	"merge": "merge", "split": "split", "zip": "zip", "ocr": "ocr",
	"tools:merge": "merge", "tools:split": "split", "tools:compress": "zip", "tools:ocr": "ocr",
	"tool:st": "strike", "tool:rect": "shape", "tool:ellipse": "shape", "tool:line": "pen",
	"tool:arrow": "pen", "tool:img": "image", "tool:link": "link", "tool:redact": "lock",
	"pd:redact": "lock", "pd:rdfind": "find", "pd:rdapply": "lock", "pd:sign-cert": "sign",
	"pd:verify": "check", "pd:priv": "trash", "pd:compare": "compare", "annlist": "comment",
	"poster:png": "image", "poster:pdf": "saveas", "diagram:png": "image", "diagram:svg": "image",
	"diagram:pdf": "saveas", "diagram:connect": "link", "diagram:child": "plus2",
	"diagram:sibling": "plus2", "diagram:fold": "down",
}

var paletteRibbonIcons = sync.OnceValue(ribbon.ActionIcons)

// paletteCommandIcon picks the icon for a registry command: an explicit
// entry, then the matching ribbon button, then the icon named by the part
// after the last colon (tool:select → select), then the action family.
func paletteCommandIcon(id string) string {
	if isAICommand(id) {
		return "ai"
	}
	if name := paletteCommandIcons[id]; name != "" {
		return name
	}
	if name := paletteRibbonIcons()[id]; name != "" {
		return name
	}
	if i := strings.LastIndexByte(id, ':'); i >= 0 && icons.Has(id[i+1:]) {
		return id[i+1:]
	}
	for _, family := range []struct{ prefix, icon string }{
		{"pd:conv:", "conv"}, {"pd:pg:", "page1"}, {"pd:hf", "header"}, {"pd:", "page1"},
		{"dimg:wrap:", "wrap"}, {"dimg:al:", "al"}, {"dimg:", "image"}, {"dt:st-", "tstyle"},
		{"dt:", "table"}, {"d:block:", "text"}, {"d:view:", "eye"}, {"d:trk:", "track"},
		{"d:cmt:", "comment"}, {"d:chinese:", "text"}, {"flag:", "check"}, {"exec:", "text"},
		{"diagram:", "shape"}, {"x:", "table"}, {"p:", "newslide"}, {"d:", "text"},
	} {
		if strings.HasPrefix(id, family.prefix) {
			return family.icon
		}
	}
	return ""
}
