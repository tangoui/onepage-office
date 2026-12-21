package shell

import (
	"context"
	"io"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

type posterTemplate struct {
	key, title, subtitle           string
	background, accent, foreground string
}

var posterTemplates = []posterTemplate{
	{"addons.eventPoster", "addons.eventTitle", "addons.eventSubtitle", "123338", "C9EF72", "FFFFFF"},
	{"addons.noticePoster", "addons.noticeTitle", "addons.noticeSubtitle", "FDF1E4", "CB4437", "27231F"},
}

func posterSlide(preset posterTemplate) *pptDocument {
	p := pptx.New()
	p.SlideWEMU, p.SlideHEMU = 595*12700, 842*12700
	v := newPPTDocument(p)
	v.poster = true
	v.hideNotes = true
	view := v.view()
	fill := func(geometry, color string, x, y, w, h float64) {
		view.Add(&pptx.SpShape{
			Name: i18n.T("ribbon.toolbar.shapes"), Geom: geometry, Xfrm: v.fraction(x, y, w, h),
			Fill: dml.Paint{Kind: "solidFill", Color: pptRGB(color)}, Line: dml.Paint{Kind: "noFill"},
		})
	}
	copy := func(key string, size int, bold bool, x, y, w, h float64) {
		view.Add(&pptx.SpShape{
			Name: i18n.T("ribbon.toolbar.textBox"), Xfrm: v.fraction(x, y, w, h),
			Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{
				Text: i18n.T(key), SizeHundredthPt: size, Bold: bold, Color: pptRGB(preset.foreground),
			}}}}},
		})
	}
	fill("rect", preset.background, 0, 0, 1, 1)
	fill("rect", preset.accent, .09, .13, .13, .009)
	if preset.key == "addons.eventPoster" {
		fill("rect", preset.accent, .09, .51, .82, .34)
		fill("parallelogram", preset.background, .18, .52, .64, .32)
		fill("rect", preset.accent, .455, .57, .09, .22)
	} else {
		fill("rect", preset.accent, .09, .55, .82, .018)
		fill("rect", preset.accent, .09, .58, .54, .018)
		fill("rect", preset.accent, .09, .61, .28, .018)
	}
	copy(preset.title, 5600, true, .08, .18, .84, .25)
	copy(preset.subtitle, 1900, false, .08, .41, .84, .085)
	copy("addons.posterDetails", 1400, false, .08, .9, .84, .068)
	view.Selected = nil
	return v
}

func (s *Shell) newPoster(preset posterTemplate) {
	tab := s.ws.New(kind.PPT)
	tab.Payload = posterSlide(preset)
	tab.Dirty = true
}

func (s *Shell) registerPosterCommands(add func(command.Command)) {
	enabled := func() bool { v := s.activePPT(); return v != nil && v.poster }
	add(command.Command{ID: "poster:png", Label: i18n.T("addons.exportPng"), Enabled: enabled, Run: func(string) {
		s.exportPosterPNG(s.ws.Active(), s.activePPT())
	}})
	add(command.Command{ID: "poster:pdf", Label: i18n.T("shell.filemenu.exportAsPdf"), Enabled: enabled, Run: func(string) {
		s.exportOfficePDF()
	}})
}

func posterRibbonItems(items []ribbon.Item, home bool) []ribbon.Item {
	items = slices.DeleteFunc(slices.Clone(items), func(item ribbon.Item) bool { return item.Action == "p:new" })
	if home {
		items = append(items, ribbon.Sep(), ribbon.B(i18n.T("addons.exportPng"), "image", "poster:png"),
			ribbon.B(i18n.T("shell.filemenu.exportAsPdf"), "page1", "poster:pdf"))
	}
	return items
}

func posterFrame(v *pptDocument) wordPrintFrame {
	w, h := slidepaint.SlideSize(v.p)
	frame := wordPrintFrame{size: geom.Size{W: w, H: h}}
	slidepaint.Paint(&frame.list, v.current(), v.p, 1, slidepaint.Opt{Assets: v.images})
	return frame
}

func (s *Shell) exportPosterPNG(tab *workspace.Doc, v *pptDocument) {
	path, err := s.diagramPath(tab, i18n.T("addons.exportPng"), ".png")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if s.ws.FindPath(path) != nil {
		widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
		return
	}
	if err := atomicfile.Write(context.Background(), path, func(w io.Writer) error { return writeFramePNG(w, posterFrame(v)) }); err != nil {
		widget.Toast(i18n.T("shell.ofd.couldnTExport") + err.Error())
		return
	}
	widget.Toast(i18n.T("addons.exported"))
}

func (s *Shell) drawPosterTemplates(c *ui.Context) {
	if !s.posterTemplatesOpen {
		return
	}
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("addons.poster"), Width: 520, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Row(c, func() {
				for _, preset := range posterTemplates {
					ui.Key(c, preset.key, func() {
						name := i18n.T(preset.key)
						card := ui.Column(c, func() {
							ui.Div(c, layout.Size(144, 178)).Paint(func(l *paint.List, r geom.Rect) {
								frame := posterFrame(posterSlide(preset))
								scale := r.H / frame.size.H
								l.Transform(geom.Translate(r.X+(r.W-frame.size.W*scale)/2, r.Y).Mul(geom.Scale(scale, scale)))
								l.Ops = append(l.Ops, frame.list.Ops...)
								l.Pop()
							}).Bg(p.Panel2).Radius(5)
							label(c, name, 13, p.Ink)
						}, layout.Gap(8), layout.Pad(10), layout.AlignItems(layout.AlignCenter)).
							Bg(p.Panel).Border(1, p.Line).Radius(6)
						if buttonHit(c, card, name, false, p.Hover).Clicked {
							s.newPoster(preset)
							s.posterTemplatesOpen = false
							widget.Changed(c)
						}
					})
				}
			}, layout.Gap(14), layout.Pad(16), layout.Center())
		},
	}, &s.posterTemplatesOpen)
}
