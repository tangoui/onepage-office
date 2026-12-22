package shell

import (
	"context"
	"image/color"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfAppearance struct {
	cropOpen, watermarkOpen bool
	cropPage                int
	crop                    engine.Rect
	backgroundOpen          bool
	backgroundTitle         string
	backgroundColor         *ui.Signal[string]
	watermarkForm           *ui.Signal[pdfAppearanceWatermarkFormValues]
	cropAllState            *ui.Signal[bool]
}

type pdfAppearanceWatermarkFormValues struct {
	watermark       string
	watermarkColor  string
	watermarkLayout string
	watermarkRange  string
}

func (d *pdfAppearance) cropAllSignal() *ui.Signal[bool] {
	return formSignal(&d.cropAllState)
}

func (d *pdfAppearance) watermarkSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.watermarkForm), func(v *pdfAppearanceWatermarkFormValues) *string { return &v.watermark })
}

func (d *pdfAppearance) watermarkColorSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.watermarkForm), func(v *pdfAppearanceWatermarkFormValues) *string { return &v.watermarkColor })
}

func (d *pdfAppearance) watermarkLayoutSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.watermarkForm), func(v *pdfAppearanceWatermarkFormValues) *string { return &v.watermarkLayout })
}

func (d *pdfAppearance) watermarkRangeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.watermarkForm), func(v *pdfAppearanceWatermarkFormValues) *string { return &v.watermarkRange })
}

func (s *Shell) registerPDFAppearance(add func(command.Command)) {
	add(command.Command{ID: "pd:crop", Label: i18n.T("ribbon.toolbar.crop"), Enabled: s.pdfEditable, Run: func(string) {
		s.setPDFTool(s.activePDF(), "crop")
	}})
	add(command.Command{ID: "pd:insert-watermark", Label: i18n.T("ribbon.toolbar.watermark"), Enabled: s.pdfEditable, Run: func(string) {
		openPDFCustomWatermark(s.activePDF())
	}})
}

func openPDFCustomWatermark(v *pdfDocument) {
	d := &v.appearance
	if d.watermarkSignal().Peek() == "" {
		{
			var nextWatermark string
			var nextWatermarkColor string
			var nextWatermarkRange string
			var nextWatermarkLayout string
			nextWatermark, nextWatermarkColor, nextWatermarkRange, nextWatermarkLayout = i18n.T("word.watermark.internalUseOnlyDoNotDistribute"), i18n.T("word.watermark.lightRed"), i18n.T("word.watermark.entireDocument"), i18n.T("ribbon.toolbar.italic")
			d.watermarkSignal().Set(nextWatermark)
			d.watermarkColorSignal().Set(nextWatermarkColor)
			d.watermarkRangeSignal().Set(nextWatermarkRange)
			d.watermarkLayoutSignal().Set(nextWatermarkLayout)
		}
	}
	d.watermarkOpen = true
}

func (s *Shell) openPDFAppearanceMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("ribbon.toolbar.watermark"):
		items = append(items,
			widget.MenuItem{Label: i18n.T("pdf.dropdown.updateWatermark"), Icon: "water", Run: func() { openPDFCustomWatermark(v) }},
			widget.MenuItem{Label: i18n.T("word.watermark.removeWatermark"), Icon: "trash", Run: func() {
				s.setPDFWatermark(v, engine.Watermark{})
			}},
			widget.MenuItem{Separator: true},
		)
		for _, item := range [][2]string{{i18n.T("word.watermark.internalUseOnly"), i18n.T("word.watermark.internalUseOnlyDoNotDistribute")}, {i18n.T("word.watermark.confidential"), i18n.T("word.watermark.confidential")}, {i18n.T("word.watermark.draft"), i18n.T("word.watermark.draft")}} {
			items = append(items, widget.MenuItem{Label: item[0], Run: func() {
				s.setPDFWatermark(v, engine.Watermark{Text: item[1], Color: [3]uint8{229, 72, 77}, Diagonal: true})
			}})
		}
		items = append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: i18n.T("word.watermark.customWatermark"), Icon: "water", Run: func() {
			openPDFCustomWatermark(v)
		}})
	case i18n.T("ribbon.toolbar.background"):
		for _, key := range []string{"pdf.dropdown.addBackground", "pdf.dropdown.updateBackground"} {
			items = append(items, widget.MenuItem{Label: i18n.T(key), Icon: "fill", Run: func() {
				d := &v.appearance
				d.backgroundTitle, d.backgroundOpen = i18n.T(key), true
				if formSignal(&d.backgroundColor).Peek() == "" {
					formSignal(&d.backgroundColor).Set("#FFF7E0")
				}
			}})
		}
		items = append(items, widget.MenuItem{Label: i18n.T("pdf.dropdown.deleteBackground"), Icon: "trash", Run: func() {
			s.setPDFPageBackground(v, [3]uint8{255, 255, 255})
		}}, widget.MenuItem{Separator: true})
		for _, entry := range []struct {
			label string
			rgb   [3]uint8
		}{
			{i18n.T("pdf.appearance.noBackground"), [3]uint8{255, 255, 255}}, {i18n.T("word.watermark.lightRed"), [3]uint8{255, 239, 240}},
			{i18n.T("word.appearance.lightYellow"), [3]uint8{255, 247, 224}}, {i18n.T("word.appearance.lightBlue"), [3]uint8{234, 245, 252}},
		} {
			col := color.NRGBA{R: entry.rgb[0], G: entry.rgb[1], B: entry.rgb[2], A: 255}
			items = append(items, widget.MenuItem{Label: entry.label, Swatch: &col, Run: func() {
				s.setPDFPageBackground(v, entry.rgb)
			}})
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) setPDFPageBackground(v *pdfDocument, rgb [3]uint8) bool {
	return s.runPDFRewrite(v, i18n.T("pdf.appearance.backgroundUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.SetPDFBackground(ctx, doc, rgb)
	})
}

func pdfHexColor(input string) (color.NRGBA, bool) {
	value := strings.TrimSpace(input)
	if len(value) != 7 || value[0] != '#' {
		return color.NRGBA{}, false
	}
	n, err := strconv.ParseUint(value[1:], 16, 24)
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, err == nil
}

func (s *Shell) setPDFWatermark(v *pdfDocument, options engine.Watermark) bool {
	return s.runPDFRewrite(v, i18n.T("pdf.appearance.watermarkUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.SetPDFWatermark(ctx, doc, options)
	})
}

func (s *Shell) drawPDFAppearanceDialogs(c *ui.Context, v *pdfDocument) {
	d := &v.appearance
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		if d.backgroundOpen {
			widget.Dialog(c, &widget.DialogSpec{
				Title: d.backgroundTitle, Width: 400, Centered: true,
				Body: func(c *ui.Context, _ int) {
					ui.Column(c, func() { s.drawPDFFieldColor(c, i18n.T("word.appearance.color"), formSignal(&d.backgroundColor)) }, layout.Pad(16))
				},
				OnOK: func() bool {
					col, valid := pdfHexColor(formSignal(&d.backgroundColor).Peek())
					if !valid {
						return false
					}
					return s.setPDFPageBackground(v, [3]uint8{col.R, col.G, col.B})
				},
			}, &d.backgroundOpen)
		}
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.appearance.cropPages"), Width: 400, Centered: true, OK: i18n.T("ribbon.toolbar.crop"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					ui.Checkbox(c, i18n.T("pdf.appearance.applyToAllPages"), d.cropAllSignal()).Changed()
				}, layout.Pad(16))
			},
			OnOK: func() bool {
				pages := []int{d.cropPage}
				if d.cropAllSignal().Peek() {
					for i := range v.Sizes {
						if i != d.cropPage {
							pages = append(pages, i)
						}
					}
				}
				if !s.runPDFRewrite(v, i18n.T("pdf.appearance.pagesCropped"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					return engine.CropPDFPages(ctx, doc, pages, d.crop)
				}) {
					return false
				}
				s.setPDFTool(v, "select")
				return true
			}}, &d.cropOpen)
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.watermark.customWatermark2"), Width: 420, Centered: true,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					s.pdfFormRow(c, i18n.T("word.watermark.text"), func() {
						ui.Input(c, d.watermarkSignal()).A11yLabel(i18n.T("word.watermark.text")).Layout(layout.Grow(1)).Changed()
					})
					s.pdfFormRow(c, i18n.T("word.appearance.color"), func() {
						ui.Select(c, d.watermarkColorSignal(), ui.Opts(i18n.T("word.watermark.lightRed"), i18n.T("word.appearance.lightGray"), i18n.T("word.appearance.lightBlue"))).A11yLabel(i18n.T("word.appearance.color")).Layout(layout.Grow(1)).Changed()
					})
					s.pdfFormRow(c, i18n.T("ribbon.toolbar.layout"), func() {
						ui.RadioGroup(c, d.watermarkLayoutSignal(), ui.Opts(i18n.T("ribbon.toolbar.italic"), i18n.T("word.watermark.horizontal"))).Changed()
					})
					s.pdfFormRow(c, i18n.T("word.watermark.applyTo"), func() {
						ui.Select(c, d.watermarkRangeSignal(), ui.Opts(i18n.T("word.watermark.entireDocument"), i18n.T("word.watermark.currentPage"))).A11yLabel(i18n.T("word.watermark.applyTo")).Layout(layout.Grow(1)).Changed()
					})
				}, layout.Pad(16), layout.Gap(10))
			}, OnOK: func() bool {
				opt := engine.Watermark{Text: d.watermarkSignal().Peek(), Diagonal: d.watermarkLayoutSignal().Peek() == i18n.T("ribbon.toolbar.italic")}
				opt.Color = map[string][3]uint8{i18n.T("word.watermark.lightRed"): {229, 72, 77}, i18n.T("word.appearance.lightGray"): {31, 35, 40}, i18n.T("word.appearance.lightBlue"): {43, 108, 240}}[d.watermarkColorSignal().Peek()]
				if d.watermarkRangeSignal().Peek() == i18n.T("word.watermark.currentPage") {
					opt.Pages = []int{v.Current}
				}
				return s.setPDFWatermark(v, opt)
			}}, &d.watermarkOpen)
	})
}
