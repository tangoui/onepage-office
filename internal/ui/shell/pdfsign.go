package shell

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/widget"
)

type pdfSignature struct {
	open     bool
	drawing  bool
	paths    [][]geom.Point
	color    color.NRGBA
	images   []image.Image
	data     [][]byte
	selected int
	form     *ui.Signal[pdfSignatureFormValues]
}

type pdfSignatureFormValues struct {
	name string
	save bool
}

func (d *pdfSignature) nameSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfSignatureFormValues) *string { return &v.name })
}

func (d *pdfSignature) saveSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pdfSignatureFormValues) *bool { return &v.save })
}

type pdfStamp struct {
	name  string
	color color.NRGBA
}

var pdfStamps = i18n.ByLocale(func() []pdfStamp {
	return []pdfStamp{
		{i18n.T("pdf.sign.reviewed"), defaultPDFInk}, {i18n.T("pdf.sign.approved"), pdfInkColors[2]}, {i18n.T("word.watermark.confidential"), defaultPDFInk},
		{i18n.T("word.watermark.draft"), pdfInkColors[1]}, {i18n.T("pdf.sign.void"), color.NRGBA{R: 134, G: 144, B: 156, A: 255}}, {i18n.T("pdf.sign.paid"), pdfInkColors[2]},
	}
})

func (s *Shell) openPDFSignature() {
	v := s.activePDF()
	if v == nil {
		s.pdf.signAfterOpen = true
		s.chooseFiles(kind.PDF)
		return
	}
	s.initPDFSignature(v)
}

func (s *Shell) initPDFSignature(v *pdfDocument) {
	v.signature = pdfSignature{open: true, color: pdfInkColors[4], selected: -1, form: ui.NewSignal(pdfSignatureFormValues{save: true})}
	data, err := s.st.Signatures()
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	for _, raw := range data {
		if im, err := png.Decode(bytes.NewReader(raw)); err == nil {
			v.signature.images = append(v.signature.images, im)
			v.signature.data = append(v.signature.data, raw)
		}
	}
}

func (s *Shell) drawPDFSignature(c *ui.Context, v *pdfDocument) {
	sig := &v.signature
	if !sig.open {
		return
	}
	p := s.palette()
	mode := 0
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdf.sign.addSignature"), Width: 520, Centered: true, OK: fmt.Sprintf(i18n.T("pdf.sign.placeOnPage"), v.Current+1), Tabs: []string{i18n.T("pdf.sign.draw"), i18n.T("pdf.sign.type"), i18n.T("pdf.sign.savedSignatures")},
		Body: func(c *ui.Context, tab int) {
			mode = tab
			ui.Column(c, func() {
				switch tab {
				case 0:
					s.drawSignaturePad(c, sig)
				case 1:
					ui.Input(c, sig.nameSignal()).A11yLabel(i18n.T("pdf.sign.signatureText")).Placeholder(i18n.T("pdf.sign.signatureText")).Layout(layout.H(46)).Changed()
					ui.Div(c, layout.H(105)).Bg(p.Paper).Radius(8).Paint(func(l *paint.List, r geom.Rect) {
						layout := text.Shape(sig.nameSignal().Peek(), signatureStyle(44), text.Options{MaxWidth: r.W - 20})
						l.Glyphs(geom.Pt(r.X+(r.W-layout.Width)/2, r.Y+(r.H-layout.Height)/2), layout.Glyphs, sig.color)
					})
				case 2:
					if len(sig.images) == 0 {
						label(c, i18n.T("pdf.sign.noSavedSignaturesYetDrawYourSignatureAnd"), 12, p.Ink3)
					}
					ui.Scroll(c, func() {
						for i, im := range sig.images {
							box := ui.Div(c, layout.Size(170, 58)).Bg(p.Panel2).Radius(6).Paint(func(l *paint.List, r geom.Rect) { l.DrawImage(im, r, geom.Rad(4)) })
							if i == sig.selected {
								box.Border(1, p.Accent)
							}
							if buttonHit(c, box, fmt.Sprintf(i18n.T("pdf.sign.signature"), i+1), false, p.Hover).Clicked {
								sig.selected = i
								widget.Changed(c)
							}
						}
					}, layout.MaxH(170), layout.Gap(6))
				}
				ui.Checkbox(c, i18n.T("pdf.sign.saveOnThisDeviceForLater"), sig.saveSignal()).Changed()
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			var raw []byte
			var err error
			switch mode {
			case 0:
				raw, err = pdfSignaturePNG("", sig.paths, sig.color)
			case 1:
				raw, err = pdfSignaturePNG(sig.nameSignal().Peek(), nil, sig.color)
			case 2:
				if sig.selected < 0 {
					widget.Toast(i18n.T("pdf.sign.selectASavedSignature"))
					return false
				}
				raw = sig.data[sig.selected]
			}
			if err != nil {
				widget.Toast(err.Error())
				return false
			}
			if sig.saveSignal().Peek() && mode != 2 {
				if err := s.st.SaveSignature(raw); err != nil {
					widget.Toast(err.Error())
					return false
				}
			}
			page := v.Current
			size := v.Sizes[page]
			start := engine.Point{X: size[0] * .38, Y: size[1] * .69}
			end := engine.Point{X: start.X + size[0]*.26, Y: start.Y + size[1]*.09}
			s.addPDFAnnot(v, pdfAnnotation{page, engine.Annot{Type: "image", Rect: pdfRect(start, end), Color: color.NRGBA{A: 255}, Opacity: 1, Author: i18n.T("docview.me"), Contents: i18n.T("ribbon.toolbar.signature"), Image: raw}})
			v.Jump(page, start.Y, true)
			widget.Toast(fmt.Sprintf(i18n.T("pdf.sign.signaturePlacedOnPageDragItToAdjust"), page+1))
			return true
		},
	}, &sig.open)
}

func (s *Shell) drawSignaturePad(c *ui.Context, sig *pdfSignature) {
	p := s.palette()
	pad := ui.Div(c, layout.H(170)).Bg(p.Paper).Radius(8).Border(1, p.Line2).Paint(func(l *paint.List, r geom.Rect) {
		guide := r.Y + r.H*.735
		for x := r.X + 20; x < r.Right()-20; x += 8 {
			l.Line(geom.Pt(x, guide), geom.Pt(min(x+4, r.Right()-20), guide), 1, p.Line2)
		}
		paintSignatureStrokes(l, sig.paths, r, sig.color)
	})
	pad.Interact(input.CursorDefault)
	r := pad.Rect()
	for _, e := range c.PointerEvents() {
		point := geom.Pt(min(1, max(0, (e.Pos.X-r.X)/max(1, r.W))), min(1, max(0, (e.Pos.Y-r.Y)/max(1, r.H))))
		switch e.Kind {
		case input.Press:
			if e.Button == input.ButtonLeft && r.Contains(e.Pos) {
				sig.drawing = true
				sig.paths = append(sig.paths, []geom.Point{point})
				widget.Changed(c)
			}
		case input.Move:
			if sig.drawing && len(sig.paths) > 0 {
				i := len(sig.paths) - 1
				sig.paths[i] = append(sig.paths[i], point)
				widget.Changed(c)
			}
		case input.Release:
			sig.drawing = false
		}
	}
	ui.Row(c, func() {
		label(c, i18n.T("pdf.sign.drawInTheBoxWithYourMouseOr"), 12, p.Ink3).Layout(layout.Grow(1))
		s.pdfColorChoices(c, []color.NRGBA{pdfInkColors[4], pdfInkColors[1], defaultPDFInk}, []string{i18n.T("pdf.right.black"), i18n.T("pdf.right.blue"), i18n.T("pdf.right.red")}, sig.color, func(col color.NRGBA) { sig.color = col })
		if ui.Button(c, i18n.T("pdf.advanced.remove")).Clicked() {
			sig.paths = nil
			widget.Changed(c)
		}
	}, layout.Middle(), layout.Gap(6))
}

func paintSignatureStrokes(l *paint.List, paths [][]geom.Point, r geom.Rect, ink color.NRGBA) {
	pos := func(p geom.Point) geom.Point { return geom.Pt(r.X+p.X*r.W, r.Y+p.Y*r.H) }
	for _, path := range paths {
		for i := 1; i < len(path); i++ {
			l.Line(pos(path[i-1]), pos(path[i]), 2.5, ink)
		}
	}
}

func signatureStyle(size float32) text.Style {
	return text.Style{Size: size, Italic: true, FontFamily: "PingFang SC, Microsoft YaHei, Noto Sans CJK SC, serif", Lang: "zh-Hans"}
}

func pdfSignaturePNG(name string, paths [][]geom.Point, ink color.NRGBA) ([]byte, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		inked := false
		for _, path := range paths {
			if len(path) > 1 {
				inked = true
				break
			}
		}
		if !inked {
			return nil, errors.New(i18n.T("pdf.sign.drawYourSignatureInTheBoxFirst"))
		}
	}
	const width, height = 488, 170
	var list paint.List
	if name != "" {
		shape := text.Shape(name, signatureStyle(48), text.Options{MaxWidth: width - 20, MaxLines: 1, Ellipsis: true})
		list.Glyphs(geom.Pt((width-shape.Width)/2, (height-shape.Height)/2), shape.Glyphs, ink)
	} else {
		paintSignatureStrokes(&list, paths, geom.R(0, 0, width, height), ink)
	}
	cpu := paint.NewCPU()
	if err := cpu.Render(&list, geom.Size{W: width, H: height}, 2); err != nil {
		return nil, err
	}
	var data bytes.Buffer
	if err := png.Encode(&data, cpu.Image()); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func (s *Shell) pdfStampMenu(v *pdfDocument) []widget.MenuItem {
	items := []widget.MenuItem{{Label: i18n.T("pdf.sign.standardStamps"), Header: true}}
	for _, stamp := range pdfStamps() {
		ink := stamp.color
		items = append(items, widget.MenuItem{Label: stamp.name, Swatch: &ink, Run: func() { s.armPDFStamp(v, stamp) }})
	}
	return append(items, widget.MenuItem{Separator: true},
		widget.MenuItem{Label: i18n.T("pdf.sign.dynamicStampsWithDate"), Icon: "clock", Run: func() {
			s.armPDFStamp(v, pdfStamp{i18n.T("pdf.sign.reviewed2") + time.Now().Format("2006/1/2"), defaultPDFInk})
		}},
		widget.MenuItem{Label: i18n.T("pdf.sign.customStamp"), Icon: "stamp", Run: func() { v.stampName = ""; v.stampOpen = true }},
	)
}

func (s *Shell) armPDFStamp(v *pdfDocument, stamp pdfStamp) {
	v.stamp = stamp
	s.setPDFTool(v, "stamp")
	widget.Toast(i18n.T("pdf.sign.clickThePageToPlaceTheStamp"))
}

func (s *Shell) placePDFStamp(v *pdfDocument, page int, start engine.Point, stamp pdfStamp) {
	w := max(110, float64(len([]rune(stamp.name)))*17+20)
	end := engine.Point{X: start.X + w, Y: start.Y + 52}
	a := engine.Annot{Type: "stamp", Contents: stamp.name, Rect: pdfRect(start, end), FontSize: 16, Width: 2, Color: stamp.color, Opacity: .85, Author: i18n.T("docview.me")}
	s.addPDFAnnot(v, pdfAnnotation{page, a})
	v.Tool = "select"
	widget.Toast(fmt.Sprintf(i18n.T("pdf.sign.stampedPageWith"), page+1, stamp.name))
}

func (s *Shell) drawPDFStamp(c *ui.Context, v *pdfDocument) {
	if !v.stampOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.sign.customStamp2"), Width: 420, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			bindField(c, &v.stampName, func(signal *ui.Signal[string]) *ui.InputW {
				// TODO(signals-field)
				return ui.Input(c, signal).A11yLabel(i18n.T("pdf.sign.stampText")).Placeholder(i18n.T("pdf.sign.stampText")).MaxLength(36)
			})
		}, layout.Pad(16))
	}, OnOK: func() bool {
		name := strings.TrimSpace(v.stampName)
		if name == "" {
			widget.Toast(i18n.T("pdf.sign.enterStampText"))
			return false
		}
		s.armPDFStamp(v, pdfStamp{name, defaultPDFInk})
		return true
	}}, &v.stampOpen)
}
