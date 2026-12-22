package shell

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsWatermarkDialog struct {
	name, value string
	openState   *ui.Signal[bool]
}

func (d *xlsWatermarkDialog) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (s *Shell) xlsBackgroundMenu(x *xlsDocument, watermark bool) []widget.MenuItem {
	ws, _ := x.current()
	name := ws.Name()
	if watermark {
		return []widget.MenuItem{
			{Label: i18n.T("sheet.dropdown.insertWatermark"), Icon: "water", Run: func() {
				x.advanced.watermark = xlsWatermarkDialog{name: name, openState: ui.NewSignal[bool](true)}
			}},
			{Label: i18n.T("sheet.dropdown.removeWatermark"), Icon: "clear", Disabled: !x.book.SheetHasWatermark(name), Run: func() {
				xlsToast(x.mutate(sheet.SetSheetBackground{Sheet: name, Watermark: true}))
			}},
		}
	}
	return []widget.MenuItem{
		{Label: i18n.T("sheet.dropdown.setBackground"), Icon: "image", Disabled: s.pdf.pickImage == nil, Run: func() {
			data, err := s.pdf.pickImage()
			if err != nil {
				s.pdfDialogError(err)
			} else if len(data) != 0 {
				xlsToast(x.mutate(sheet.SetSheetBackground{Sheet: name, Data: data}))
			}
		}},
		{Label: i18n.T("sheet.dropdown.removeBackground"), Icon: "clear", Disabled: ws.Background() == nil, Run: func() {
			xlsToast(x.mutate(sheet.SetSheetBackground{Sheet: name}))
		}},
	}
}

func (s *Shell) drawXLSWatermark(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.watermark
	if !d.openSignal().Get(c) {
		return
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.dropdown.insertWatermark"), 440, func() {
		ui.Column(c, func() {
			s.xlsFieldValue(c, i18n.T("ribbon.toolbar.text"), func() string { return d.value }, func(next string) { d.value = next }, nil)
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		value := strings.TrimSpace(d.value)
		if value == "" {
			return i18n.Error("sheet.drawing.enterText")
		}
		const width, height = 350, 205
		style := c.TextStyle(36, text.Semibold)
		shaped := text.Shape(value, style, c.TextOpts(text.Options{MaxWidth: width - 56, MaxLines: 1, Ellipsis: true}))
		var list paint.List
		list.Transform(geom.RotateAround(-math.Pi/6, geom.Pt(width/2, height/2)))
		list.Glyphs(geom.Pt((width-shaped.Width)/2, height/2), shaped.Glyphs, color.NRGBA{R: 96, G: 109, B: 124, A: 58})
		list.Pop()
		cpu := paint.NewCPU()
		if err := cpu.Render(&list, geom.Size{W: width, H: height}, 1); err != nil {
			return err
		}
		var data bytes.Buffer
		if err := png.Encode(&data, cpu.Image()); err != nil {
			return err
		}
		return x.mutate(sheet.SetSheetBackground{Sheet: d.name, Data: data.Bytes(), Watermark: true})
	})
}

func paintXLSSheetBackground(list *paint.List, ws *sheet.Sheet, gridWidth, gridHeight float32, origin geom.Point, scale float32) {
	img := ws.Background()
	if img == nil {
		return
	}
	dim := img.Bounds().Size()
	width := max(16, float32(dim.X)*scale)
	height := max(16, float32(dim.Y)*scale)
	list.Clip(geom.R(origin.X, origin.Y, gridWidth-origin.X, gridHeight-origin.Y), geom.Rad(0))
	for y := origin.Y; y < gridHeight; y += height {
		for x := origin.X; x < gridWidth; x += width {
			list.DrawImage(img, geom.R(x, y, width, height), geom.Rad(0))
		}
	}
	list.Pop()
}
