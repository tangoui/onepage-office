package shell

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

var pptActions = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"new": i18n.T("ribbon.toolbar.newSlide"), "reset": i18n.T("ribbon.toolbar.reset"), "ins:text": i18n.T("ribbon.toolbar.textBox"), "ins:table": i18n.T("ribbon.toolbar.table"), "ins:img": i18n.T("ribbon.toolbar.pictures"), "ins:art": i18n.T("ribbon.toolbar.wordart"),
		"ins:shape": i18n.T("ribbon.toolbar.shapes"), "ins:chart": i18n.T("ribbon.toolbar.chart"), "b": i18n.T("ribbon.toolbar.bold"), "i": i18n.T("ribbon.toolbar.italic"), "u": i18n.T("ribbon.toolbar.underline"), "s": i18n.T("ribbon.toolbar.strikethrough"), "font": i18n.T("ribbon.toolbar.font"), "size": i18n.T("ribbon.toolbar.fontSize"),
		"grow": i18n.T("ribbon.toolbar.increaseFontSize"), "shrink": i18n.T("ribbon.toolbar.decreaseFontSize"), "color": i18n.T("ribbon.toolbar.fontColor"), "fill": i18n.T("ribbon.toolbar.shapeFill"), "line": i18n.T("ribbon.toolbar.shapeOutline"),
		"list": i18n.T("ribbon.toolbar.bullets"), "olist": i18n.T("ribbon.toolbar.numbering"), "indent": i18n.T("ribbon.toolbar.increaseIndent"), "outdent": i18n.T("ribbon.toolbar.decreaseIndent"),
		"al:left": i18n.T("ribbon.toolbar.alignLeft"), "al:center": i18n.T("ribbon.toolbar.center"), "al:right": i18n.T("ribbon.toolbar.alignRight"), "al:justify": i18n.T("ribbon.toolbar.justify"),
		"z:1": i18n.T("ribbon.toolbar.bringForward"), "z:-1": i18n.T("ribbon.toolbar.sendBackward"), "z:top": i18n.T("ribbon.toolbar.bringToFront"), "z:bottom": i18n.T("ribbon.toolbar.sendToBack"), "dup": i18n.T("ribbon.toolbar.copy"), "del": i18n.T("ribbon.toolbar.delete"),
		"size2": i18n.T("ribbon.toolbar.sizeAndPosition"), "theme": i18n.T("pdf.right.theme"), "hide": i18n.T("ribbon.toolbar.hideSlide"), "view:normal": i18n.T("ribbon.toolbar.normal"), "view:sorter": i18n.T("ribbon.toolbar.slideSorter"), "view:read": i18n.T("ribbon.toolbar.readingView"), "view:notes": i18n.T("slides.commands.notesPage"),
		"clear": i18n.T("ribbon.toolbar.clearFormatting"), "group": i18n.T("slides.anim.group"), "ungroup": i18n.T("slides.commands.ungroup"), "date": i18n.T("ribbon.toolbar.date"), "style": i18n.T("slides.commands.quickStyles"),
	}
})

func (s *Shell) registerPPTCommands(add func(command.Command)) {
	s.registerPPTScreenCapture(add)
	s.registerPPTRibbonCommands(add)
	s.registerPPTPaperMasters(add)
	s.registerPPTWindows(add)
	add(command.Command{ID: "p:view:master", Label: i18n.T("m6d.slideMaster"),
		Enabled: func() bool { v := s.activePPT(); return v != nil && len(v.p.Masters) > 0 },
		Run:     func(string) { s.activePPT().openMaster() },
		Checked: func() bool { v := s.activePPT(); return v != nil && v.viewMode == pptMasterMode }})
	s.registerPPTContext(add)
	s.registerPPTReview(add)
	s.registerPPTAnimation(add)
	s.registerPosterCommands(add)
	for id, label := range pptActions() {
		add(command.Command{ID: "p:" + id, Label: label, Enabled: func() bool {
			v := s.activePPT()
			return v != nil && (!v.poster || id != "new")
		},
			Run: func(arg string) { s.pptCommand(id, arg) }, Checked: func() bool { return s.pptChecked(id) }})
	}
	for _, name := range []string{i18n.T("ribbon.toolbar.brandBlue"), i18n.T("ribbon.toolbar.minimalWhite"), i18n.T("ribbon.toolbar.midnight"), i18n.T("ribbon.toolbar.warmOrange")} {
		add(command.Command{ID: "p:theme:" + name, Label: name, Enabled: func() bool { return s.activePPT() != nil }, Run: func(string) { s.pptCommand("theme", name) }})
	}
	for _, item := range []struct{ id, label string }{{"pgrid", i18n.T("ribbon.toolbar.gridlines")}, {"pguide", i18n.T("ribbon.toolbar.smartGuides")}, {"ploop", i18n.T("ribbon.toolbar.loopSlideShow")}} {
		add(command.Command{ID: "flag:" + item.id, Label: item.label, Enabled: func() bool { return s.activePPT() != nil },
			Run: func(string) { v := s.activePPT(); v.flags[item.id] = !v.flags[item.id] }, Checked: func() bool {
				v := s.activePPT()
				return v != nil && v.flags[item.id]
			}})
	}
}

func (s *Shell) pptChecked(action string) bool {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return false
	}
	switch action {
	case "hide":
		return v.current().Hidden
	case "view:normal":
		return v.viewMode == 0
	case "view:sorter":
		return v.viewMode == 1
	case "view:read":
		return v.viewMode == 2
	case "view:notes":
		return v.viewMode == 3
	}
	if len(v.view().Selected) == 0 {
		return false
	}
	shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	if !ok || shape.Text == nil || len(shape.Text.Paras) == 0 {
		return false
	}
	para := shape.Text.Paras[0]
	if value, yes := strings.CutPrefix(action, "al:"); yes {
		return para.Align == map[string]string{"left": "l", "center": "ctr", "right": "r", "justify": "just"}[value] || value == "left" && para.Align == ""
	}
	if len(para.Runs) == 0 {
		return false
	}
	run := para.Runs[0]
	switch action {
	case "b":
		return run.Bold
	case "i":
		return run.Italic
	case "u":
		return run.Underline == "sng"
	}
	return false
}

func (s *Shell) pptCommand(action, arg string) {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return
	}
	tab := s.ws.Active()
	did := false
	o := v.view()
	switch action {
	case "new":
		did = v.addSlide(nil)
	case "reset":
		did = v.applyLayout(v.current().Layout)
	case "ins:text":
		did = v.insertText("", false)
	case "ins:art":
		did = v.insertText(i18n.T("ribbon.toolbar.wordart"), true)
	case "ins:table":
		did = v.insertTable(3, 4)
	case "ins:shape":
		did = v.insertShape("rect")
	case "ins:chart":
		if err := v.insertChart(); err != nil {
			widget.Toast(err.Error())
		} else {
			did = true
		}
	case "ins:img":
		if s.pdf.pickImage != nil {
			data, err := s.pdf.pickImage()
			if err != nil {
				s.pdfDialogError(err)
			} else if !v.insertImage(data) {
				widget.Toast(i18n.T("word.insert.couldnTReadThePicture"))
			} else {
				did = true
			}
		}
	case "theme":
		did = v.switchTheme(arg)
	case "group":
		did = o.Group()
	case "ungroup":
		did = o.Ungroup()
	case "dup":
		did = o.Paste(o.Copy(), true)
	case "del":
		did = o.Delete()
	case "size2":
		v.openPPTSize(false)
	case "view:normal":
		v.viewMode = 0
	case "view:sorter":
		v.viewMode = 1
	case "view:read":
		v.viewMode = 2
	case "view:notes":
		v.viewMode = 3
	case "date":
		did = v.insertText(time.Now().Format(i18n.T("slides.commands.january22006")), false)
	case "hide":
		o.Checkpoint()
		v.current().Hidden = !v.current().Hidden
		v.current().Touch()
		did = true
	default:
		if action, value, ok := strings.Cut(action, ":"); ok {
			switch action {
			case "z":
				did = o.ZOrder(map[string]string{"1": "forward", "-1": "backward", "top": "top", "bottom": "bottom"}[value])
			case "al":
				did = v.format(action, value)
			}
		} else {
			if arg == "" || action == "color" && arg == "color" {
				arg = map[string]string{"color": "334155", "font": "微软雅黑", "size": "24", "fill": "theme", "line": "theme"}[action]
			}
			did = v.format(action, arg)
		}
	}
	if did {
		v.changed(tab)
	}
}

func (s *Shell) pptTabs(tab *workspace.Doc) []ribbon.Tab {
	tabs := ribbon.For(kind.PPT)
	if v := s.activePPT(); v != nil {
		tabs = slices.Clone(tabs)
		for i := range tabs {
			if v.poster && (tabs[i].Name == "ribbon.tab.home" || tabs[i].Name == "ribbon.tab.insert") {
				tabs[i].Items = posterRibbonItems(tabs[i].Items, tabs[i].Name == "ribbon.tab.home")
			}
		}
		for _, name := range v.contextTabs() {
			items := ribbon.Contextual(kind.PPT, name)
			switch name {
			case "ribbon.tab.pictureTools":
				items = []ribbon.Item{
					ribbon.B(i18n.T("slides.commands.changePicture"), "image", "p:photo:replace"),
					ribbon.B(i18n.T("ribbon.toolbar.crop"), "crop", "p:photo:crop"),
					ribbon.B(i18n.T("ribbon.toolbar.rotate"), "rotate", "", ribbon.Item{Dropdown: true}),
					ribbon.B(i18n.T("ribbon.toolbar.sizeAndPosition"), "crop", "p:size2"),
					ribbon.B(i18n.T("ribbon.toolbar.delete"), "trash", "p:del"),
				}
			case "ribbon.tab.tableTools":
				items = []ribbon.Item{
					ribbon.B(i18n.T("ribbon.toolbar.shading"), "fill", "", ribbon.Item{Dropdown: true}),
					ribbon.B(i18n.T("ribbon.toolbar.insert"), "table", "", ribbon.Item{Dropdown: true}),
					ribbon.B(i18n.T("ribbon.toolbar.delete"), "trash", "", ribbon.Item{Dropdown: true}),
					ribbon.B(i18n.T("ribbon.toolbar.sizeAndPosition"), "crop", "p:size2"),
				}
			}
			tabs = append(tabs, ribbon.Tab{Name: name, Items: items})
		}
	}
	if !slices.ContainsFunc(tabs, func(it ribbon.Tab) bool { return it.Name == tab.RibbonTab }) {
		tab.RibbonTab = "ribbon.tab.home"
	}
	return tabs
}

func (s *Shell) pptRibbonSelect(it ribbon.Item) string {
	v := s.activePPT()
	if v == nil || v.view() == nil || len(v.view().Selected) == 0 {
		return ""
	}
	shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	if !ok || shape.Text == nil || len(shape.Text.Paras) == 0 || len(shape.Text.Paras[0].Runs) == 0 {
		return ""
	}
	r := shape.Text.Paras[0].Runs[0]
	if it.Label == i18n.T("ribbon.toolbar.font") {
		return r.Font
	}
	if it.Label == i18n.T("ribbon.toolbar.fontSize") && r.SizeHundredthPt > 0 {
		return strconv.Itoa(r.SizeHundredthPt / 100)
	}
	return ""
}

type pptDialogState struct {
	open, deck          bool
	cropOpen, fieldOpen bool
	gallery             string
	params              [5]string
	anchor              geom.Rect
	footerState         *ui.Signal[string]
}

func (d *pptDialogState) footerSignal() *ui.Signal[string] {
	return formSignal(&d.footerState)
}

func (v *pptDocument) openPPTSize(deck bool) {
	v.dialog.deck, v.dialog.open = deck, true
	if deck {
		v.dialog.params[0] = fmt.Sprintf("%.2f", float64(v.p.SlideWEMU)/360000)
		v.dialog.params[1] = fmt.Sprintf("%.2f", float64(v.p.SlideHEMU)/360000)
		return
	}
	if len(v.view().Selected) == 0 {
		v.dialog.open = false
		return
	}
	f := v.view().Frame(v.view().Selected[0])
	v.dialog.params = [5]string{fmt.Sprintf("%.2f", f.W/v.view().Width*100), fmt.Sprintf("%.2f", f.H/v.view().Height*100),
		fmt.Sprintf("%.1f", f.Rotation), fmt.Sprintf("%.2f", f.X/v.view().Width*100), fmt.Sprintf("%.2f", f.Y/v.view().Height*100)}
}

func (s *Shell) drawPPTDialogs(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	if v.dialog.gallery != "" {
		s.drawPPTGallery(c, v, tab)
	}
	s.drawPPTExtraDialogs(c, v, tab)
	s.drawPPTChartEditor(c, v, tab)
	s.drawPPTSmartArtEditor(c, v, tab)
	s.drawPPTReview(c, v, tab)
	s.drawPPTSearch(c, v)
	if !v.dialog.open {
		return
	}
	d := &v.dialog
	names := []string{i18n.T("slides.commands.width"), i18n.T("slides.commands.height"), i18n.T("ribbon.toolbar.rotate"), i18n.T("slides.commands.horizontal"), i18n.T("slides.commands.vertical")}
	title := i18n.T("ribbon.toolbar.sizeAndPosition")
	if d.deck {
		names = []string{i18n.T("word.view.widthCm"), i18n.T("word.view.heightCm")}
		title = i18n.T("slides.commands.customSlideSize")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 400, Body: func(c *ui.Context, _ int) {
		for i, name := range names {
			ui.Row(c, func() {
				label(c, name, 13, s.palette().Ink2).Layout(layout.W(108))
				bindField(c, &d.params[i], func(signal *ui.Signal[string]) *ui.InputW {
					// TODO(signals-field)
					return ui.Input(c, signal).A11yLabel(name).Layout(layout.Grow(1))
				})
			}, layout.H(35), layout.Middle(), layout.Gap(10))
		}
	}, OnOK: func() bool {
		var n [5]float64
		for i := range names {
			value, err := strconv.ParseFloat(strings.TrimSpace(d.params[i]), 64)
			if err != nil {
				return false
			}
			n[i] = value
		}
		if d.deck {
			if !v.resizeSlides(int64(n[0]*360000), int64(n[1]*360000)) {
				return false
			}
		} else {
			o := v.view()
			if len(o.Selected) == 0 || n[0] <= 0 || n[1] <= 0 {
				return false
			}
			o.Checkpoint()
			o.SetFrame(o.Selected[0], slideview.Frame{X: n[3] * o.Width / 100, Y: n[4] * o.Height / 100, W: n[0] * o.Width / 100, H: n[1] * o.Height / 100, Rotation: n[2]})
		}
		v.changed(tab)
		return true
	}}, &d.open)
}

var pptShapeGroups = i18n.ByLocale(func() []struct {
	title         string
	labels, names []string
} {
	return []struct {
		title         string
		labels, names []string
	}{
		{i18n.T("slides.commands.basicShapes"), []string{i18n.T("ribbon.toolbar.rectangle"), i18n.T("word.shape.roundedRectangle"), i18n.T("ribbon.toolbar.oval"), i18n.T("word.shape.triangle"), i18n.T("slides.commands.rightTriangle"), i18n.T("word.shape.diamond"), i18n.T("slides.commands.pentagon"), i18n.T("slides.commands.hexagon"), i18n.T("slides.commands.5PointStar"), i18n.T("slides.commands.heart"), i18n.T("slides.commands.cloud"), i18n.T("slides.commands.frame")},
			[]string{"rect", "roundRect", "ellipse", "triangle", "rtTriangle", "diamond", "pentagon", "hexagon", "star5", "heart", "cloud", "frame"}},
		{i18n.T("slides.commands.linesAndArrows"), []string{i18n.T("pdf.side.line"), i18n.T("ribbon.toolbar.arrow"), i18n.T("slides.commands.rightArrow"), i18n.T("slides.commands.leftRightArrow"), i18n.T("slides.commands.upArrow"), i18n.T("slides.commands.chevron")},
			[]string{"line", "straightConnector1", "rightArrow", "leftRightArrow", "upArrow", "chevron"}},
		{i18n.T("slides.commands.callouts"), []string{i18n.T("slides.commands.speechBubble"), i18n.T("slides.commands.ovalCallout"), i18n.T("slides.commands.brace")}, []string{"wedgeRectCallout", "wedgeEllipseCallout", "bracePair"}},
	}
})

func (s *Shell) drawShapeGrid(c *ui.Context, k kind.Kind, pick func(string)) {
	p := s.palette()
	ui.Column(c, func() {
		for _, group := range pptShapeGroups() {
			label(c, group.title, 11, p.Ink3)
			for start := 0; start < len(group.names); start += 8 {
				ui.Row(c, func() {
					for i := start; i < min(start+8, len(group.names)); i++ {
						name := group.names[i]
						box := ui.Div(c, layout.Size(28, 28)).Radius(5).Paint(func(l *paint.List, r geom.Rect) {
							ops := slidepaint.PresetPath(name, 16, 12, nil)
							path := slidepaint.PresetOutline(ops)
							l.StrokePath(path.Transformed(1, r.X+6, r.Y+8), paint.StrokeStyle{Width: 1.2}, p.Ink2)
							if name == "straightConnector1" {
								l.Line(geom.Pt(r.X+17, r.Y+20), geom.Pt(r.X+22, r.Y+20), 1.2, p.Ink2)
								l.Line(geom.Pt(r.X+22, r.Y+15), geom.Pt(r.X+22, r.Y+20), 1.2, p.Ink2)
							}
						})
						if buttonHit(c, box, group.labels[i], false, p.KindSoft(k)).Clicked {
							pick(name)
						}
					}
				}, layout.Gap(3))
			}
		}
	}, layout.W(248), layout.Gap(3))
}

func (s *Shell) drawPPTGallery(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d := &v.dialog
	p := s.palette()
	mode := d.gallery
	var popup *ui.Box
	close := func() { d.gallery = ""; widget.Changed(c) }
	popup = ui.Overlay(c, ui.OverlayOptions{Place: ui.BottomStart, AnchorRect: d.anchor, Offset: 2}, func() {
		switch mode {
		case i18n.T("ribbon.toolbar.shapes"):
			s.drawShapeGrid(c, kind.PPT, func(name string) {
				if v.insertShape(name) {
					v.changed(tab)
				}
				close()
			})

		case i18n.T("ribbon.toolbar.layout"), i18n.T("ribbon.toolbar.newSlide"):
			for start := 0; start < len(v.p.Layouts); start += 3 {
				ui.Row(c, func() {
					for _, template := range v.p.Layouts[start:min(start+3, len(v.p.Layouts))] {
						title := pptLayoutName(template)
						box := ui.Column(c, func() {
							ui.Div(c, layout.Size(108, 61)).Bg(p.Paper).Border(1, p.Line).Radius(3).Paint(func(l *paint.List, r geom.Rect) {
								for _, s := range template.Shapes {
									if shape, ok := s.(*pptx.SpShape); ok && shape.Placeholder != nil {
										g := slidepaint.ShapeTransform(&pptx.Slide{Layout: template}, v.p, shape)
										l.StrokeDashed(geom.R(r.X+float32(g.OffX)/float32(v.p.SlideWEMU)*r.W, r.Y+float32(g.OffY)/float32(v.p.SlideHEMU)*r.H,
											float32(g.ExtCX)/float32(v.p.SlideWEMU)*r.W, float32(g.ExtCY)/float32(v.p.SlideHEMU)*r.H), geom.Rad(1), 1, p.Line2, []float32{3, 2})
									}
								}
							})
							label(c, title, 12, p.Ink2)
						}, layout.Size(120, 89), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Gap(5)).Radius(6)
						if buttonHit(c, box, title, false, p.Hover).Clicked {
							changed := false
							if mode == i18n.T("ribbon.toolbar.layout") {
								changed = v.applyLayout(template)
							} else {
								changed = v.addSlide(template)
							}
							if changed {
								v.changed(tab)
							}
							close()
						}
					}
				}, layout.Gap(8))
			}
		case i18n.T("ribbon.toolbar.table"):
			if ui.Button(c, i18n.T("word.insert.insertTable")).Small().Clicked() {
				v.insertExtras = pptInsertExtras{mode: "table", rows: "3", cols: "4"}
				close()
			}
			for rows := 1; rows <= 8; rows++ {
				ui.Row(c, func() {
					for cols := 1; cols <= 10; cols++ {
						box := ui.Div(c, layout.Size(20, 20)).Bg(p.Panel).Border(1, p.Line2)
						hit := buttonHit(c, box, fmt.Sprintf(i18n.T("slides.commands.rowsColumns"), rows, cols), false, p.KindSoft(kind.PPT))
						if hit.Clicked {
							if v.insertTable(rows, cols) {
								v.changed(tab)
							}
							close()
						}
					}
				}, layout.Gap(3))
			}
		}
	}, layout.Pad(10), layout.Gap(6)).Bg(p.Panel).Radius(9).Border(1, p.Line).Shadow(paperShadow())
	popup.Interact(0)
	for _, event := range c.PointerEvents() {
		if event.Kind == input.Press && !popup.Rect().Contains(event.Pos) && !d.anchor.Contains(event.Pos) {
			close()
		}
	}
}

func pptLayoutName(l *pptx.Layout) string {
	if l.Name != "" && l.Name != pptx.DefaultLayoutName(l.Kind) {
		return l.Name
	}
	if title := map[string]string{"title": i18n.T("slides.commands.titleSlide"), "obj": i18n.T("slides.commands.titleAndContent"), "twoObj": i18n.T("slides.commands.twoContent"), "titleOnly": i18n.T("slides.commands.titleOnly"), "blank": i18n.T("slides.commands.blank"), "twoTxTwoObj": i18n.T("ribbon.toolbar.compare")}[l.Kind]; title != "" {
		return title
	}
	return i18n.T("m6d.layoutName")
}

func (s *Shell) pptGallerySwatch(l *paint.List, r geom.Rect, name string) {
	style := pptThemes()[name]
	ink := slidepaint.ResolveColor(pptRGB(style.cover), nil, nil)
	if name == i18n.T("ribbon.toolbar.brandBlue") || name == i18n.T("ribbon.toolbar.warmOrange") {
		edge := slidepaint.ResolveColor(pptRGB(style.accent), nil, nil)
		l.LinearStops(r, geom.Rad(3), geom.Pt(r.X, r.Y), geom.Pt(r.X+r.W, r.Y+r.H), paint.Stop{Offset: 0, Color: ink}, paint.Stop{Offset: 1, Color: edge})
	} else {
		l.Fill(r, geom.Rad(3), ink)
		l.Stroke(r, geom.Rad(3), 1, color.NRGBA{R: 221, G: 221, B: 221, A: 255})
	}
}

func (s *Shell) drawPPTExtraDialogs(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d := &v.dialog
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.crop"), Width: 380, Body: func(c *ui.Context, _ int) {
		for i, name := range []string{i18n.T("slides.commands.left"), i18n.T("slides.commands.top"), i18n.T("slides.commands.right"), i18n.T("slides.commands.bottom")} {
			ui.Row(c, func() {
				label(c, name, 13, s.palette().Ink2).Layout(layout.W(100))
				bindField(c, &d.params[i], func(signal *ui.Signal[string]) *ui.InputW {
					// TODO(signals-field)
					return ui.Input(c, signal).A11yLabel(name).Layout(layout.Grow(1))
				})
			}, layout.H(36), layout.Middle())
		}
	}, OnOK: func() bool {
		if !v.applyCrop() {
			return false
		}
		v.changed(tab)
		return true
	}}, &d.cropOpen)
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.headerFooter"), Width: 420, Body: func(c *ui.Context, _ int) {
		label(c, i18n.T("word.insert.footer"), 13, s.palette().Ink2)
		ui.Input(c, d.footerSignal()).A11yLabel(i18n.T("word.insert.footer")).Layout(layout.Grow(1)).Changed()
	}, OnOK: func() bool {
		if d.footerSignal().Peek() == "" {
			return true
		}
		view := v.view()
		view.Checkpoint()
		x := v.fraction(.05, .91, .9, .08)
		view.Add(&pptx.SpShape{Name: i18n.T("word.insert.footer"), Xfrm: x, Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: d.footerSignal().Peek(), SizeHundredthPt: 1000}}}}}})
		v.changed(tab)
		return true
	}}, &d.fieldOpen)
}
