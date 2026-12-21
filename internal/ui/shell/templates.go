package shell

import (
	"context"

	"image/color"
	"os"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/templates"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type templateLibrary struct {
	open       bool
	kind       kind.Kind
	category   string
	queryState *ui.Signal[string]
}

func (d *templateLibrary) querySignal() *ui.Signal[string] {
	return formSignal(&d.queryState)
}

func (s *Shell) openTemplates() {
	s.templates = templateLibrary{open: true, category: i18n.T("home.all")}
}

func (s *Shell) newFromTemplate(tpl templates.Template) error {
	data, err := tpl.Read()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "onepage-office-template-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "template"+tpl.Extension())
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	ctx := context.Background()
	var attach func(*workspace.Doc)
	switch tpl.Kind {
	case kind.DOC:
		d, err := docx.Open(ctx, path)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			tab.Payload = newWordDocumentFor(d)
		}
	case kind.PPT:
		d, err := pptx.Open(ctx, path)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) { tab.Payload = newPPTDocument(d) }
	case kind.XLS:
		d, err := sheet.Open(ctx, path)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) { tab.Payload = newXLSDocument(tab, d) }
	default:
		return i18n.Error("shell.templates.thisTemplateFormatIsnTSupported")
	}
	tab := s.ws.New(tpl.Kind)
	attach(tab)
	if tpl.Category != i18n.T("slides.commands.blank") {
		tab.Title, tab.Dirty = tpl.Name, true
	}
	return nil
}

func (s *Shell) createFromTemplate(tpl templates.Template) {
	if err := s.newFromTemplate(tpl); err != nil {
		widget.Toast(i18n.T("shell.templates.couldnTCreateTheFile") + err.Error())
		return
	}
	s.templates.open = false
}

func (s *Shell) createFromHomeTemplate(k kind.Kind, title string) {
	for _, tpl := range templates.Filter(k, i18n.T("home.all"), title) {
		if tpl.Name == title {
			s.createFromTemplate(tpl)
			return
		}
	}
}

func (s *Shell) drawTemplates(c *ui.Context) {
	state, p := &s.templates, s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("shell.commands.new"), Width: 880, Centered: true, NoFooter: true,
		Body: func(c *ui.Context, _ int) {
			width := min(float32(880), .92*c.Size().W)
			ui.Row(c, func() {
				ui.Column(c, func() {
					ui.Row(c, func() {
						s.symbol(c, "find", 14, p.Ink3)
						ui.Input(c, state.querySignal()).Placeholder(i18n.T("shell.templates.searchTemplates")).A11yLabel(i18n.T("shell.templates.searchTemplates")).Borderless().Bg(p.Panel).
							Layout(layout.H(28), layout.Grow(1), layout.MinW(0)).Changed()
					}, layout.H(30), layout.Middle(), layout.PadVH(0, 7), layout.Gap(4)).Bg(p.Panel).Radius(7).Border(1, p.Line)
					ui.Div(c, layout.H(8), layout.Shrink(0))
					for _, category := range templates.Categories() {
						ui.Key(c, category, func() {
							selected := category == state.category
							button := ui.Row(c, func() {
								t := label(c, category, 13, p.Ink2)
								if selected {
									t.Weight(text.Weight(600)).Color(p.Ink)
								}
							}, layout.H(32), layout.PadVH(0, 10), layout.Middle(), layout.Shrink(0)).Radius(6)
							if selected {
								button.Bg(p.Panel).A11yState(a11y.Selected)
							}
							if buttonHit(c, button, category, false, p.Hover).Clicked {
								state.category = category
								widget.Changed(c)
							}
						})
					}
				}, layout.W(159), layout.PadVH(10, 8), layout.Shrink(0)).Bg(p.Panel2)
				ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
				ui.Column(c, func() {
					ui.Row(c, func() {
						for _, k := range []kind.Kind{kind.Home, kind.DOC, kind.XLS, kind.PPT} {
							ui.Key(c, k, func() { s.drawTemplateFilter(c, k) })
						}
						ui.Div(c, layout.Grow(1))
						label(c, i18n.T("shell.templates.templatesAreStoredOnThisDeviceAndAvailable"), 12, p.Ink3)
					}, layout.H(26), layout.Gap(4), layout.Middle(), layout.Shrink(0))
					ui.Scroll(c, func() {
						found := templates.Filter(state.kind, state.category, state.querySignal().Peek())
						if len(found) == 0 {
							label(c, i18n.T("shell.templates.noTemplatesFound"), 13, p.Ink3)
						}
						for start := 0; start < len(found); start += 4 {
							ui.Row(c, func() {
								for i, tpl := range found[start:min(start+4, len(found))] {
									ui.Key(c, tpl.Name, func() {
										s.drawTemplateCard(c, tpl, start+i, (width-200-42)/4)
									})
								}
							}, layout.Gap(14), layout.Shrink(0), layout.AlignItems(layout.AlignStart))
						}
					}, layout.Grow(1), layout.MinH(0), layout.Gap(14))
				}, layout.Padding(geom.Insets{Top: 16, Left: 20, Right: 20}), layout.Gap(14), layout.Grow(1), layout.MinW(0))
			}, layout.H(min(560, c.Size().H-110)))
		},
	}, &state.open)
}

func (s *Shell) drawTemplateFilter(c *ui.Context, k kind.Kind) {
	p := s.palette()
	name := k.Label()
	if k == kind.Home {
		name = i18n.T("home.all")
	}
	selected := s.templates.kind == k
	ink := p.Ink2
	if selected {
		ink = s.accent()
	}
	button := ui.Row(c, func() { label(c, name, 12, ink) },
		layout.H(26), layout.PadVH(0, 10), layout.Middle()).Radius(13).Border(1, p.Line)
	if selected {
		button.Bg(p.KindSoft(s.ws.Active().Kind)).Border(1, ink).A11yState(a11y.Selected)
	}
	if buttonHit(c, button, name, false, p.Hover).Clicked {
		s.templates.kind = k
		widget.Changed(c)
	}
}

func (s *Shell) drawTemplateCard(c *ui.Context, tpl templates.Template, index int, width float32) {
	p := s.palette()
	height := width * 4 / 3
	if tpl.Kind == kind.PPT {
		height = width * 10 / 16
	}
	var picture *ui.Box
	card := ui.Column(c, func() {
		picture = ui.Row(c, func() {
			if tpl.Category == i18n.T("slides.commands.blank") {
				label(c, "＋", 28, p.Ink4)
			}
		}, layout.Size(width, height), layout.Center(), layout.Middle()).Bg(white).Border(1, p.Line).Radius(6).Clip()
		if tpl.Category != i18n.T("slides.commands.blank") {
			picture.Paint(func(l *paint.List, r geom.Rect) { paintTemplate(l, r, tpl.Kind, index) })
		}
		label(c, tpl.Name, 12.5, p.Ink).Weight(text.Weight(500))
		label(c, tpl.Kind.Label()+" · "+tpl.Category, 12, p.Ink3)
	}, layout.W(width), layout.Gap(6), layout.Shrink(0))
	hit := buttonHit(c, card, tpl.Name, false, p.Panel)
	if hit.Hovered() {
		picture.Border(1, s.accent())
	}
	if hit.Clicked {
		s.createFromTemplate(tpl)
		widget.Changed(c)
	}
}

func paintTemplate(l *paint.List, r geom.Rect, k kind.Kind, index int) {
	block := func(x, y, w, h float32, c color.NRGBA) {
		l.Fill(geom.R(r.X+x*r.W, r.Y+y*r.H, w*r.W, h*r.H), geom.Rad(2), c)
	}
	accent := wordColor("2B6CF0", white)
	gray := wordColor("E5E7EB", white)
	switch k {
	case kind.DOC:
		title := accent
		if index%3 == 0 {
			title = wordColor("1F2328", white)
		}
		block(.28, .12, .44, 6/r.H, title)
		for i, y := range []float32{.24, .31, .36, .41, .46, .53, .58, .63, .68, .75, .80} {
			width, ink := float32(.76), gray
			if i%4 == 3 {
				width = .48
			}
			if i == 4 || i == 8 {
				ink, width = wordColor("95B5F8", white), .33
			}
			block(.12, y, width, 4/r.H, ink)
		}
	case kind.XLS:
		block(.08, .10, .84, .80, gray)
		for i := range 40 {
			ink := white
			if i < 4 {
				ink = wordColor("1F9D55", white)
			} else if i%8 < 4 && index%2 == 1 {
				ink = wordColor("E9F7EF", white)
			}
			block(.09+float32(i%4)*.206, .11+float32(i/4)*.073, .198, .068, ink)
		}
	case kind.PPT:
		ink, bg := wordColor("E8590C", white), wordColor("FFF1E8", white)
		if index%2 == 1 {
			ink, bg = white, wordColor("EE7B3E", white)
		}
		block(0, 0, 1, 1, bg)
		block(.12, .36, .58, .10, ink)
		block(.12, .52, .38, .05, ink)
	}
}
