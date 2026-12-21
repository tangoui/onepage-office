package shell

import (
	"bytes"
	"image/color"
	"image/png"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/icons"
	"onepage-office/internal/ui/widget"
)

var pptGalleryIcons = []struct{ icon, title string }{
	{"star", "slides.parity.iconStar"}, {"check", "slides.parity.iconCheck"}, {"calendar", "ribbon.toolbar.date"},
	{"speaker", "ribbon.toolbar.audio"}, {"image", "ribbon.toolbar.pictures"}, {"chart", "ribbon.toolbar.chart"},
}

func (s *Shell) drawPPTIconGallery(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.parity.icons"), Width: 370,
		NoCancel: true, OK: i18n.T("shell.commands.close"), Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for _, row := range [][]struct{ icon, title string }{pptGalleryIcons[:3], pptGalleryIcons[3:]} {
					ui.Row(c, func() {
						for _, item := range row {
							title := i18n.T(item.title)
							box := ui.Column(c, func() {
								s.symbol(c, item.icon, 26, p.Ink)
								label(c, title, 12, p.Ink2)
							}, layout.Size(104, 58), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Gap(4))
							if buttonHit(c, box, title, false, p.Hover).Clicked && v.insertPPTIcon(item.icon, title) {
								v.changed(tab)
								v.wps.open = false
								widget.Changed(c)
							}
						}
					}, layout.Gap(5))
				}
			}, layout.Pad(16), layout.Gap(5))
		}}, &v.wps.open)
}

func (v *pptDocument) insertPPTIcon(icon, title string) bool {
	const size = 160
	ink := color.NRGBA{R: 51, G: 65, B: 85, A: 255}
	var list paint.List
	icons.Draw(&list, icon, geom.R(8, 8, size-16, size-16), ink, ink, ink, false)
	cpu := paint.NewCPU()
	var out bytes.Buffer
	if cpu.Render(&list, geom.Size{W: size, H: size}, 1) != nil || png.Encode(&out, cpu.Image()) != nil || !v.insertImage(out.Bytes()) {
		return false
	}
	pic := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	side := min(v.p.SlideWEMU, v.p.SlideHEMU) / 7
	pic.Xfrm.OffX, pic.Xfrm.OffY = (v.p.SlideWEMU-side)/2, (v.p.SlideHEMU-side)/2
	pic.Xfrm.ExtCX, pic.Xfrm.ExtCY, pic.Name = side, side, title
	return true
}
