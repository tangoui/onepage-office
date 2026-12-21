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
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/icons"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawWordIconGallery(c *ui.Context, v *wordDocument) {
	if !v.insert.iconGallery {
		return
	}
	options := [][3]struct{ name, label string }{
		{{"star", "slides.parity.iconStar"}, {"check", "slides.parity.iconCheck"}, {"calendar", "ribbon.toolbar.date"}},
		{{"link", "ribbon.toolbar.link"}, {"comment", "ribbon.toolbar.comment"}, {"chart", "ribbon.toolbar.chart"}},
	}
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.icons"), Width: 370, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for _, row := range options {
					ui.Row(c, func() {
						for _, item := range row {
							ui.Key(c, item.name, func() {
								title := i18n.T(item.label)
								box := ui.Column(c, func() {
									s.symbol(c, item.name, 28, p.Ink)
									label(c, fitLabel(c, title, 102, 12), 12, p.Ink2)
								}, layout.Size(104, 64), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Gap(5))
								if buttonHit(c, box, title, v.editor.Document.Settings.ReadOnly, p.Hover).Clicked {
									if s.insertWordIcon(v, item.name) {
										v.insert.iconGallery = false
									}
									widget.Changed(c)
								}
							})
						}
					}, layout.Gap(5))
				}
			}, layout.Pad(16), layout.Gap(5))
		},
	}, &v.insert.iconGallery)
}

func (s *Shell) insertWordIcon(v *wordDocument, name string) bool {
	const extent, size = 36 * 12700, 160
	ink := color.NRGBA{R: 51, G: 65, B: 85, A: 255}
	var list paint.List
	icons.Draw(&list, name, geom.R(8, 8, size-16, size-16), ink, ink, ink, false)
	cpu := paint.NewCPU()
	var pngData bytes.Buffer
	if cpu.Render(&list, geom.Size{W: size, H: size}, 1) != nil || png.Encode(&pngData, cpu.Image()) != nil {
		widget.Toast(i18n.T("word.insert.couldnTInsertThePicture"))
		return false
	}
	rel := v.editor.Document.AddImage(pngData.Bytes(), "png")
	if rel == "" {
		widget.Toast(i18n.T("word.insert.couldnTInsertThePicture"))
		return false
	}
	image := &docx.Image{RelID: rel, WidthEMU: extent, HeightEMU: extent}
	v.editor.InsertInline(image)
	v.insert.image = image
	s.wordChanged(v)
	return true
}
