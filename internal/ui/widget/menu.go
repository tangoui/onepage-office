package widget

import (
	"image/color"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	uitheme "github.com/tangoui/tango/ui/theme"

	"onepage-office/internal/ui/icons"
	"onepage-office/internal/ui/keys"
	"onepage-office/internal/ui/theme"
)

type MenuItem struct {
	Label, Icon, Shortcut, Stage         string
	Disabled, Checked, Header, Separator bool
	Swatch                               *color.NRGBA
	Sub                                  func() []MenuItem
	Run                                  func()
}

type popups struct {
	owner    ui.ID
	platform keys.Platform
	palette  theme.Palette
	accent   color.NRGBA
}

func popupState(c *ui.Context) *popups {
	state := windowFor(c)
	if state.popups.palette == (theme.Palette{}) {
		p := theme.Light()
		if c.Theme.Dark {
			p = theme.Dark()
		}
		state.popups = popups{platform: keys.Current(), palette: p, accent: p.Accent}
	}
	return &state.popups
}

func Configure(c *ui.Context, p theme.Palette, accent color.NRGBA, platform keys.Platform) {
	state := popupState(c)
	state.palette, state.accent, state.platform = p, accent, platform
}

func OpenMenu(c *ui.Context, _ string, items []MenuItem, at geom.Point) {
	state := popupState(c)
	if !MenuOpen(c) {
		state.owner = c.Focused()
	}
	icons.Register()
	actions := make(map[string]func())
	native := menuItems(items, state.platform, actions, "")
	p := state.palette
	dark := p.Panel == theme.Dark().Panel
	tint := state.accent
	tint.A = 31
	components := uitheme.Components{Dropdown: uitheme.DropdownToken{
		PopupBg: p.Panel, PopupBorderColor: p.Line, PopupRadius: 9,
		PopupShadow:  popupShadow(dark),
		PaddingBlock: 5, PaddingInline: 5, ItemHeight: 30, ItemPaddingInline: 6,
		ItemBorderRadius: 6, ItemColor: p.Ink, ItemHoverBg: tint, ItemHoverColor: p.Ink,
		ItemSelectedBg: tint, ItemSelectedColor: p.Ink, ItemIconColor: p.Ink2, IconSize: 15,
		GroupTitleFontSize: 11, GroupTitleColor: p.Ink3, DividerColor: p.Line,
		ShortcutColor: p.Ink3, ShortcutFontSize: 11.5, ShortcutGap: 22, SubmenuArrowColor: p.Ink3,
	}}
	width := float32(184) // .menu min-width
	for _, item := range native {
		label := text.Measure(item.Label, c.TextStyle(13, text.Regular), c.TextOpts(text.Options{})).W
		shortcut := text.Measure(item.Shortcut, c.TextStyle(11.5, text.Regular), c.TextOpts(text.Options{})).W
		if shortcut > 0 {
			shortcut += 22
		}
		if len(item.Children) != 0 {
			shortcut += 20
		}
		width = max(width, 52+label+shortcut)
	}
	ui.ConfigProvider(c).Dark(dark).Components(components).Body(func() {
		ui.ContextMenuAtWith(c, state.owner, at, native, func(key string) {
			if run := actions[key]; run != nil {
				run()
				Changed(c)
			}
		}, ui.ContextMenuOptions{NoAutoSelect: true, Width: width})
	})
}

func menuItems(items []MenuItem, platform keys.Platform, actions map[string]func(), prefix string) []ui.MenuItem {
	native := make([]ui.MenuItem, 0, len(items))
	for i := 0; i < len(items); i++ {
		item := items[i]
		key := prefix + strconv.Itoa(i)
		if item.Header {
			end := i + 1
			for end < len(items) && !items[end].Header && !items[end].Separator {
				end++
			}
			native = append(native, ui.MenuItem{
				Key: key, Label: item.Label, Group: true,
				Children: menuItems(items[i+1:end], platform, actions, key+"/"),
			})
			i = end - 1
			continue
		}
		row := ui.MenuItem{
			Key: key, Label: item.Label, Shortcut: keys.Label(item.Shortcut, platform),
			Disabled: item.Disabled || item.Stage != "", Divider: item.Separator,
		}
		if item.Swatch != nil {
			row.Swatch = *item.Swatch
		} else if item.Icon != "" && !item.Checked {
			row.Icon = icon.ByName(item.Icon)
		}
		if item.Checked {
			checked := true
			row.Radio = &checked
		}
		if item.Stage != "" {
			row.Tip = item.Label + "\n" + StageHint(item.Stage)
		}
		if item.Sub != nil && !row.Disabled {
			row.Children = menuItems(item.Sub(), platform, actions, key+"/")
		} else if item.Run != nil && !row.Disabled && !row.Divider {
			actions[key] = item.Run
		}
		native = append(native, row)
	}
	return native
}

func MenuOpen(c *ui.Context) bool {
	return ui.ContextMenuOpen(c, popupState(c).owner)
}

func CloseMenu(c *ui.Context) {
	ui.CloseContextMenu(c, popupState(c).owner)
}

func DrawPopups(c *ui.Context) {
	drawToast(c, popupState(c).palette)
}

func popupShadow(dark bool) []paint.Shadow {
	alpha := uint8(64)
	if dark {
		alpha = 153
	}
	return []paint.Shadow{{Y: 10, Blur: 30, Spread: -8, Color: color.NRGBA{A: alpha}}}
}
