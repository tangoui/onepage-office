package shell

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

const pptPaperMasterMode = 5

type pptPaperEditor struct {
	kind   pptx.PaperMasterKind
	bg     string
	values [4]string
}

var pptPaperFields = []struct{ kind, key string }{
	{"hdr", "word.insert.header"}, {"ftr", "word.insert.footer"},
	{"dt", "ribbon.toolbar.date"}, {"sldNum", "ribbon.toolbar.pageNumber"},
}

func (s *Shell) registerPPTPaperMasters(add func(command.Command)) {
	for _, item := range []struct {
		id, label string
		kind      pptx.PaperMasterKind
	}{{"handout", "slides.parity.handoutMaster", pptx.HandoutMaster}, {"notes", "slides.parity.notesMaster", pptx.NotesMaster}} {
		add(command.Command{ID: "p:view:" + item.id + "-master", Label: i18n.T(item.label),
			Enabled: func() bool { v := s.activePPT(); return v != nil && !v.poster },
			Checked: func() bool {
				v := s.activePPT()
				return v != nil && v.viewMode == pptPaperMasterMode && v.paperMaster.kind == item.kind
			}, Run: func(string) {
				v := s.activePPT()
				v.edit, v.viewMode = nil, pptPaperMasterMode
				v.paperMaster = pptPaperEditor{kind: item.kind}
				master := v.p.PaperMaster(item.kind)
				if master != nil && master.Background.Color.Kind == "srgbClr" {
					v.paperMaster.bg = master.Background.Color.Value
				}
				for i, field := range pptPaperFields {
					v.paperMaster.values[i] = master.Text(field.kind)
				}
			}})
	}
}

func (s *Shell) drawPPTPaperMaster(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	editor := &v.paperMaster
	title := "slides.parity.handoutMaster"
	if editor.kind == pptx.NotesMaster {
		title = "slides.parity.notesMaster"
	}
	master := v.p.PaperMaster(editor.kind)
	p := s.palette()
	ui.Row(c, func() {
		ui.Div(c, layout.Grow(1), layout.MinW(0)).Semantics(a11y.RoleImage, i18n.T(title)).
			Paint(func(l *paint.List, bounds geom.Rect) {
				bounds = bounds.Inset(geom.VH(28, 28))
				size := pptPaperSize(v.p, editor.kind)
				scale := min(bounds.W/size.W, bounds.H/size.H)
				if scale <= 0 {
					return
				}
				rect := geom.R(bounds.X+(bounds.W-size.W*scale)/2, bounds.Y+(bounds.H-size.H*scale)/2, size.W*scale, size.H*scale)
				l.Shadows(rect, geom.Rad(2), paperShadow())
				l.Fill(rect, geom.Rad(0), color.NRGBA{255, 255, 255, 255})
				drawPaperMaster(l, v.p, master, rect)
			})
		ui.Column(c, func() {
			for i, field := range pptPaperFields {
				wordTextValue(c, i18n.T(field.key), func() string { return editor.values[i] }, func(next string) { editor.values[i] = next })
			}
			wordTextValue(c, i18n.T("m6d.backgroundHex"), func() string { return editor.bg }, func(next string) { editor.bg = next })
			ui.Row(c, func() {
				if ui.Button(c, i18n.T("sheet.advanced.ok")).Primary().Clicked() {
					s.applyPPTPaperMaster(tab, v)
				}
				if ui.Button(c, i18n.T("m6d.closeMaster")).Clicked() {
					v.viewMode = 0
				}
			}, layout.Gap(8))
		}, layout.W(280), layout.Shrink(0), layout.Pad(14), layout.Gap(10)).Bg(p.Panel)
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Desk)
}

func (s *Shell) applyPPTPaperMaster(tab *workspace.Doc, v *pptDocument) {
	editor := &v.paperMaster
	var background dml.Paint
	master := v.p.PaperMaster(editor.kind)
	hex := strings.TrimPrefix(strings.TrimSpace(editor.bg), "#")
	if hex != "" {
		if _, err := strconv.ParseUint(hex, 16, 24); err != nil || len(hex) != 6 {
			widget.Toast(i18n.T("slides.parity.invalidMasterColor"))
			return
		}
		background = dml.Paint{Kind: "solidFill", Color: pptRGB(hex)}
	} else if master != nil && master.Background.Color.Kind != "srgbClr" {
		background = master.Background
	}
	fields := make(map[string]string)
	for i, field := range pptPaperFields {
		if editor.values[i] != master.Text(field.kind) {
			fields[field.kind] = editor.values[i]
		}
	}
	if err := v.p.EditPaperMaster(editor.kind, background, fields); err != nil {
		widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
		return
	}
	tab.Dirty = true
}

func pptPaperSize(deck *pptx.Presentation, kind pptx.PaperMasterKind) geom.Size {
	if deck.PaperMaster(kind) == nil {
		return geom.Size{W: 595, H: 842}
	}
	w, h := deck.PaperSize()
	return geom.Size{W: float32(w) / slidepaint.EMUPerPoint, H: float32(h) / slidepaint.EMUPerPoint}
}

func drawPaperMaster(list *paint.List, deck *pptx.Presentation, master *pptx.PaperMaster, at geom.Rect) {
	if master == nil {
		return
	}
	page := *deck
	page.SlideWEMU, page.SlideHEMU = deck.PaperSize()
	shapes := make([]pptx.Shape, 0, len(master.Shapes))
	for _, item := range master.Shapes {
		if sp, ok := item.(*pptx.SpShape); ok && sp.Placeholder != nil && (sp.Placeholder.Type == "sldImg" || sp.Placeholder.Type == "body") {
			continue
		}
		shapes = append(shapes, item)
	}
	scale := min(at.W*slidepaint.EMUPerPoint/float32(page.SlideWEMU), at.H*slidepaint.EMUPerPoint/float32(page.SlideHEMU))
	slidepaint.Paint(list, &pptx.Slide{SlideStyle: master.SlideStyle, Shapes: shapes}, &page, scale,
		slidepaint.Opt{Origin: geom.Pt(at.X, at.Y), TemplatePart: master.PartName})
}

func pptMasterSlot(master *pptx.PaperMaster, kind string, page *pptx.Presentation, size geom.Size, fallback geom.Rect) geom.Rect {
	shape := master.Placeholder(kind)
	if shape == nil || shape.Xfrm.ExtCX <= 0 || shape.Xfrm.ExtCY <= 0 {
		return fallback
	}
	w, h := page.PaperSize()
	x, y := size.W/float32(w), size.H/float32(h)
	f := shape.Xfrm
	return geom.R(float32(f.OffX)*x, float32(f.OffY)*y, float32(f.ExtCX)*x, float32(f.ExtCY)*y)
}
