package shell

import (
	"strings"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type wordArtDialog struct {
	open         bool
	value, color string
	prior        *docx.WordArt
	shadowState  *ui.Signal[bool]
}

func (d *wordArtDialog) shadowSignal() *ui.Signal[bool] {
	return formSignal(&d.shadowState)
}

func (s *Shell) drawWordArtDialog(c *ui.Context, v *wordDocument) {
	d := &v.wordArt
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.wordArt"), Width: 440, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("ribbon.toolbar.text"), func() string { return d.value }, func(next string) { d.value = next })
				wordSelectValue(c, i18n.T("word.appearance.color"), func() string { return d.color }, func(next string) { d.color = next }, wordOptions(
					[]string{"2B6CF0", "C2410C", "15803D", "253045"},
					[]string{i18n.T("ribbon.toolbar.blue"), i18n.T("doc.parity.wordArtOrange"), i18n.T("ribbon.toolbar.green"), i18n.T("word.commands.black")},
				))
				ui.Checkbox(c, i18n.T("doc.parity.wordArtShadow"), d.shadowSignal()).Changed()
			}, uilayout.Pad(16), uilayout.Gap(8))
		},
		OnOK: func() bool {
			value := strings.TrimSpace(d.value)
			if value == "" || utf8.RuneCountInString(value) > 120 {
				widget.Toast(i18n.T("m6d.invalidTypeValue"))
				return false
			}
			art := &docx.WordArt{Text: value, Color: d.color, Shadow: d.shadowSignal().Peek(),
				WidthEMU: int64(min(320, max(44, utf8.RuneCountInString(value)*20)) * 12700), HeightEMU: 34 * 12700}
			v.editor.UpdateWordArt(d.prior, art)
			s.wordChanged(v)
			return true
		},
	}, &d.open)
}

func (p wordPainter) paintWordArt(run layout.Run, span layout.Span, x, y float32, line layout.Line) {
	art := run.WordArt
	font := run.Font
	font.Bold = true
	script := docScript([]rune(art.Text), font)
	size := float64(min(28, float32(run.Object.Height)-4)) * float64(p.scale)
	style, _ := docTextStyle(font, size, script)
	shaped := text.Shape(art.Text, style, text.Options{NoWrap: true})
	natural := shaped.Width
	if natural > float32(span.Width)*p.scale {
		style, _ = docTextStyle(font, size*float64(float32(span.Width)*p.scale/natural), script)
		shaped = text.Shape(art.Text, style, text.Options{NoWrap: true})
	}
	if len(shaped.Lines) == 0 {
		return
	}
	at := geom.Pt(x+float32(span.X)*p.scale, y+float32(line.Ascent)*p.scale-shaped.Lines[0].Baseline)
	if art.Shadow {
		p.list.Glyphs(geom.Pt(at.X+2*p.scale, at.Y+2*p.scale), shaped.Glyphs, wordColor("64748B", p.ink))
	}
	p.list.Glyphs(at, shaped.Glyphs, wordColor(art.Color, p.ink))
}
