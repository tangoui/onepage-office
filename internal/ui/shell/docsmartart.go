package shell

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

type wordSmartArtEditor struct {
	editor smartArtEditor
	target *docx.Image
}

func (s *Shell) drawWordSmartArtEditor(c *ui.Context, v *wordDocument) {
	art := &v.smartArt
	if !art.editor.open {
		return
	}
	s.drawSmartArtEditor(c, &art.editor, func(values []string) error {
		if err := v.editor.EditSmartArt(art.target, values); err != nil {
			return err
		}
		s.wordChanged(v)
		return nil
	})
}

func (s *Shell) wordSmartArtPress(c *ui.Context, v *wordDocument, page layout.Page, r geom.Rect, g wordPageGeometry, event input.Pointer) bool {
	if event.Kind != input.Press || !r.Contains(event.Pos) || widget.MenuOpen(c) {
		return false
	}
	x, y := float64((event.Pos.X-r.X)/g.scale), float64((event.Pos.Y-r.Y)/g.scale)
	art := hitWordSmartArt(page.Body, x, y)
	if art == nil {
		return false
	}
	open := func() {
		v.smartArt = wordSmartArtEditor{newSmartArtEditor(art.SmartArt), art}
		v.insert.image = nil
		widget.Changed(c)
	}
	switch {
	case event.Button == input.ButtonRight && len(art.SmartArt.Text()) != 0:
		widget.OpenMenu(c, "SmartArt", []widget.MenuItem{{Label: i18n.T("word.smartart.editSmartartText"), Icon: "text", Run: open}}, event.Pos)
	case event.Button == input.ButtonLeft && event.Clicks >= 2:
		open()
	}
	return true
}

func hitWordSmartArt(boxes []layout.Box, x, y float64) *docx.Image {
	for i := len(boxes) - 1; i >= 0; i-- {
		switch b := boxes[i].(type) {
		case layout.ImageBox:
			if b.Image != nil && b.Image.SmartArt != nil && wordContains(b.Frame, x, y) {
				return b.Image
			}
		case layout.ParaBox:
			for _, art := range b.Images {
				if art.Image != nil && art.Image.SmartArt != nil && wordContains(art.Frame, x-b.X, y-b.Y) {
					return art.Image
				}
			}
		case layout.TableBox:
			for _, cell := range b.Cells {
				if wordContains(cell.Bounds, x-b.Frame.X, y-b.Frame.Y) {
					if art := hitWordSmartArt(cell.Content, x-b.Frame.X-cell.Bounds.X, y-b.Frame.Y-cell.Bounds.Y); art != nil {
						return art
					}
				}
			}
		}
	}
	return nil
}
