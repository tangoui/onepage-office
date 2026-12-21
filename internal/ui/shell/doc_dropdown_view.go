package shell

import (
	"fmt"
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordNavigationMenu(c *ui.Context) []widget.MenuItem {
	v := s.activeDocument()
	show := s.flags["docSide"]
	return []widget.MenuItem{
		{Label: i18n.T("doc.dropdown.placeLeft"), Checked: show && !v.outlineOnRight, Run: func() {
			s.flags["docSide"], v.outlineOnRight = true, false
			widget.Changed(c)
		}},
		{Label: i18n.T("doc.dropdown.placeRight"), Checked: show && v.outlineOnRight, Run: func() {
			s.flags["docSide"], v.outlineOnRight = true, true
			widget.Changed(c)
		}},
		{Label: i18n.T("doc.dropdown.hidePane"), Checked: !show, Run: func() {
			s.flags["docSide"] = false
			widget.Changed(c)
		}},
	}
}

func (s *Shell) wordArrangeWindowMenu() []widget.MenuItem {
	tab := s.ws.Active()
	disabled := tab.ViewCount() < 2 || (s.pptWindows.arrangePPT == nil && s.pptWindows.arrange == nil)
	var items []widget.MenuItem
	for _, option := range []struct{ mode, title string }{
		{"horizontal", "doc.dropdown.tileHorizontal"},
		{"vertical", "doc.dropdown.tileVertical"},
		{"cascade", "doc.dropdown.cascade"},
	} {
		items = append(items, widget.MenuItem{Label: i18n.T(option.title), Disabled: disabled, Run: func() {
			if s.pptWindows.arrangePPT != nil {
				s.pptWindows.arrangePPT(tab, option.mode)
			} else if s.pptWindows.arrange != nil {
				s.pptWindows.arrange(tab)
			}
		}})
	}
	return items
}

func (s *Shell) wordZoomMenu(c *ui.Context) []widget.MenuItem {
	tab := s.ws.Active()
	items := make([]widget.MenuItem, 0, 8)
	for _, zoom := range []int{50, 75, 100, 125, 150, 200} {
		items = append(items, widget.MenuItem{Label: fmt.Sprintf("%d%%", zoom), Checked: tab.Zoom == zoom, Run: func() {
			s.ws.SetZoom(tab.ID, zoom)
			widget.Changed(c)
		}})
	}
	return append(items, widget.MenuItem{Separator: true}, widget.MenuItem{
		Label: i18n.T("ribbon.toolbar.pageWidth"), Run: func() { s.run(c, "zoomto:fitw") },
	})
}

func (s *Shell) drawWordZoom(c *ui.Context, v *wordDocument) {
	if !v.zoomOpen {
		return
	}
	zoom := float64(s.ws.Active().Zoom)
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.zoom"), Width: 320, Centered: true,
		Body: func(c *ui.Context, _ int) {
			if bindField(c, &zoom, func(signal *ui.Signal[float64]) *ui.SliderW {
				// TODO(signals-field)
				return ui.Slider(c, signal, workspace.MinZoom, workspace.MaxZoom).Step(workspace.ZoomStep).A11yLabel(i18n.T("ribbon.toolbar.zoom"))
			}).Changed() {
				s.ws.SetZoom(s.ws.Active().ID, int(zoom))
			}
		},
	}, &v.zoomOpen)
}
