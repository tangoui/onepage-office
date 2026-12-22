package shell

import (
	"context"
	"image"

	"image/png"
	"os"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) pptDesignDropdown(c *ui.Context, bounds geom.Rect, v *pptDocument, title string) []widget.MenuItem {
	if s.ws.Active().RibbonTab != "ribbon.tab.design" {
		return nil
	}
	switch title {
	case i18n.T("ribbon.toolbar.background"):
		return []widget.MenuItem{
			{Label: i18n.T("slides.dropdown.design.fill"), Icon: "fill", Run: func() {
				s.openPPTDropdown(c, bounds, i18n.T("slides.dropdown.design.fill"))
			}},
			{Label: i18n.T("slides.dropdown.design.savePicture"), Icon: "image", Disabled: s.pptSave.media.app == nil,
				Run: func() { s.savePPTBackground(v) }},
		}
	case i18n.T("m6d.slideMaster"):
		return []widget.MenuItem{
			{Label: i18n.T("slides.dropdown.design.importTemplate"), Disabled: s.opener == nil,
				Run: func() { s.importPPTDesignTemplate(v) }},
			s.pptMenuCommand(c, "slides.dropdown.design.currentTemplate", "layout", "p:view:master"),
			{Separator: true},
			s.pptMenuCommand(c, "ribbon.toolbar.reset", "rotate", "p:reset"),
			{Separator: true},
			{Label: i18n.T("slides.dropdown.design.customText"), Run: func() {
				v.home.mode = "font"
				formSignal(&v.home.to).Set("")
			}},
		}
	case i18n.T("slides.parity.unifyFont"):
		return []widget.MenuItem{s.pptMenuCommand(c, "slides.dropdown.design.bulkFont", "text", "p:wps:font")}
	}
	return nil
}

func (s *Shell) importPPTDesignTemplate(v *pptDocument) {
	files, err := s.opener(kind.PPT)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(files) == 0 {
		return
	}
	template, err := pptx.Open(context.Background(), files[0])
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	if template.Theme != nil {
		restore := v.deckState()
		v.p.SetTheme(template.Theme)
		v.finishPPTDeckEdit(s.ws.Active(), restore)
	}
}

func renderPPTBackground(v *pptDocument) image.Image {
	canvas := *v.current()
	canvas.Shapes = nil
	canvas.ShowMasterShapes = false
	ink := []pptx.InkStroke{}
	width, height := slidepaint.SlideSize(v.p)
	scale := 1600 / max(width, height)
	return slidepaint.Thumbnail(&canvas, v.p, int(width*scale+.5), int(height*scale+.5), slidepaint.Opt{InkOverride: &ink})
}

func (s *Shell) savePPTBackground(v *pptDocument) {
	w := &s.pptSave.media
	name, err := dialog.Save(w.app, dialog.FileOptions{Parent: w.surface, Title: i18n.T("slides.dropdown.design.savePicture"),
		Filename: "background.png", Filters: []dialog.FileFilter{{Name: "PNG", Patterns: []string{"*.png"}}}})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	file, err := os.Create(name)
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	err = png.Encode(file, renderPPTBackground(v))
	closeErr := file.Close()
	if err != nil {
		widget.Toast(err.Error())
	} else if closeErr != nil {
		widget.Toast(closeErr.Error())
	}
}
