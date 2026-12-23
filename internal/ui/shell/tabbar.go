package shell

import (
	"image/color"
	"math"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/keys"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

const homeTabWidth = 77

func (s *Shell) drawTabs(c *ui.Context) {
	p := s.palette()
	docs := s.ws.Docs()
	frame := s.windowFrame(c)
	ui.Column(c, func() {
		bar := ui.Row(c, func() {
			if s.chrome == keys.Mac {
				s.windowControls(c, frame)
			}
			controlWidth := float32(65)
			if s.chrome == keys.Win {
				controlWidth = 136
			}
			width := c.Size().W - 16 - controlWidth - 28 - 4
			tabWidth := float32(theme.TabMaxWidth)
			if len(docs) > 1 {
				tabWidth = min(tabWidth, max(theme.TabMinWidth, (width-78)/float32(len(docs)-1)-1))
			}
			// 列表只占标签实际宽度：滚动容器会在整块区域注册命中，
			// 若铺满空白，标签右侧的按下就到不了标签栏（双击无法最大化）。
			listWidth := float32(max(0, len(docs)-1))
			for _, doc := range docs {
				if doc.Kind == kind.Home {
					listWidth += homeTabWidth
				} else {
					listWidth += tabWidth
				}
			}
			listWidth = min(listWidth, width)
			ui.ScrollH(c, func() {
				previousEmphasized := false
				separatorColor := p.Line2
				separatorColor.A = 179 // .tab::before opacity
				for i, doc := range docs {
					var emphasized bool
					if i > 0 {
						before := previousEmphasized
						ui.Div(c, layout.Size(1, theme.TabHeight), layout.Shrink(0)).Paint(func(l *paint.List, r geom.Rect) {
							if !before && !emphasized {
								l.Fill(geom.R(r.X, r.Y+10, r.W, r.H-20), geom.Rad(0), separatorColor)
							}
						})
					}
					ui.Key(c, doc.ID, func() { emphasized = s.drawTab(c, i, doc, tabWidth) })
					previousEmphasized = emphasized
				}
			}, layout.H(theme.TabBarHeight-1), layout.W(listWidth), layout.Shrink(0), layout.AlignItems(layout.AlignEnd)).
				Semantics(a11y.RoleTabList, i18n.T("tabbar.documentTabs"))
			if spare := width - listWidth; spare > 0 {
				// 空白处不放命中区，按下落到标签栏本身：拖动窗口、双击最大化。
				ui.Div(c, layout.Size(spare, 1), layout.Shrink(0))
			}
			add := ui.Row(c, func() { label(c, "＋", 16.8, p.Ink3) }, layout.Size(28, 28), layout.Center(), layout.Middle()).Radius(6)
			if buttonHit(c, add, i18n.T("tabbar.newTab"), false, p.Hover).Clicked {
				s.activateTab("home")
				widget.Changed(c)
			}
			if s.chrome == keys.Win {
				s.windowControls(c, frame)
			}
		}, layout.H(theme.TabBarHeight-1), layout.PadVH(0, 8), layout.Middle(), layout.Gap(2))
		s.tabBarDrag(bar.Interact(input.CursorDefault), frame)
		ui.Div(c, layout.H(1)).Bg(p.Line)
	}, layout.H(theme.TabBarHeight), layout.Shrink(0)).Bg(p.Panel2)
}

func (s *Shell) drawTab(c *ui.Context, i int, doc *workspace.Doc, width float32) bool {
	if v, ok := doc.Payload.(*pptDocument); ok {
		formSignal(&v.tabRevision).Get(c)
	}
	p := s.palette()
	active := s.ws.Active() == doc
	ink := p.Ink2
	if active {
		ink = p.Ink
	}
	var x *ui.Box
	home := doc.Kind == kind.Home
	fullTitle := doc.DisplayTitle()
	if home {
		width = homeTabWidth
	}
	tab := ui.Row(c, func() {
		if home {
			s.symbol(c, "home", 14, ink)
			label(c, fullTitle, 12.8, ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0)).Weight(text.Weight(600))
			return
		}
		s.drawDocumentBadge(c, doc.Kind, doc.Path, 21, 18, 8.96)
		titleWidth := width - 12 - 21 - 21 - 6 - 7*2
		if doc.Pinned {
			titleWidth -= 19
			s.symbol(c, "starf", 12, p.Accent)
		}
		if doc.Dirty {
			titleWidth -= 13
		}
		title := fitLabel(c, fullTitle, titleWidth, 12.8)
		s.tabTitles[doc.ID] = title
		label(c, title, 12.8, ink).Ellipsis().Layout(layout.W(max(1, titleWidth)), layout.Shrink(0))
		if doc.Dirty {
			ui.Div(c, layout.Size(6, 6)).Bg(p.Accent).Radius(3)
		}
		x = ui.Row(c, func() { label(c, "✕", 10.9, p.Ink3) }, layout.Size(18, 18), layout.Center(), layout.Middle()).Radius(4)
	}, layout.Size(width, theme.TabHeight), layout.PadSE(0, 12, 6), layout.Shrink(0), layout.Middle(), layout.Gap(7)).
		Radii(geom.Radii{TL: theme.TabCorner, TR: theme.TabCorner}).
		Semantics(a11y.RoleTab, fullTitle)
	hit := tab.Focusable(input.CursorPointer)
	if active {
		tab.Bg(p.Panel).A11yState(a11y.Selected)
	} else if hit.Hovered() {
		tab.Bg(p.Hover)
	}
	if !home {
		if x != nil {
			if active || hit.Hovered() {
				if buttonHit(c, x, i18n.T("tabs.closeDocument", "title", fullTitle), false, p.Line).Clicked {
					s.close(doc.ID)
					widget.Changed(c)
				}
			} else {
				x.Opacity(0).A11yHidden()
			}
		}
		if hit.PressedNow {
			s.tabDragFrom = i
		}
		if s.tabDragFrom > 0 {
			for _, event := range c.PointerEvents() {
				if event.Kind == input.Release && event.Button == input.ButtonLeft && s.tabDragFrom > 0 && tab.Rect().Contains(event.Pos) {
					from := s.tabDragFrom
					s.tabDragFrom = -1
					if from != i {
						s.ws.Move(from, i)
						widget.Changed(c)
					}
				}
			}
		}
		if pos, ok := c.ContextMenuFor(tab.ID()); ok {
			widget.OpenMenu(c, i18n.T("word.caption.label"), s.tabMenu(c, i, doc), pos)
		}
		if hit.Hovered() && !widget.MenuOpen(c) {
			widget.TipAt(c, tab.Rect(), fullTitle, "", doc.Path)
		}
	}
	if hit.Clicked {
		s.activateTab(doc.ID)
		widget.Changed(c)
	}
	return active || hit.Hovered()
}

func (s *Shell) activateTab(id string) {
	if s.ws.Active().ID != id {
		if v := s.activePDF(); v != nil {
			s.finishPDFInlineText(v)
		}
	}
	s.ws.Activate(id)
}

// drawBadge draws the file-type chip. w is a minimum width: like the
// prototype's .ft (min-width plus 2px side padding), the chip grows to fit
// its bold label so "DOC"/"PDF" never spill over the neighbouring text.
func (s *Shell) drawBadge(c *ui.Context, k kind.Kind, w, h, size float32) {
	s.drawDocumentBadge(c, k, "", w, h, size)
}

func (s *Shell) drawDocumentBadge(c *ui.Context, k kind.Kind, path string, w, h, size float32) {
	badge := k.Badge()
	if k == kind.PDF && extension(path) == ".ofd" {
		badge = "OFD"
	}
	style, options := c.TextStyle(interfaceTextSize(c, size), text.Weight(700)), c.TextOpts(text.Options{NoWrap: true})
	if need := float32(math.Ceil(float64(text.Measure(badge, style, options).W))) + 4; need > w {
		w = need
	}
	ui.Row(c, func() {
		label(c, badge, size, color.NRGBA{R: 255, G: 255, B: 255, A: 255}).Weight(text.Weight(700))
	}, layout.Size(w, h), layout.Center(), layout.Middle(), layout.Shrink(0)).
		Bg(s.palette().Kind(k)).Radius(4)
}

func (s *Shell) tabMenu(c *ui.Context, i int, d *workspace.Doc) []widget.MenuItem {
	n := len(s.ws.Docs())
	pin := i18n.T("tabbar.pinTab")
	if d.Pinned {
		pin = i18n.T("tabbar.unpinTab")
	}
	return []widget.MenuItem{
		{Label: i18n.T("shell.commands.close"), Icon: "close", Shortcut: "⌘W", Run: func() { s.close(d.ID) }},
		{Label: i18n.T("tabbar.closeOtherTabs"), Disabled: n <= 2, Run: func() { s.closePDFTabGroup(d.ID, false) }},
		{Label: i18n.T("tabbar.closeTabsToTheRight"), Disabled: i >= n-1, Run: func() { s.closePDFTabGroup(d.ID, true) }},
		{Separator: true},
		{Label: i18n.T("home.copyFilePath"), Icon: "copy", Disabled: d.Path == "", Run: func() { c.Window().WriteClipboard(d.Path) }},
		{Label: s.finderLabel(), Icon: "folder", Disabled: d.Path == "" || s.revealPath == nil, Run: func() { s.reveal(d.Path) }},
		{Separator: true},
		{Label: i18n.T("home.openInNewWindow"), Disabled: d.Path == "" || s.openWindow == nil, Run: func() { s.openWindow(d.Path) }},
		{Label: pin, Icon: "star", Checked: d.Pinned, Run: func() { s.ws.Pin(d.ID); widget.Changed(c) }},
	}
}

// toggleMaximize maximizes a normal window and restores a maximized or
// fullscreen one.
func toggleMaximize(frame ui.WindowFrame) {
	if frame == nil {
		return
	}
	state := ui.WindowMaximized
	if frame.FrameInfo().State == ui.WindowMaximized || frame.FrameInfo().State == ui.WindowFullscreen {
		state = ui.WindowNormal
	}
	frame.SetWindowState(state)
}

// tabBarDrag makes the blank part of the tab bar act like a title bar: a
// press moves the window and a double click maximizes or restores it.
// windowFrame 返回当前窗口的标题栏控制接口；测试可用 testFrame 注入。
func (s *Shell) windowFrame(c *ui.Context) ui.WindowFrame {
	if s.testFrame != nil {
		return s.testFrame
	}
	frame, _ := c.Window().(ui.WindowFrame)
	return frame
}

func (s *Shell) tabBarDrag(ia ui.Interaction, frame ui.WindowFrame) {
	if !ia.PressedNow || frame == nil {
		return
	}
	now := time.Now()
	if !s.tabBarPressAt.IsZero() && now.Sub(s.tabBarPressAt) < 450*time.Millisecond {
		s.tabBarPressAt = time.Time{}
		toggleMaximize(frame)
		return
	}
	s.tabBarPressAt = now
	frame.StartWindowMove()
}

func (s *Shell) windowControls(c *ui.Context, frame ui.WindowFrame) {
	p := s.palette()
	toggle := func() { toggleMaximize(frame) }
	closeWindow := func() {
		if frame != nil && s.allowPPTWindowClose() {
			frame.CloseWindow()
		}
	}
	minimize := func() {
		if frame != nil {
			frame.SetWindowState(ui.WindowMinimized)
		}
	}
	if s.chrome == keys.Mac {
		ui.Row(c, func() {
			for _, b := range []struct {
				name string
				fill color.NRGBA
				run  func()
			}{
				{i18n.T("tabbar.closeWindow"), color.NRGBA{R: 0xff, G: 0x5f, B: 0x57, A: 255}, closeWindow},
				{i18n.T("tabbar.minimize"), color.NRGBA{R: 0xfe, G: 0xbc, B: 0x2e, A: 255}, minimize},
				{i18n.T("tabbar.maximize"), color.NRGBA{R: 0x28, G: 0xc8, B: 0x40, A: 255}, toggle},
			} {
				box := ui.Div(c, layout.Size(12, 12)).Bg(b.fill).Radius(6).Semantics(a11y.RoleButton, b.name)
				if box.Focusable(input.CursorPointer).Clicked {
					b.run()
				}
			}
		}, layout.Gap(7), layout.W(64), layout.Middle(), layout.PadSE(0, 4, 10))
		return
	}
	ui.Row(c, func() {
		for _, b := range []struct {
			name, text string
			run        func()
		}{{i18n.T("tabbar.minimize"), "−", minimize}, {i18n.T("tabbar.maximize"), "□", toggle}, {i18n.T("tabbar.closeWindow"), "×", closeWindow}} {
			box := ui.Row(c, func() { label(c, b.text, 13, p.Ink3) }, layout.Size(44, 39), layout.Center(), layout.Middle())
			if buttonHit(c, box, b.name, false, p.Hover).Clicked {
				b.run()
			}
		}
	}, layout.W(136), layout.PadSE(0, 4, 0))
}
