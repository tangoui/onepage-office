package widget

import (
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/keys"
)

type hoverTip struct {
	title, shortcut, desc string
	rect                  geom.Rect
	since                 time.Time
}

func StageHint(stage string) string {
	if stage == "" {
		return ""
	}
	return i18n.T("tooltip.availableIn", "stage", stage)
}

func Tip(c *ui.Context, title, shortcut, desc string) {
	if point, ok := c.Pointer(); ok {
		current := &windowFor(c).tip
		anchor := current.rect
		if current.title != title || current.desc != desc {
			anchor = geom.R(point.X, point.Y, 1, 1)
		}
		TipAt(c, anchor, title, shortcut, desc)
	}
}

func TipAt(c *ui.Context, r geom.Rect, title, shortcut, desc string) {
	current := &windowFor(c).tip
	if current.title != title || current.shortcut != shortcut || current.desc != desc || current.rect != r {
		*current = hoverTip{title: title, shortcut: shortcut, desc: desc, rect: r, since: c.Now()}
	}
	until := current.since.Add(600 * time.Millisecond)
	if c.Now().Before(until) {
		c.WakeAt(until)
		return
	}
	state := popupState(c)
	p := state.palette
	ui.Overlay(c, ui.OverlayOptions{Place: ui.BottomStart, AnchorRect: r, Offset: 6, Margin: 6}, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				ui.Text(c, strings.TrimSuffix(title, "…")).Size(12.5).Color(p.Ink).Weight(text.Weight(600))
				if shortcut != "" {
					ui.Text(c, keys.Label(shortcut, state.platform)).Size(12).Color(p.Ink3).Code()
				}
			}, layout.Gap(14), layout.Between())
			if desc != "" {
				ui.Text(c, desc).Size(12).LineHeight(18).Color(p.Ink2)
			}
		}, layout.PadVH(8, 11), layout.Gap(3)).Semantics(a11y.RoleTooltip, title)
	}, layout.MaxW(250)).Bg(p.Panel).Radius(8).Border(1, p.Line).Shadow(popupShadow(c.Theme.Dark))
}
