package shell

import (
	"image/color"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawRibbon(c *ui.Context, d *workspace.Doc) {
	s.ribbonKeys.commands = s.ribbonKeys.commands[:0]
	p := s.palette()
	var items []ribbon.Item
	for _, tab := range s.wordTabs(d) {
		if tab.Name == d.RibbonTab {
			items = tab.Items
			break
		}
	}
	if !s.aiEnabled() {
		items = filterAIRibbon(items)
	}
	if extra := s.pluginRibbonItems(d); len(extra) > 0 {
		at := len(items)
		if d.Kind == kind.DOC && d.RibbonTab == "ribbon.tab.home" {
			if optional := slices.IndexFunc(items, func(item ribbon.Item) bool {
				return item.Action == "d:paragraph-menu"
			}); optional >= 0 {
				// Keep installed Word actions visible when the Home tab needs overflow.
				at = optional
			}
		}
		items = slices.Insert(slices.Clone(items), at, extra...)
	}
	if aiItems := s.aiRibbon(d); len(aiItems) > 0 {
		items = append(slices.Clone(items), aiItems...)
	}
	ui.Column(c, func() {
		ui.Div(c, layout.H(1)).Bg(p.Hair)
		ui.Key(c, d.ID+"/"+d.RibbonTab, func() {
			name := i18n.T("ribbonview.moreCommands")
			buttonWidth := min(132, max(50, ribbonLabelWidth(c, name)+8))
			available := c.Size().W - 20
			count := s.ribbonFit(c, d.Kind, items, available)
			if count < len(items) {
				count = s.ribbonFit(c, d.Kind, items, available-buttonWidth-1)
			}
			s.ribbonKeys.commandScroll = 0
			ui.Row(c, func() {
				s.drawRibbonItems(c, d.Kind, items[:count])
				if count < len(items) {
					ui.Key(c, "overflow", func() {
						s.drawRibbonOverflow(c, d.Kind, items[count:], name, buttonWidth)
					})
				}
			}, layout.H(theme.RibbonHeight-2), layout.PadVH(0, 10), layout.Gap(1), layout.Middle(), layout.Shrink(0)).
				Label(i18n.T("ribbonview.ribbon"))
		})
		ui.Div(c, layout.H(1)).Bg(p.Line)
	}, layout.H(theme.RibbonHeight), layout.Shrink(0)).Bg(p.Panel)
}

// 大按钮（高 theme.RibbonBigHeight=72）里图标 26、文字行高 16：图标中线在 22，
// 文字中线在 51，两者整体在功能区里垂直居中。两行小按钮（高 22）按这两条中线摆放。
const (
	ribbonBigIconTop     = 9
	ribbonBigLabelBottom = 13
	ribbonSmallRowTop    = ribbonBigIconTop + 26/2 - 22/2                                                        // 11
	ribbonSmallRowGap    = (theme.RibbonBigHeight - ribbonBigLabelBottom - 16/2) - 22/2 - ribbonSmallRowTop - 22 // 7
)

func (s *Shell) drawRibbonItems(c *ui.Context, k kind.Kind, items []ribbon.Item) {
	if observe := s.frameObserve; observe != nil {
		start := time.Now()
		defer func() { observe("ribbon_items", time.Since(start)) }()
	}
	p := s.palette()
	for i, item := range items {
		ui.Key(c, i, func() {
			switch item.Kind {
			case ribbon.Separator:
				ui.Div(c, layout.Size(1, 58), layout.Margin(geom.VH(0, 8)), layout.Shrink(0)).Bg(p.Line)
			case ribbon.Row:
				ui.Row(c, func() { s.drawRibbonItems(c, k, item.Children) },
					layout.H(24), layout.Gap(2), layout.Middle(), layout.Shrink(0))
			case ribbon.Stack:
				opts := []layout.Option{layout.H(72), layout.Shrink(0), layout.PadVH(1, 0), layout.Between(), layout.NoStretch()}
				if len(item.Children) > 0 && item.Children[0].Kind == ribbon.Row {
					opts = append(opts, layout.Center(), layout.Gap(9))
					if k == kind.XLS && len(item.Children) == 3 {
						opts = append(opts, layout.H(78), layout.Gap(2))
					}
				} else if len(item.Children) == 2 {
					// 两行小按钮：第一行对准大按钮图标的中线，第二行对准大按钮文字的中线（同 WPS）。
					opts = append(opts, layout.JustifyContent(layout.JustifyStart),
						layout.Padding(geom.Insets{Top: ribbonSmallRowTop}), layout.Gap(ribbonSmallRowGap))
				}
				ui.Column(c, func() { s.drawRibbonItems(c, k, item.Children) }, opts...)
			case ribbon.Gallery:
				s.drawGallery(c, k, item)
			default:
				s.drawRibbonButton(c, k, item)
			}
		})
	}
}

func (s *Shell) drawRibbonButton(c *ui.Context, k kind.Kind, it ribbon.Item) {
	if k == kind.PDF && it.ID == "pdf-split" {
		s.drawPDFRibbonSplit(c, it)
		return
	}
	if k == kind.DOC && it.Action == "exec:underline" && s.wordReady() {
		it.Dropdown = true
	}
	s.drawRibbonButtonPart(c, k, it)
}

func (s *Shell) drawRibbonButtonPart(c *ui.Context, k kind.Kind, it ribbon.Item) {
	if observe := s.frameObserve; observe != nil {
		start := time.Now()
		defer func() { observe("ribbon_button", time.Since(start)) }()
	}
	p := s.palette()
	enabled, checked, stage := s.reg.State(it.Action)
	xls := k == kind.XLS && s.activeXLS() != nil && s.activeXLS().book != nil
	if xls {
		enabled, checked, stage = s.xlsRibbonState(it, enabled, checked, stage)
	}
	word := k == kind.DOC && s.wordRibbonEnabled(it)
	ppt := k == kind.PPT && s.activePPT() != nil
	if ppt {
		enabled, stage = s.pptRibbonState(it, enabled, stage)
		if it.Dropdown && s.pptWPSDropdownEnabled(it.Label) {
			enabled, stage = true, ""
		}
	}
	if word {
		enabled, stage = true, ""
	}
	if k == kind.DOC && s.wordReady() {
		switch it.Label {
		case i18n.T("ribbon.toolbar.columns"), i18n.T("ribbon.toolbar.symbol"), i18n.T("ribbon.toolbar.size"), i18n.T("ribbon.toolbar.shading"), i18n.T("ribbon.toolbar.margins"), i18n.T("ribbon.toolbar.orientation"), i18n.T("ribbon.toolbar.size2"),
			i18n.T("ribbon.toolbar.watermark"), i18n.T("ribbon.toolbar.background"), i18n.T("ribbon.toolbar.shapes"):
			if it.Action == "" && it.Dropdown {
				enabled, stage = true, ""
			}
		case i18n.T("ribbon.toolbar.delete"):
			if s.ws.Active().RibbonTab == "ribbon.tab.tableTools" {
				enabled, stage = true, ""
			}
		case i18n.T("slides.parity.arrangeWindows"):
			if it.Action == "d:arrange-windows" {
				enabled, stage = true, ""
			}
		case i18n.T("ribbon.toolbar.chart"):
			stage = "M5"
		}
	}
	if stage == "" && it.Action == "" && !((xls || ppt) && enabled) {
		stage = stageForKind(k)
		if k == kind.PDF && (it.Label == i18n.T("ribbon.toolbar.encrypt") || it.Label == i18n.T("ribbon.toolbar.watermark") || it.Label == i18n.T("ribbon.toolbar.background") || it.Label == i18n.T("ribbon.toolbar.moreConversions")) {
			stage = "M5"
		}
	}
	if k == kind.DOC && enabled && it.Action == "" {
		stage = ""
	}
	if k == kind.PDF && it.Action == "" && it.Dropdown {
		switch it.Label {
		case i18n.T("ribbon.toolbar.encrypt"):
			enabled, stage = s.activePDF() != nil, ""
		case i18n.T("ribbon.toolbar.watermark"), i18n.T("ribbon.toolbar.background"), i18n.T("ribbon.toolbar.moreConversions"), i18n.T("ribbon.toolbar.shapes"):
			enabled, stage = s.pdfEditable(), ""
		}
	}
	allowInactiveDropdown := it.Dropdown && !xls
	if ppt && s.ws.Active().RibbonTab == "ribbon.tab.animations" {
		switch it.Label {
		case i18n.T("slides.anim.home"), i18n.T("slides.ribbon.duration"), i18n.T("slides.ribbon.animationDelay"), i18n.T("slides.parity.textAnimation"):
			enabled = s.activePPT().selectedAnimation(it.Label == i18n.T("slides.parity.textAnimation")) >= 0
			allowInactiveDropdown = false
			stage = ""
		}
	}
	if it.Pressed == "always" {
		checked = true
	}
	ink := p.Ink2
	if checked {
		ink = s.accent()
	}
	if it.IconColor != "" {
		ink = s.ribbonIconColor(it.IconColor, ink)
	}
	labelInk, arrowInk, borderInk := p.Ink, p.Ink3, p.Line
	if xls && !enabled {
		ink = xlsTint(p.Panel, ink, .45)
		labelInk = xlsTint(p.Panel, labelInk, .45)
		arrowInk = xlsTint(p.Panel, arrowInk, .45)
		borderInk = xlsTint(p.Panel, borderInk, .45)
	}
	var box *ui.Box
	switch it.Kind {
	case ribbon.Big:
		w, padding := s.ribbonBigWidth(c, it)
		title := fitLabel(c, it.Label, w-padding, 12)
		box = ui.Column(c, func() {
			s.symbol(c, it.Icon, 26, ink)
			ui.Div(c, layout.Grow(1))
			ui.Row(c, func() {
				label(c, title, 12, labelInk).LineHeight(16)
				if it.Dropdown {
					chevron(c, arrowInk)
				}
			}, layout.Middle(), layout.Gap(2))
		}, layout.Size(w, theme.RibbonBigHeight), layout.Padding(geom.Insets{Top: ribbonBigIconTop, Left: 7, Right: 7, Bottom: ribbonBigLabelBottom}),
			layout.AlignItems(layout.AlignCenter), layout.Shrink(0))
	case ribbon.Small:
		w, available := s.ribbonSmallWidth(c, it)
		box = ui.Row(c, func() {
			s.symbol(c, it.Icon, 16, ink)
			label(c, fitLabel(c, it.Label, available, 12), 12, labelInk)
			if it.Dropdown {
				chevron(c, arrowInk)
			}
		}, layout.Size(w, 22), layout.PadSE(0, 5, 7), layout.Gap(6), layout.Middle(), layout.Shrink(0))
	case ribbon.Tiny:
		if it.Dropdown {
			ui.Row(c, func() {
				split := it
				split.Dropdown = false
				s.drawRibbonButtonPart(c, k, split)
				arrow := ui.Row(c, func() { chevron(c, arrowInk) }, layout.Size(12, 24), layout.Center(), layout.Middle())
				hit := xlsRibbonHit(c, arrow, i18n.T("ribbon.label.options", "label", it.Label), xls && !enabled, p.Hover, xls)
				s.controlTip(c, arrow, hit, it.Label, "", stage)
				if s.ribbonKeyControl(c, arrow, hit, !xls || enabled, false) {
					if k == kind.DOC && enabled && s.wordParityMenu(c, arrow.Rect(), it) {
						return
					}
					s.openRibbonDropdown(c, arrow.Rect(), it.Label, stage)
				}
			}, layout.H(24), layout.Shrink(0)).Radius(5)
			return
		}
		box = ui.Row(c, func() { s.symbol(c, it.Icon, 16, ink) },
			layout.Size(24, 24), layout.Center(), layout.Middle(), layout.Shrink(0))
	case ribbon.Launcher:
		box = ui.Row(c, func() {
			ui.Div(c, layout.Size(9, 9)).Paint(func(l *paint.List, r geom.Rect) {
				l.Line(geom.Pt(r.X+2, r.Y+2), geom.Pt(r.X+7, r.Y+7), 1.1, ink)
				l.Line(geom.Pt(r.X+3, r.Y+7), geom.Pt(r.X+7, r.Y+7), 1.1, ink)
				l.Line(geom.Pt(r.X+7, r.Y+3), geom.Pt(r.X+7, r.Y+7), 1.1, ink)
			})
		}, layout.Size(12, 16), layout.Self(layout.AlignEnd), layout.Center(), layout.Middle(), layout.Shrink(0))
	case ribbon.Select:
		box = ui.Row(c, func() {
			value := selectValue(it)
			if xls {
				value = s.activeXLS().ribbonValue(it, value)
			}
			if word {
				font := s.activeDocument().editor.CurrentFont()
				if it.ID == "d-size" {
					value = wordSizeDisplay(font.SizeHalfPt)
				} else {
					value = wordFontDisplay(font)
				}
			}
			if k == kind.PPT {
				if current := s.pptRibbonSelect(it); current != "" {
					value = current
				}
			}
			label(c, value, 12, labelInk).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
			chevron(c, arrowInk)
		}, layout.Size(float32(it.Width), 24), layout.PadSE(0, 7, 5), layout.Middle(), layout.Shrink(0),
			layout.Margin(geom.Insets{Right: 3})).Border(1, borderInk)
	}
	if box == nil {
		return
	}
	box.Radius(5)
	if checked {
		box.Bg(p.KindSoft(k))
	}
	hit := xlsRibbonHit(c, box, it.Label, !enabled && !allowInactiveDropdown, p.Hover, xls)
	if allowInactiveDropdown && !enabled {
		box.Opacity(.45)
	}
	if xls && !enabled && (it.Label == i18n.T("sheet.parity.dataQuery") || it.Label == i18n.T("sheet.parity.refreshAll")) {
		if hit.Hovered() && !widget.MenuOpen(c) {
			key := "sheet.parity.noQueries"
			if it.Label == i18n.T("sheet.parity.dataQuery") {
				key = "sheet.parity.noWorkbookQuery"
			}
			widget.TipAt(c, box.Rect(), it.Label, "", i18n.T(key))
		}
	} else {
		s.controlTip(c, box, hit, it.Label, "", stage)
	}
	s.ribbonKeys.nextBox = it.Kind == ribbon.Select
	if s.ribbonKeyControl(c, box, hit, enabled || allowInactiveDropdown, false) {
		if it.Action == "ai:more" {
			s.openAIOverflow(c, box.Rect())
			return
		}
		if k == kind.DOC && enabled && s.wordParityMenu(c, box.Rect(), it) {
			return
		}
		if word && s.handleWordButton(c, it, hit, box.Rect()) {
			return
		}
		if word && it.Kind == ribbon.Select && s.openWordDropdown(c, box.Rect(), it.Label) {
			return
		}
		if k == kind.PPT && s.pptRibbonClick(c, box.Rect(), it) {
			return
		}
		if it.Dropdown || xls && it.Kind == ribbon.Select {
			s.openRibbonDropdown(c, box.Rect(), it.Label, stage)
		} else if xls && it.Action == "" {
			s.runXLSRibbon(c, it.Label)
		} else if enabled {
			s.run(c, it.Action)
		}
	}
}

func (s *Shell) openRibbonDropdown(c *ui.Context, r geom.Rect, title, stage string) {
	if title == i18n.T("ribbon.toolbar.encrypt") && s.activePDF() != nil {
		widget.OpenMenu(c, title, s.pdfProtectionMenu(), geom.Pt(r.X, r.Bottom()+3))
		return
	}
	if s.openPPTDropdown(c, r, title) {
		return
	}
	if x := s.activeXLS(); x != nil && x.book != nil {
		if title == i18n.T("ribbon.toolbar.shapes") {
			x.shapeInsert = xlsShapeInsert{open: !x.shapeInsert.open, anchor: r}
			widget.Changed(c)
			return
		}
		if items := s.xlsMenu(c, x, title); len(items) != 0 {
			widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
			return
		}
	}
	if s.openWordDropdown(c, r, title) || s.wordObjectMenu(c, r, title) || s.wordReviewMenu(c, r, title) || s.wordPageMenu(c, r, title) {
		return
	}
	if s.openPDFParityReadingMenu(c, r, title) || s.openPDFAnnotationManagement(c, r, title) {
		return
	}
	if s.pdfEditable() && (s.openPDFContentDropdown(c, r, title) || s.openPDFRedactionMenu(c, r, title) || s.openPDFAdvancedMenu(c, r, title) || s.openPDFAppearanceMenu(c, r, title) || s.openPDFConversionMenu(c, r, title)) {
		return
	}
	if v := s.activePDF(); v != nil && v.fixed == nil && (title == i18n.T("ribbon.toolbar.rotate") || title == i18n.T("ribbon.toolbar.insertPages")) {
		widget.OpenMenu(c, title, s.pdfPageRibbonMenu(v, title), geom.Pt(r.X, r.Y+r.H+3))
		return
	}
	if view := s.activePDF(); view != nil && view.fixed == nil && title == i18n.T("ribbon.toolbar.stamp") {
		widget.OpenMenu(c, title, s.pdfStampMenu(view), geom.Pt(r.X, r.Y+r.H+3))
		return
	}
	if s.pdfEditable() && title == i18n.T("ribbon.toolbar.shapes") {
		widget.OpenMenu(c, title, s.pdfShapeMenu(), geom.Pt(r.X, r.Y+r.H+3))
		return
	}
	if stage == "" {
		stage = stageForKind(s.ws.Active().Kind)
	}
	widget.OpenMenu(c, title, []widget.MenuItem{{Label: title, Stage: stage}}, geom.Pt(r.X, r.Y+r.H+3))
}

func chevron(c *ui.Context, col color.NRGBA) {
	ui.Div(c, layout.Size(7, 7), layout.Shrink(0)).Paint(func(l *paint.List, r geom.Rect) {
		a, b, end := geom.Pt(r.X+1, r.Y+2.5), geom.Pt(r.X+3.5, r.Y+5), geom.Pt(r.X+6, r.Y+2.5)
		l.Line(a, b, 1.2, col)
		l.Line(b, end, 1.2, col)
	})
}

var tags = regexp.MustCompile(`<[^>]*>`)

func (s *Shell) drawGallery(c *ui.Context, k kind.Kind, it ribbon.Item) {
	p := s.palette()
	ui.Row(c, func() {
		for _, item := range it.Gallery {
			box := ui.Column(c, func() {
				preview := tags.ReplaceAllString(item.Preview, "")
				if preview != "" {
					label(c, preview, 14, p.Ink).FontFamily("Songti SC, SimSun, serif")
				} else {
					if k == kind.PPT && it.Action == "p:theme" {
						ui.Div(c, layout.Size(44, 26)).Paint(func(l *paint.List, r geom.Rect) { s.pptGallerySwatch(l, r, item.Value) })
					} else {
						ui.Div(c, layout.Size(44, 26)).Bg(p.DOC).Radius(3)
					}
				}
				label(c, fitLabel(c, item.Label, 64, 10.6), 10.6, p.Ink3)
			}, layout.W(68), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Gap(1), layout.Shrink(0)).Radius(4)
			action := it.Action + ":" + item.Value
			enabled, _, stage := s.reg.State(action)
			enabled = enabled && (k == kind.DOC && s.wordReady() || k == kind.PPT && s.activePPT() != nil)
			if !enabled && stage == "" {
				stage = stageForKind(k)
			}
			hit := buttonHit(c, box, item.Label, !enabled, p.Hover)
			s.controlTip(c, box, hit, item.Label, "", stage)
			if s.ribbonKeyControl(c, box, hit, enabled, false) && enabled {
				s.run(c, action)
			}
		}
		button := ui.Row(c, func() { chevron(c, p.Ink3) }, layout.W(16), layout.Center(), layout.Middle())
		if k == kind.PPT && s.drawPPTGalleryMore(c, button, it) {
			return
		}
		hit := buttonHit(c, button, i18n.T("word.commands.moreStyles"), false, p.Hover)
		stage := stageForKind(k)
		if k == kind.DOC && s.wordReady() || k == kind.PPT && s.activePPT() != nil {
			stage = ""
		}
		s.controlTip(c, button, hit, i18n.T("word.commands.moreStyles"), "", stage)
		if s.ribbonKeyControl(c, button, hit, true, false) {
			s.openRibbonDropdown(c, button.Rect(), i18n.T("word.commands.moreStyles"), stage)
		}
	}, layout.H(64), layout.Gap(3), layout.Pad(3), layout.Shrink(0)).
		Bg(p.Panel).Radius(6).Border(1, p.Line)
}

func selectValue(it ribbon.Item) string {
	if strings.HasPrefix(it.ID, "x-size") {
		return "11"
	}
	if strings.HasPrefix(it.ID, "d-size") {
		return i18n.T("ribbon.toolbar.12Pt")
	}
	if len(it.Options) > 0 {
		return it.Options[0]
	}
	return ""
}

func (s *Shell) ribbonIconColor(value string, fallback color.NRGBA) color.NRGBA {
	p := s.palette()
	switch value {
	case "var(--accent)":
		return p.Accent
	case "var(--xls)":
		return p.XLS
	case "var(--doc)":
		return p.DOC
	case "var(--ppt)":
		return p.PPT
	case "var(--md)":
		return p.MD
	case "#e5484d":
		return color.NRGBA{R: 229, G: 72, B: 77, A: 255}
	}
	return fallback
}
