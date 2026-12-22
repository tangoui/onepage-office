package shell

import (
	"math"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	wordlayout "onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type wordWatermark struct {
	open                            bool
	text, color, orientation, scope string
}

func (s *Shell) wordWatermarkMenu(c *ui.Context, v *wordDocument, bounds geom.Rect) {
	widget.OpenMenu(c, i18n.T("ribbon.toolbar.watermark"), s.wordWatermarkMenuItems(v), geom.Pt(bounds.X, bounds.Bottom()+3))
}

func (s *Shell) wordWatermarkMenuItems(v *wordDocument) []widget.MenuItem {
	current := v.editor.Document.Watermark(v.editor.SectionIndex(), -1)
	items := []widget.MenuItem{{Label: i18n.T("word.watermark.presetWatermarks"), Disabled: true}}
	for _, text := range []string{i18n.T("word.watermark.confidential"), i18n.T("word.watermark.doNotCopy"), i18n.T("word.watermark.draft"), i18n.T("word.watermark.sample"), i18n.T("word.watermark.internalUseOnly")} {
		items = append(items, widget.MenuItem{Label: text, Icon: "water", Checked: current.Text == text, Run: func() {
			s.applyWordWatermark(v, -1, docx.Watermark{Text: text, Color: "1F2328", Diagonal: true})
		}})
	}
	items = append(items, widget.MenuItem{Separator: true},
		widget.MenuItem{Label: i18n.T("doc.dropdown.insertWatermark"), Run: func() {
			text := current.Text
			if text == "" {
				text = i18n.T("word.watermark.internalUseOnlyDoNotDistribute")
			}
			v.watermark = wordWatermark{open: true, text: text, color: "1F2328", orientation: i18n.T("ribbon.toolbar.italic"), scope: i18n.T("word.watermark.entireDocument")}
		}},
		widget.MenuItem{Label: i18n.T("word.watermark.removeWatermark"), Icon: "trash", Run: func() { s.applyWordWatermark(v, -1, docx.Watermark{}) }})
	return items
}

func (s *Shell) applyWordWatermark(v *wordDocument, block int, value docx.Watermark) bool {
	if v.editor.Document.Settings.ReadOnly {
		return false
	}
	if err := v.editor.SetWatermark(block, value); err != nil {
		widget.Toast(err.Error())
		return false
	}
	s.wordChanged(v)
	return true
}

func (s *Shell) drawWordWatermark(c *ui.Context, v *wordDocument) {
	w := &v.watermark
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.watermark.customWatermark2"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("word.watermark.text"), func() string { return w.text }, func(next string) { w.text = next })
				wordSelectValue(c, i18n.T("word.appearance.color"), func() string { return w.color }, func(next string) { w.color = next }, wordOptions([]string{"E5484D", "1F2328", "2B6CF0"}, []string{i18n.T("word.watermark.lightRed"), i18n.T("word.appearance.lightGray"), i18n.T("word.appearance.lightBlue")}))
				wordSelectValue(c, i18n.T("ribbon.toolbar.layout"), func() string { return w.orientation }, func(next string) { w.orientation = next }, wordOptions([]string{i18n.T("ribbon.toolbar.italic"), i18n.T("word.watermark.horizontal")}, nil))
				wordSelectValue(c, i18n.T("word.watermark.applyTo"), func() string { return w.scope }, func(next string) { w.scope = next }, wordOptions([]string{i18n.T("word.watermark.entireDocument"), i18n.T("word.watermark.currentPage")}, nil))
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			text := strings.TrimSpace(w.text)
			if text == "" {
				widget.Toast(i18n.T("word.watermark.enterWatermarkText"))
				return false
			}
			block := -1
			if w.scope == i18n.T("word.watermark.currentPage") {
				if pages := v.pages(); len(pages) > 0 {
					block = watermarkBlock(pages[min(v.page, len(pages)-1)])
				}
				if block < 0 {
					widget.Toast(i18n.T("word.watermark.noBodyParagraphsFoundOnTheCurrentPage"))
					return false
				}
			}
			return s.applyWordWatermark(v, block, docx.Watermark{Text: text, Color: w.color, Diagonal: w.orientation == i18n.T("ribbon.toolbar.italic")})
		},
	}, &w.open)
}

func watermarkBlock(page wordlayout.Page) int {
	for _, item := range page.Body {
		if p, ok := item.(wordlayout.ParaBox); ok && len(p.Path) == 1 && len(p.Lines) > 0 && p.Lines[0].Start == 0 {
			return p.Path[0]
		}
	}
	return -1
}

func (p wordPainter) pageWatermark(page wordlayout.Page, r geom.Rect) {
	if p.view == nil || p.view.editor == nil {
		return
	}
	w := p.view.editor.Document.Watermark(page.Section, watermarkBlock(page))
	if w.Text == "" {
		return
	}
	p.ink = wordColor(w.Color, p.ink)
	p.ink.A = 33
	size := min(68., float64(r.W)/float64(max(6, len([]rune(w.Text))))/float64(p.scale))
	font := wordlayout.FontSpec{Bold: true}
	glyphs := docShaper{}.Shape([]rune(w.Text), font, size)
	var width float64
	for _, g := range glyphs {
		width += g.Advance
	}
	transform := geom.Translate(r.X+r.W/2, r.Y+r.H/2)
	if w.Diagonal {
		transform = transform.Mul(geom.Rotate(-math.Pi / 4))
	}
	p.list.Transform(transform)
	drawWordGlyphs(p.list, wordlayout.Span{Run: -1, Glyphs: glyphs, SizePt: size}, wordlayout.Run{Font: font},
		0, -float32(width)*p.scale/2, float32(size)*p.scale/3, p.scale, p.ink)
	p.list.Pop()
}
