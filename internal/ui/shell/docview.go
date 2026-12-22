package shell

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type wordViewMode uint8

const (
	wordPage wordViewMode = iota
	wordOutline
	wordReading
	wordWeb
)

type wordPageSettings struct {
	open           bool
	tab            int
	orientation    string
	width, height  string
	margins        [4]string
	header, footer string
	form           *ui.Signal[wordPageSettingsFormValues]
}

type wordPageSettingsFormValues struct {
	paper     string
	firstPage bool
}

func (d *wordPageSettings) paperSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *wordPageSettingsFormValues) *string { return &v.paper })
}

func (d *wordPageSettings) firstPageSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *wordPageSettingsFormValues) *bool { return &v.firstPage })
}

var wordViewCommands = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"d:view:page": i18n.T("ribbon.toolbar.printLayout"), "d:view:outline": i18n.T("ribbon.toolbar.outline"), "d:view:read": i18n.T("ribbon.toolbar.readMode"), "d:view:web": i18n.T("ribbon.toolbar.webLayout"),
		"d:pagesetup": i18n.T("word.view.pageSetup"),
	}
})

func (s *Shell) registerWordViews(add func(command.Command)) {
	add(command.Command{ID: "d:zoom", Label: i18n.T("ribbon.toolbar.zoom"), Enabled: s.wordReady, Run: func(string) { s.activeDocument().zoomOpen = true }})
	add(command.Command{ID: "d:one-page", Label: i18n.T("ribbon.toolbar.onePage"), Enabled: s.wordReady, Run: func(string) {
		v := s.activeDocument()
		s.setWordView(v, wordPage)
		v.wordViewFlags.twoPages = false
		v.jump, v.jumpPage = true, v.page
		s.ws.SetZoom(s.ws.Active().ID, 100)
	}})
	for _, key := range sortedWordKeys(wordViewCommands()) {
		add(command.Command{ID: key, Label: wordViewCommands()[key], Enabled: s.wordReady, Checked: func() bool {
			v := s.activeDocument()
			return v != nil && key != "d:pagesetup" && v.mode == wordViewFor(key)
		}, Run: func(string) {
			if v := s.activeDocument(); v != nil && v.editor != nil {
				if key == "d:pagesetup" {
					s.openWordPageSettings(v, 0)
				} else {
					s.setWordView(v, wordViewFor(key))
				}
			}
		}})
	}
}

func wordViewFor(key string) wordViewMode {
	switch key {
	case "d:view:outline":
		return wordOutline
	case "d:view:read":
		return wordReading
	case "d:view:web":
		return wordWeb
	default:
		return wordPage
	}
}

func (s *Shell) setWordView(v *wordDocument, mode wordViewMode) {
	if v.mode == mode {
		return
	}
	v.mode = mode
	s.changed()
	v.scrollY, v.scrollX = 0, 0
	v.jump = false
	if mode != wordWeb {
		v.editor.SetWebWidth(0)
	}
}

func (s *Shell) drawWordReading(c *ui.Context, v *wordDocument) {
	p := s.palette()
	bg := color.NRGBA{R: 244, G: 239, B: 227, A: 255}
	ui.StackBox(c, func() {
		ui.Scroll(c, func() {
			for start := 0; start < len(v.editor.Layout.Pages); start += 2 {
				ui.Key(c, start, func() {
					ui.Row(c, func() {
						for i := start; i < min(start+2, len(v.editor.Layout.Pages)); i++ {
							page := v.editor.Layout.Pages[i]
							width := min(560, c.Size().W*.44)
							scale := width / float32(page.Size.W)
							box := ui.StackBox(c, func() {
								if c.A11yEnabled() {
									drawAccessibleWordBoxes(c, page.Header, scale)
									drawAccessibleWordBoxes(c, page.Body, scale)
									drawAccessibleWordBoxes(c, page.Footnotes, scale)
									drawAccessibleWordBoxes(c, page.Footer, scale)
								}
							}, uilayout.Size(width, float32(page.Size.H)*scale), uilayout.Shrink(0)).Bg(p.Paper).Shadow(paperShadow())
							box.Paint(func(l *paint.List, r geom.Rect) {
								painter := wordPainter{list: l, view: v, ink: p.PaperInk, scale: scale, printing: true}
								painter.boxes(page.Header, r.X, r.Y)
								painter.boxes(page.Body, r.X, r.Y)
								painter.boxes(page.Footnotes, r.X, r.Y)
								painter.boxes(page.Footer, r.X, r.Y)
							})
						}
					}, uilayout.Gap(28), uilayout.Center(), uilayout.Shrink(0))
				})
			}
		}, uilayout.Fill(), uilayout.Padding(geom.Insets{Top: 34, Bottom: 52, Left: 16, Right: 16}), uilayout.Gap(28)).Bg(bg)
		ui.Row(c, func() {
			if ui.Button(c, i18n.T("word.view.readModeEscToExit")).Text().Clicked() {
				s.setWordView(v, wordPage)
				widget.Changed(c)
			}
		}, uilayout.Abs(uilayout.Unset, uilayout.Unset, 14, 12)).Bg(bg).Radius(6)
	}, uilayout.Fill())
}

func (s *Shell) drawWordOutlineMode(c *ui.Context, v *wordDocument) {
	p := s.palette()
	e := v.editor
	if v.folded == nil {
		v.folded = map[string]bool{}
	}
	minimal := func(h layout.Heading) string { return fmt.Sprint(h.Path) }
	ui.Column(c, func() {
		ui.Row(c, func() {
			for _, action := range []struct {
				title string
				delta int
			}{{i18n.T("word.view.promote"), -1}, {i18n.T("word.view.demote"), 1}} {
				if ui.Button(c, action.title).Size(ui.Small).Clicked() {
					level := 1
					found := false
					for _, h := range e.Layout.Headings {
						if slices.Equal(h.Path, e.Selection.Focus.Path) {
							level = h.Level
							found = true
							break
						}
					}
					if !found && len(e.Layout.Headings) > 0 {
						h := e.Layout.Headings[0]
						e.SetCaret(docview.Pos{Path: h.Path}, false)
						level = h.Level
					}
					e.ApplyStyle("Heading" + strconv.Itoa(min(9, max(1, level+action.delta))))
					s.wordChanged(v)
					widget.Changed(c)
				}
			}
			if ui.Button(c, i18n.T("word.view.expandAll")).Size(ui.Small).Clicked() {
				clear(v.folded)
				widget.Changed(c)
			}
			if ui.Button(c, i18n.T("word.view.collapseAll")).Size(ui.Small).Clicked() {
				for _, h := range e.Layout.Headings {
					v.folded[minimal(h)] = true
				}
				widget.Changed(c)
			}
		}, uilayout.Pad(8), uilayout.Gap(6), uilayout.Self(uilayout.AlignCenter)).Bg(p.Panel).Radius(6)
		ui.Scroll(c, func() {
			if len(e.Document.Body) > 0 {
				if title, ok := e.Document.Body[0].(*docx.Paragraph); ok && title.Props.StyleID == "Title" {
					ui.Row(c, func() { label(c, title.Text(), 22, p.PaperInk).FontFamily(docEastAsiaFonts).Strong() }, uilayout.Center(), uilayout.PadVH(8, 0))
				}
			}
			hiddenUnder := 0
			for _, h := range e.Layout.Headings {
				if hiddenUnder != 0 && h.Level > hiddenUnder {
					continue
				}
				hiddenUnder = 0
				key := minimal(h)
				if v.folded[key] {
					hiddenUnder = h.Level
				}
				ui.Key(c, key, func() {
					ui.Row(c, func() {
						fold := "⊖"
						if v.folded[key] {
							fold = "⊕"
						}
						if ui.Button(c, fold).Text().A11yLabel(i18n.T("word.view.collapseOrExpand") + h.Text).Clicked() {
							v.folded[key] = !v.folded[key]
							widget.Changed(c)
						}
						box := ui.Row(c, func() { label(c, h.Text, 17, p.PaperInk).FontFamily(docEastAsiaFonts).Strong() }, uilayout.Grow(1), uilayout.Middle())
						if buttonHit(c, box, h.Text, false, p.Hover).Clicked {
							e.SetCaret(docview.Pos{Path: h.Path}, false)
							widget.Changed(c)
						}
					}, uilayout.Gap(10), uilayout.PadSE(0, float32(20*h.Level), 8), uilayout.Middle(), uilayout.H(34))
				})
			}
		}, uilayout.Grow(1), uilayout.W(min(640, c.Size().W*.62)), uilayout.Self(uilayout.AlignCenter), uilayout.Pad(20))
	}, uilayout.Grow(1), uilayout.MinH(0), uilayout.Pad(12)).Bg(p.Desk)
}

var wordPapers = i18n.ByLocale(func() []struct {
	name string
	w, h float64
} {
	return []struct {
		name string
		w, h float64
	}{
		{"A4", 21, 29.7}, {"A3", 29.7, 42}, {"A5", 14.8, 21}, {"B5", 17.6, 25}, {i18n.T("word.view.16K"), 18.4, 26}, {"Letter", 21.59, 27.94},
	}
})

const twipsPerCM = 1440.0 / 2.54

func wordCentimeters(twips int) string {
	return strconv.FormatFloat(float64(twips)/twipsPerCM, 'f', 2, 64)
}

func wordTwips(cm string) int { return int(math.Round(twipsPerCM * parseWordNumber(cm))) }

func (s *Shell) changeWordPage(v *wordDocument, apply func(*docx.Section)) {
	v.editor.EditSections(func(sections []docx.Section) []docx.Section {
		sec := &sections[v.editor.SectionIndex()]
		apply(sec)
		if (sec.Landscape && sec.PageWTwips < sec.PageHTwips) ||
			(!sec.Landscape && sec.PageWTwips > sec.PageHTwips) {
			sec.PageWTwips, sec.PageHTwips = sec.PageHTwips, sec.PageWTwips
		}
		return sections
	})
	s.wordChanged(v)
}

func (s *Shell) openWordPageSettings(v *wordDocument, tab int) {
	sec := v.editor.Document.Sections[v.editor.SectionIndex()]
	out := wordPageSettings{open: true, tab: tab, orientation: i18n.T("word.view.portrait"), width: wordCentimeters(sec.PageWTwips), height: wordCentimeters(sec.PageHTwips), header: wordCentimeters(sec.HeaderTwips), footer: wordCentimeters(sec.FooterTwips), form: ui.NewSignal(wordPageSettingsFormValues{paper: i18n.T("word.view.customSize"), firstPage: sec.TitlePg})}
	if sec.Landscape {
		out.orientation = i18n.T("word.view.landscape")
	}
	for i, n := range sec.Margins {
		out.margins[i] = wordCentimeters(n)
	}
	for _, paper := range wordPapers() {
		if math.Abs(float64(sec.PageWTwips)/twipsPerCM-paper.w) < .05 && math.Abs(float64(sec.PageHTwips)/twipsPerCM-paper.h) < .05 {
			out.paperSignal().Set(paper.name)
			break
		}
	}
	v.pageSetup = out
}

func (s *Shell) drawWordPageSettings(c *ui.Context, v *wordDocument) {
	p := &v.pageSetup
	if !p.open {
		return
	}
	widget.DialogWithTab(c, &widget.DialogSpec{Title: i18n.T("word.view.pageSetup2"), Width: 520, Centered: true, Tabs: []string{i18n.T("ribbon.toolbar.margins"), i18n.T("word.view.paper"), i18n.T("ribbon.toolbar.layout")},
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				switch tab {
				case 1:
					var papers []string
					for _, paper := range wordPapers() {
						papers = append(papers, paper.name)
					}
					papers = append(papers, i18n.T("word.view.customSize"))
					wordField(c, i18n.T("ribbon.toolbar.size2"), func() {
						if ui.Select(c, p.paperSignal(), wordOptions(papers, nil)).A11yLabel(i18n.T("ribbon.toolbar.size2")).Layout(uilayout.Stretch()).Changed() {
							for _, paper := range wordPapers() {
								if paper.name == p.paperSignal().Peek() {
									p.width, p.height = fmt.Sprint(paper.w), fmt.Sprint(paper.h)
									break
								}
							}
						}
					})
					ui.Row(c, func() {
						wordTextValue(c, i18n.T("word.view.widthCm"), func() string { return p.width }, func(next string) { p.width = next })
						wordTextValue(c, i18n.T("word.view.heightCm"), func() string { return p.height }, func(next string) { p.height = next })
					}, uilayout.Gap(12))
				case 2:
					ui.Checkbox(c, i18n.T("word.insert.differentFirstPage"), p.firstPageSignal()).Changed()
					ui.Row(c, func() {
						wordTextValue(c, i18n.T("word.view.headerFromEdge"), func() string { return p.header }, func(next string) { p.header = next })
						wordTextValue(c, i18n.T("word.view.footerFromEdge"), func() string { return p.footer }, func(next string) { p.footer = next })
					}, uilayout.Gap(12))
				default:
					label(c, i18n.T("word.view.marginsCm"), 13, s.palette().Ink2)
					ui.Row(c, func() {
						wordTextValue(c, i18n.T("word.view.top"), func() string { return p.margins[0] }, func(next string) { p.margins[0] = next })
						wordTextValue(c, i18n.T("word.view.bottom"), func() string { return p.margins[2] }, func(next string) { p.margins[2] = next })
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordTextValue(c, i18n.T("word.view.left"), func() string { return p.margins[3] }, func(next string) { p.margins[3] = next })
						wordTextValue(c, i18n.T("word.view.right"), func() string { return p.margins[1] }, func(next string) { p.margins[1] = next })
					}, uilayout.Gap(12))
					wordSelectValue(c, i18n.T("word.view.orientation"), func() string { return p.orientation }, func(next string) { p.orientation = next }, ui.Opts(i18n.T("word.view.portrait"), i18n.T("word.view.landscape")))
				}
			}, uilayout.Pad(16), uilayout.Gap(10))
		}, OnOK: func() bool {
			w, h := wordTwips(p.width), wordTwips(p.height)
			var m [4]int
			for i, n := range p.margins {
				m[i] = max(0, wordTwips(n))
			}
			landscape := p.orientation == i18n.T("word.view.landscape")
			pw, ph := w, h
			if (landscape && pw < ph) || (!landscape && pw > ph) {
				pw, ph = ph, pw
			}
			if pw-m[1]-m[3] < 400 || ph-m[0]-m[2] < 400 || w > 100000 || h > 100000 {
				widget.Toast(i18n.T("word.view.theMarginsMustFitWithinThePaperSize"))
				return false
			}
			s.changeWordPage(v, func(sec *docx.Section) {
				sec.PageWTwips, sec.PageHTwips, sec.Landscape, sec.Margins = w, h, landscape, m
				sec.HeaderTwips, sec.FooterTwips = max(0, wordTwips(p.header)), max(0, wordTwips(p.footer))
				sec.TitlePg = p.firstPageSignal().Peek()
			})
			return true
		},
	}, &p.open, p.tab)
}

func (s *Shell) wordPageMenu(c *ui.Context, bounds geom.Rect, title string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	var items []widget.MenuItem
	add := func(label string, apply func(*docx.Section)) {
		items = append(items, widget.MenuItem{Label: label, Run: func() { s.changeWordPage(v, apply); widget.Changed(c) }})
	}
	tab := 0
	settings := "word.view.customSettings"
	switch title {
	case i18n.T("ribbon.toolbar.watermark"):
		s.wordWatermarkMenu(c, v, bounds)
		return true
	case i18n.T("ribbon.toolbar.background"):
		s.wordBackgroundMenu(c, v, bounds)
		return true
	case i18n.T("ribbon.toolbar.margins"):
		settings = "doc.dropdown.customMargins"
		for _, margin := range []struct {
			label                string
			vertical, horizontal float64
		}{{i18n.T("ribbon.toolbar.normal"), 2.54, 3.18}, {i18n.T("word.view.narrow"), 1.27, 1.27}, {i18n.T("word.view.moderate"), 2.54, 1.91}, {i18n.T("word.view.wide"), 2.54, 5.08}} {
			add(margin.label, func(sec *docx.Section) {
				v, h := int(math.Round(margin.vertical*twipsPerCM)), int(math.Round(margin.horizontal*twipsPerCM))
				sec.Margins = [4]int{v, h, v, h}
			})
		}
	case i18n.T("ribbon.toolbar.orientation"):
		add(i18n.T("word.view.portrait"), func(sec *docx.Section) { sec.Landscape = false })
		add(i18n.T("word.view.landscape"), func(sec *docx.Section) { sec.Landscape = true })
	case i18n.T("ribbon.toolbar.size2"):
		tab = 1
		settings = "doc.dropdown.morePaperSizes"
		for _, paper := range wordPapers() {
			add(paper.name, func(sec *docx.Section) {
				sec.PageWTwips, sec.PageHTwips = int(math.Round(paper.w*twipsPerCM)), int(math.Round(paper.h*twipsPerCM))
			})
		}
	default:
		return false
	}
	items = append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: i18n.T(settings), Run: func() { s.openWordPageSettings(v, tab); widget.Changed(c) }})
	widget.OpenMenu(c, title, items, geom.Pt(bounds.X, bounds.Y+bounds.H+3))
	return true
}

func wordViewTitle(i int) wordViewMode {
	switch i {
	case 1:
		return wordOutline
	case 2:
		return wordReading
	case 3:
		return wordWeb
	default:
		return wordPage
	}
}

func wordDocumentDefaultName(title string) string {
	name := strings.TrimSpace(title)
	if name == "" {
		name = i18n.T("word.view.untitledDocument")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".docx") {
		name += ".docx"
	}
	return name
}
