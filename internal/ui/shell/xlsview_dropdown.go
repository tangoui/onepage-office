package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

type xlsReadingColor struct {
	open bool
	hex  string
}

type xlsWindowLayout uint8

const (
	xlsWindowHorizontal xlsWindowLayout = iota
	xlsWindowVertical
	xlsWindowCascade
)

func (s *Shell) xlsViewDropdown(x *xlsDocument, title string) []widget.MenuItem {
	switch title {
	case i18n.T("ribbon.toolbar.readMode"):
		_, view := x.current()
		return []widget.MenuItem{
			{Label: title, Icon: "read", Checked: view.reading, Run: func() { view.reading = !view.reading }},
			{Label: i18n.T("sheet.dropdown.moreReadingColors"), Icon: "fill", Run: func() {
				x.readingColor = xlsReadingColor{open: true, hex: view.readingTint}
			}},
		}
	case i18n.T("slides.parity.arrangeWindows"):
		items := make([]widget.MenuItem, 0, 3)
		for _, option := range []struct {
			key  string
			mode xlsWindowLayout
		}{
			{"sheet.dropdown.arrangeHorizontal", xlsWindowHorizontal},
			{"sheet.dropdown.arrangeVertical", xlsWindowVertical},
			{"sheet.dropdown.arrangeCascade", xlsWindowCascade},
		} {
			items = append(items, widget.MenuItem{Label: i18n.T(option.key), Run: func() {
				s.xlsArrangeWindows(option.mode)
			}})
		}
		return items
	}
	return nil
}

func (s *Shell) drawXLSReadingColor(c *ui.Context, x *xlsDocument) {
	d := &x.readingColor
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("sheet.dropdown.readingColor"), Width: 390, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					for _, hex := range []string{"1F9D55", "2B6CF0", "E5484D", "FFC800", "7C5CFF"} {
						if ui.Button(c, "#"+hex).Clicked() {
							d.hex = hex
						}
					}
				}, layout.Gap(5))
				s.xlsFieldValue(c, i18n.T("sheet.dropdown.readingColorHex"), func() string { return d.hex }, func(next string) { d.hex = next }, nil)
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			hex := strings.TrimPrefix(strings.TrimSpace(d.hex), "#")
			if _, err := strconv.ParseUint(hex, 16, 24); hex != "" && (err != nil || len(hex) != 6) {
				widget.Toast(i18n.T("sheet.dropdown.invalidReadingColor"))
				return false
			}
			_, view := x.current()
			view.reading, view.readingTint = true, strings.ToUpper(hex)
			return true
		},
	}, &d.open)
}

func (s *Shell) xlsWorkbookWindows() []*tango.Surface {
	group := s.pptWindows.group
	if group == nil {
		return nil
	}
	var windows []*tango.Surface
	for _, candidate := range group.shells {
		if surface := candidate.pptWindows.surface; candidate.xlsReady() && surface != nil && surface.IsVisible() {
			windows = append(windows, surface)
		}
	}
	return windows
}

func (s *Shell) bindXLSArrangeWindows(app *tango.App, surface *tango.Surface) {
	s.xlsArrangeAvailable = func() bool { return len(s.xlsWorkbookWindows()) > 1 }
	s.xlsArrangeWindows = func(mode xlsWindowLayout) {
		app.Post(func() {
			windows := s.xlsWorkbookWindows()
			if len(windows) < 2 {
				return
			}
			bounds := surface.Bounds()
			display, err := screen.At(app, bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2)
			if err != nil {
				widget.Toast(i18n.T("slides.parity.arrangeError"))
				return
			}
			area := display.WorkArea
			if area.Width <= 0 || area.Height <= 0 {
				area = display.Bounds
			}
			for i, tile := range arrangeXLSWindows(area, len(windows), mode) {
				window := windows[i]
				if window.State() != tango.StateNormal {
					err = window.Restore()
				}
				if err == nil {
					err = window.SetBounds(tango.Rect(tile))
				}
				if err != nil {
					widget.Toast(i18n.T("slides.parity.arrangeError"))
					return
				}
			}
		})
	}
}

func arrangeXLSWindows(area screen.Rect, count int, mode xlsWindowLayout) []screen.Rect {
	if count <= 0 || area.Width <= 0 || area.Height <= 0 {
		return nil
	}
	out := make([]screen.Rect, count)
	for i := range out {
		tile := area
		switch mode {
		case xlsWindowHorizontal:
			top, bottom := i*area.Height/count, (i+1)*area.Height/count
			tile.Y, tile.Height = area.Y+top, bottom-top
		case xlsWindowVertical:
			left, right := i*area.Width/count, (i+1)*area.Width/count
			tile.X, tile.Width = area.X+left, right-left
		case xlsWindowCascade:
			step := min(28, min(area.Width, area.Height)/2/count)
			tile.X, tile.Y = area.X+i*step, area.Y+i*step
			tile.Width, tile.Height = area.Width-(count-1)*step, area.Height-(count-1)*step
		}
		out[i] = tile
	}
	return out
}
