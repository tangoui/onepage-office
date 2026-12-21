package shell

import (
	"slices"
	"strings"
	"unicode"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

// Ribbon key tips work like Office: Alt (or F6) labels the tabs, the tab's
// letter opens it and labels its commands, and typing a command's letters
// runs it. Escape steps back one level.
type ribbonKeyState struct {
	altPending               bool
	shown, commandsShown     bool
	typed                    string
	tabs, commands           []ui.ID
	tabNames                 []string
	execute                  ui.ID
	nextBox                  bool // the next command is a value box
	tabScroll, commandScroll ui.ID
}

// Office's letters for the tabs we share with it.
var ribbonTabLetters = map[string]byte{
	"ribbon.tab.home": 'H', "ribbon.tab.insert": 'N', "ribbon.tab.page": 'P', "ribbon.tab.formulas": 'M',
	"ribbon.tab.data": 'A', "ribbon.tab.review": 'R', "ribbon.tab.view": 'W', "ribbon.tab.design": 'G',
	"ribbon.tab.transitions": 'K', "ribbon.tab.animations": 'A', "ribbon.tab.slideShow": 'S',
	"ribbon.tab.references": 'S', "ribbon.tab.comments": 'C', "ribbon.tab.edit": 'E', "ribbon.tab.convert": 'V',
	"ribbon.tab.protect": 'O', "ribbon.tab.tableTools": 'J', "ribbon.tab.pictureTools": 'J',
	"ribbon.tab.drawingTools": 'J', "ribbon.tab.textTools": 'X',
}

// ribbonTabTips gives each tab its Office letter, or the first free letter.
func ribbonTabTips(names []string) []string {
	tips := make([]string, len(names))
	used := map[byte]bool{}
	for i, name := range names {
		if l, ok := ribbonTabLetters[name]; ok && !used[l] {
			tips[i], used[l] = string(l), true
		}
	}
	next := byte('A')
	for i := range tips {
		if tips[i] != "" {
			continue
		}
		for used[next] && next < 'Z' {
			next++
		}
		tips[i], used[next] = string(next), true
	}
	return tips
}

// ribbonCommandTip returns the prefix-free code of command i of n: single
// letters while they last, then two letters under the last few prefixes.
func ribbonCommandTip(i, n int) string {
	prefixes := 0
	for 26-prefixes+26*prefixes < n {
		prefixes++
	}
	singles := 26 - prefixes
	if i < singles {
		return string(rune('A' + i))
	}
	i -= singles
	return string([]rune{rune('Z' - i/26), rune('A' + i%26)})
}

func ribbonLetter(key input.Key) (byte, bool) {
	r := unicode.ToUpper(key.Rune())
	return byte(r), r >= 'A' && r <= 'Z'
}

func (s *Shell) captureRibbonKey(key input.KeyEvent) bool {
	state := &s.ribbonKeys
	if key.Key == input.KeyAltLeft || key.Key == input.KeyAltRight {
		if key.Down {
			if !key.Repeat {
				state.altPending = key.Mods&^input.ModAlt == 0
			}
		} else if state.altPending {
			state.altPending = false
			s.queuedKeys = append(s.queuedKeys, key)
			return true
		}
		return false
	}
	if key.Down {
		state.altPending = false
	}
	if key.Key == input.KeyF6 && key.Mods == 0 {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if !state.shown || key.Mods&^input.ModShift != 0 {
		return false
	}
	if _, letter := ribbonLetter(key.Key); letter || key.Key == input.KeyEscape || key.Key == input.KeyTab {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return key.Key != input.KeyTab
	}
	return false
}

func (s *Shell) handleRibbonKey(c *ui.Context, key input.KeyEvent) bool {
	state := &s.ribbonKeys
	switch key.Key {
	case input.KeyF6:
		switch s.ws.Active().Kind {
		case kind.DOC, kind.XLS, kind.PPT, kind.PDF, kind.Flow, kind.Mind:
			state.shown, state.commandsShown, state.typed = true, false, ""
			s.collapsed = false
			if len(state.tabs) != 0 && c.Focused() != state.tabs[0] {
				c.SetFocus(state.tabs[0])
			} else if len(state.commands) != 0 {
				c.SetFocus(state.commands[0])
			}
			widget.Changed(c)
		}
		return true
	case input.KeyAltLeft, input.KeyAltRight:
		switch s.ws.Active().Kind {
		case kind.DOC, kind.XLS, kind.PPT, kind.PDF, kind.Flow, kind.Mind:
			state.shown = !state.shown
			if state.shown {
				s.collapsed = false
			}
			state.commandsShown, state.typed = false, ""
			widget.Changed(c)
		}
		return true
	case input.KeyEscape, input.KeyTab:
		if !state.shown {
			break
		}
		if key.Key == input.KeyEscape && state.commandsShown {
			state.commandsShown, state.typed = false, ""
		} else {
			state.shown = false
		}
		widget.Changed(c)
		return key.Key == input.KeyEscape
	default:
		letter, ok := ribbonLetter(key.Key)
		if !state.shown || !ok {
			break
		}
		typed := state.typed + string(letter)
		state.typed = ""
		if !state.commandsShown {
			for i, tip := range ribbonTabTips(state.tabNames) {
				if tip == typed && i < len(state.tabs) {
					state.execute = state.tabs[i]
					c.SetFocus(state.execute)
					state.commandsShown = true
				}
			}
			widget.Changed(c)
			return true
		}
		n := len(state.commands)
		for i := range n {
			tip := ribbonCommandTip(i, n)
			if tip == typed {
				state.execute = state.commands[i]
				c.SetFocus(state.execute)
				state.shown, state.commandsShown = false, false
				break
			}
			if strings.HasPrefix(tip, typed) {
				state.typed = typed
			}
		}
		widget.Changed(c)
		return true
	}
	return false
}

// ribbonKeyTab registers a ribbon tab for key tips.
func (s *Shell) ribbonKeyTab(c *ui.Context, box *ui.Box, hit ui.Interaction, name string) bool {
	state := &s.ribbonKeys
	index := slices.Index(state.tabs, box.ID())
	if index < 0 {
		index = len(state.tabs)
		state.tabs = append(state.tabs, box.ID())
	}
	if index >= len(state.tabNames) {
		state.tabNames = append(state.tabNames, name)
	} else {
		state.tabNames[index] = name
	}
	return s.ribbonKeyTarget(c, box, hit, true, false, func() string {
		if tips := ribbonTabTips(state.tabNames); index < len(tips) {
			return tips[index]
		}
		return ""
	})
}

// ribbonKeyControl registers a ribbon command for key tips.
func (s *Shell) ribbonKeyControl(c *ui.Context, box *ui.Box, hit ui.Interaction, enabled, tab bool) bool {
	if tab {
		return s.ribbonKeyTab(c, box, hit, "")
	}
	if !enabled {
		s.ribbonKeys.nextBox = false
		if hit.FocusVisible() {
			box.Border(2, popupFocusColor(c))
		}
		return hit.Clicked
	}
	state := &s.ribbonKeys
	index := slices.Index(state.commands, box.ID())
	if index < 0 {
		index = len(state.commands)
		state.commands = append(state.commands, box.ID())
	}
	boxed := state.nextBox
	state.nextBox = false
	return s.ribbonKeyTarget(c, box, hit, false, boxed, func() string {
		return ribbonCommandTip(index, len(state.commands))
	})
}

func (s *Shell) ribbonKeyTarget(c *ui.Context, box *ui.Box, hit ui.Interaction, tab, boxed bool, tip func() string) bool {
	state := &s.ribbonKeys
	if hit.FocusVisible() {
		box.Border(2, popupFocusColor(c))
	}
	scroll := state.commandScroll
	if tab {
		scroll = state.tabScroll
	}
	if (hit.FocusVisible() || state.execute == box.ID()) && scroll != 0 {
		c.ScrollIntoView(scroll, box.ID())
	}
	if state.shown && tab != state.commandsShown {
		box.A11y(func(node *a11y.Node) { node.Shortcut = tip() })
		p := s.palette()
		box.PaintOver(func(list *paint.List, r geom.Rect) {
			hint := tip()
			if hint == "" {
				return
			}
			w, h, size := float32(7*len(hint)+7), float32(15), float32(10.5)
			if tab {
				// Smaller so it stays clear of the tab name.
				w, h, size = float32(6*len(hint)+6), 12, 9
			}
			var badge geom.Rect
			switch {
			case tab:
				// Tabs clip what spills out: centred inside the bottom edge.
				badge = geom.R(r.X+(r.W-w)/2, r.Bottom()-h, w, h)
			case r.H >= 48:
				// Large buttons: centred on the bottom edge, below the label.
				badge = geom.R(r.X+(r.W-w)/2, r.Bottom()-h/2-1, w, h)
			case boxed:
				// Boxes (font, size, format): over the drop-down arrow at
				// the right end, clear of the value.
				badge = geom.R(r.Right()-w-3, r.Y+(r.H-h)/2, w, h)
			default:
				// Small buttons: on the icon, clear of the label.
				badge = geom.R(r.X+max(1, min(r.W-w, 14-w/2)), r.Y+r.H-h+2, w, h)
			}
			list.Fill(badge, geom.Rad(3), p.Panel)
			list.Stroke(badge.Inset(geom.All(.5)), geom.Rad(3), 1, p.Line2)
			slidepaint.DrawText(list, slidepaint.TextSpan{Text: hint, Origin: geom.Pt(badge.X+(w-float32(len(hint))*size*.62)/2, badge.Y+h-(h-size)/2-1.5), Size: size, Color: p.Ink})
		})
	}
	return hit.Clicked || state.execute == box.ID()
}
