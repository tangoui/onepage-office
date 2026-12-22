package shell

import (
	"math"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsCustomPrintDialog struct {
	title, name string
	margins     [4]string
	scale       string
	openState   *ui.Signal[bool]
}

func (d *xlsCustomPrintDialog) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (x *xlsDocument) openXLSCustomPrint(title string) {
	ws, _ := x.current()
	settings := ws.PrintSettings()
	m := settings.Margins
	d := xlsCustomPrintDialog{title: title, name: ws.Name(), scale: strconv.Itoa(max(100, settings.Scale)), openState: ui.NewSignal[bool](true)}
	if settings.Scale >= 10 {
		d.scale = strconv.Itoa(settings.Scale)
	}
	for i, v := range [4]float64{m.Left, m.Top, m.Right, m.Bottom} {
		d.margins[i] = strconv.FormatFloat(v, 'f', -1, 64)
	}
	x.advanced.customPrint = d
}

func (s *Shell) drawXLSCustomPrint(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.customPrint
	if !d.openSignal().Get(c) {
		return
	}
	margins := d.title == "sheet.dropdown.customMargins" || d.title == "word.view.pageSetup"
	scale := d.title == "sheet.dropdown.customPrintScale" || d.title == "word.view.pageSetup"
	xlsAdvancedModal(c, d.openSignal(), i18n.T(d.title), 470, func() {
		ui.Column(c, func() {
			if margins {
				label(c, i18n.T("sheet.dropdown.marginInches"), 13, s.palette().Ink2)
				for i, key := range []string{"word.view.left", "word.view.top", "word.view.right", "word.view.bottom"} {
					ui.Key(c, i, func() {
						s.xlsFieldValue(c, i18n.T(key), func() string { return d.margins[i] }, func(next string) { d.margins[i] = next }, nil)
					})
				}
			}
			if scale {
				s.xlsFieldValue(c, i18n.T("sheet.dropdown.scalePercent"), func() string { return d.scale }, func(next string) { d.scale = next }, nil)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		op := sheet.SetPrintLayout{Sheet: d.name}
		if margins {
			var values [4]float64
			for i, value := range d.margins {
				v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
					return i18n.Error("word.view.theMarginsMustFitWithinThePaperSize")
				}
				values[i] = v
			}
			op.Margins = &sheet.PrintMargins{Left: values[0], Top: values[1], Right: values[2], Bottom: values[3]}
		}
		if scale {
			v, err := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(d.scale, "%")), 10, 16)
			if err != nil || v < 10 || v > 400 {
				return i18n.Error("sheet.dropdown.invalidPrintScale")
			}
			op.Scale, op.FitWidth, op.FitHeight = xlsPtr(uint(v)), xlsPtr(0), xlsPtr(0)
		}
		return x.mutate(op)
	})
}
