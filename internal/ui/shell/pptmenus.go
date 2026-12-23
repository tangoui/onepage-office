package shell

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) pptRibbonState(it ribbon.Item, enabled bool, stage string) (bool, string) {
	if it.Action != "" {
		return enabled, stage
	}
	switch it.Label {
	case i18n.T("ribbon.toolbar.shapes"), i18n.T("ribbon.toolbar.layout"), i18n.T("ribbon.toolbar.arrange"), i18n.T("ribbon.toolbar.symbol"), i18n.T("ribbon.toolbar.colorScheme"), i18n.T("ribbon.toolbar.background"), i18n.T("ribbon.toolbar.slideSize"), i18n.T("ribbon.toolbar.align"), i18n.T("ribbon.toolbar.rotate"), i18n.T("ribbon.toolbar.shapeEffects"),
		i18n.T("ribbon.toolbar.textAlignment"), i18n.T("ribbon.toolbar.textDirection"), i18n.T("ribbon.toolbar.wordartStyles"), i18n.T("ribbon.toolbar.table"), i18n.T("ribbon.toolbar.shading"), i18n.T("ribbon.toolbar.insert"), i18n.T("ribbon.toolbar.delete"), i18n.T("ribbon.toolbar.copy"), i18n.T("ribbon.toolbar.cut"), i18n.T("ribbon.toolbar.paste"), i18n.T("ribbon.toolbar.headerFooter"):
		return true, ""
	case i18n.T("ribbon.toolbar.effectOptions"), i18n.T("slides.ribbon.duration"), i18n.T("slides.ribbon.autoAdvance"),
		i18n.T("slides.anim.addEffect2"), i18n.T("slides.anim.home"), i18n.T("slides.ribbon.animationDelay"), i18n.T("ribbon.toolbar.zoom"), i18n.T("slides.parity.textAnimation"), i18n.T("slides.dropdown.show.speakerNotes"), i18n.T("slides.dropdown.review.speech"), i18n.T("slides.dropdown.home.selection"), i18n.T("slides.dropdown.home.settings"), i18n.T("slides.dropdown.insert.moreObjects"), i18n.T("slides.dropdown.capture.menu"), i18n.T("slides.dropdown.capture.ocr"):
		return true, ""
	}
	return enabled, stage
}
func (s *Shell) pptRibbonClick(c *ui.Context, r geom.Rect, it ribbon.Item) bool {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return false
	}
	if it.Label == i18n.T("ribbon.toolbar.paste") && !it.Dropdown {
		s.usePPTClipboard(c, v, i18n.T("ribbon.toolbar.paste"))
		return true
	}
	if it.Kind == ribbon.Select || (it.Action == "" && it.Dropdown) {
		return s.openPPTDropdown(c, r, it.Label)
	}
	if it.Action == "" {
		switch it.Label {
		case i18n.T("ribbon.toolbar.copy"), i18n.T("ribbon.toolbar.cut"), i18n.T("ribbon.toolbar.paste"):
			s.usePPTClipboard(c, v, it.Label)
			return true
		case i18n.T("ribbon.toolbar.headerFooter"):
			v.dialog.fieldOpen = true
			return true
		}
	}
	return false
}

func (v *pptDocument) armPPTPainter() {
	if v.current() == nil || len(v.view().Selected) == 0 {
		return
	}
	if shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape); ok {
		style := *shape
		style.Text = slideview.CloneText(shape.Text)
		v.brush = &style
	}
}

func (s *Shell) openPPTDropdown(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return false
	}
	if items := s.pptDesignDropdown(c, r, v, title); len(items) != 0 {
		widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
		return true
	}
	if items := s.pptInsertDropdown(c, v, title); len(items) != 0 {
		widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
		return true
	}
	if items := s.pptHomeDropdown(c, r, v, title); len(items) != 0 {
		widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
		return true
	}
	if s.openPPTRibbonMenu(c, r, title) {
		return true
	}
	tab := s.ws.Active()
	view := v.view()
	run := func(name, icon string, f func() bool) widget.MenuItem {
		return widget.MenuItem{Label: name, Icon: icon, Run: func() {
			if f() {
				v.changed(tab)
			}
			widget.Changed(c)
		}}
	}
	act := func(name, icon, id, arg string) widget.MenuItem {
		return widget.MenuItem{Label: name, Icon: icon, Run: func() { s.pptCommand(id, arg); widget.Changed(c) }}
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("ribbon.toolbar.shapes"), i18n.T("ribbon.toolbar.layout"), i18n.T("ribbon.toolbar.newSlide"), i18n.T("ribbon.toolbar.table"):
		v.dialog.gallery, v.dialog.anchor = title, r
		widget.Changed(c)
		return true
	case i18n.T("ribbon.toolbar.font"), i18n.T("ribbon.toolbar.fontSize"):
		values := []string{"微软雅黑", "黑体", "宋体", "楷体", "Arial"}
		id := "font"
		if title == i18n.T("ribbon.toolbar.fontSize") {
			values = []string{"8", "10", "12", "14", "16", "18", "20", "24", "28", "32", "36", "40", "48", "60", "72"}
			id = "size"
		}
		for _, v := range values {
			items = append(items, act(v, "", id, v))
		}
	case i18n.T("ribbon.toolbar.textBox"):
		items = []widget.MenuItem{
			act(i18n.T("word.insert.horizontalTextBox"), "textbox", "ins:text", ""),
			run(i18n.T("word.insert.verticalTextBox"), "textbox", func() bool {
				if !v.insertText("", false) {
					return false
				}
				return v.format("vertical", "vert")
			}),
		}
		items = append(items, widget.MenuItem{Separator: true},
			widget.MenuItem{Label: i18n.T("slides.dropdown.textbox.custom"), Icon: "textbox", Sub: func() []widget.MenuItem {
				return s.pptCustomTextBoxMenu(c, v)
			}})
	case i18n.T("ribbon.toolbar.pictures"):
		items = []widget.MenuItem{
			act(i18n.T("word.insert.thisDevice"), "image", "ins:img", ""),
			s.pptImagePDFMenuItem(),
		}
	case i18n.T("ribbon.toolbar.fontColor"), i18n.T("ribbon.toolbar.shapeFill"), i18n.T("ribbon.toolbar.shapeOutline"), i18n.T("slides.dropdown.design.fill"), i18n.T("ribbon.toolbar.background"), i18n.T("ribbon.toolbar.shading"), i18n.T("ribbon.toolbar.wordartStyles"):
		id := map[string]string{i18n.T("ribbon.toolbar.fontColor"): "color", i18n.T("ribbon.toolbar.shapeFill"): "fill", i18n.T("ribbon.toolbar.shapeOutline"): "line", i18n.T("slides.dropdown.design.fill"): "background", i18n.T("ribbon.toolbar.background"): "background", i18n.T("ribbon.toolbar.shading"): "table-fill", i18n.T("ribbon.toolbar.wordartStyles"): "color"}[title]
		for _, col := range []struct{ label, value string }{{i18n.T("word.commands.black"), "0F172A"}, {i18n.T("word.appearance.white"), "FFFFFF"}, {i18n.T("ribbon.toolbar.blue"), "1E4FD8"}, {i18n.T("word.appearance.lightBlue"), "DBEAFE"}, {i18n.T("word.commands.red"), "E5484D"}, {i18n.T("slides.menus.orange"), "EA580C"}, {i18n.T("ribbon.toolbar.green"), "1F9D55"}, {i18n.T("word.commands.purple"), "7C5CFF"}} {
			pick := run(col.label, "", func() bool { return v.applyPPTColor(id, col.value) })
			swatch := slidepaint.ResolveColor(pptRGB(col.value), nil, nil)
			pick.Swatch = &swatch
			items = append(items, pick)
		}
		items = append(items, run(i18n.T("slides.menus.useTheme"), "", func() bool { return v.applyPPTColor(id, "theme") }))
		if id == "fill" || id == "line" {
			items = append(items, run(map[string]string{"fill": i18n.T("pdf.right.noFill"), "line": i18n.T("slides.menus.noLine")}[id], "", func() bool { return v.applyPPTColor(id, "none") }))
		}
		if id == "background" {
			items = append(items, run(i18n.T("ribbon.toolbar.applyToAll"), "check", func() bool {
				v.recordDeck()
				bg := v.current().Background
				for _, s := range v.p.Slides {
					s.Background = bg
					s.Touch()
					v.versions[s]++
				}
				clear(v.thumbs)
				formSignal(&v.stageRevision).Notify()
				return true
			}))
		}
	case i18n.T("ribbon.toolbar.effectOptions"), i18n.T("slides.ribbon.duration"):
		return s.openPPTAnimationMenu(c, r, title)
	case i18n.T("ribbon.toolbar.colorScheme"), i18n.T("word.commands.moreStyles"):
		if title == i18n.T("word.commands.moreStyles") && tab.RibbonTab == "ribbon.tab.animations" {
			return s.openPPTAnimationMenu(c, r, title)
		}
		for _, name := range []string{i18n.T("ribbon.toolbar.brandBlue"), i18n.T("ribbon.toolbar.minimalWhite"), i18n.T("ribbon.toolbar.midnight"), i18n.T("ribbon.toolbar.warmOrange")} {
			items = append(items, act(name, "", "theme", name))
		}
	case i18n.T("ribbon.toolbar.slideSize"):
		items = []widget.MenuItem{
			run(i18n.T("slides.menus.standard43"), "paper", func() bool { return v.resizeSlides(9144000, 6858000) }),
			run(i18n.T("slides.menus.widescreen169"), "paper", func() bool { return v.resizeSlides(12192000, 6858000) }),
			{Separator: true}, {Label: i18n.T("slides.menus.customSize"), Run: func() { v.openPPTSize(true); widget.Changed(c) }},
		}
	case i18n.T("ribbon.toolbar.arrange"), i18n.T("ribbon.toolbar.align"), i18n.T("ribbon.toolbar.rotate"):
		align := func() []widget.MenuItem {
			options := []widget.MenuItem{{Label: i18n.T("slides.dropdown.home.relative"), Sub: func() []widget.MenuItem {
				var modes []widget.MenuItem
				for _, mode := range []string{"Objects", "Slide", "Last"} {
					modes = append(modes, widget.MenuItem{Label: i18n.T("slides.dropdown.home.relative" + mode),
						Checked: v.home.align == mode || mode == "Objects" && v.home.align == "",
						Run:     func() { v.home.align = mode }})
				}
				return modes
			}}}
			for _, op := range []struct{ name, id string }{{i18n.T("ribbon.toolbar.alignLeft"), "left"}, {i18n.T("slides.menus.alignCenter"), "center"}, {i18n.T("ribbon.toolbar.alignRight"), "right"}, {i18n.T("slides.menus.alignTop"), "top"}, {i18n.T("slides.menus.alignMiddle"), "middle"}, {i18n.T("slides.menus.alignBottom"), "bottom"}, {i18n.T("slides.menus.distributeHorizontally"), "distH"}, {i18n.T("slides.menus.distributeVertically"), "distV"}} {
				if op.id == "distH" {
					options = append(options, widget.MenuItem{Separator: true})
				}
				options = append(options, run(op.name, "", func() bool { return view.AlignRelative(op.id, v.home.align) }))
			}
			options = append(options, widget.MenuItem{Separator: true})
			for _, dim := range []string{"Height", "Width", "Size"} {
				options = append(options, widget.MenuItem{Label: i18n.T("slides.dropdown.home.equal" + dim), Disabled: len(view.Selected) < 2, Run: func() {
					if view.EqualSize(dim) {
						v.changed(tab)
					}
				}})
			}
			options = append(options, widget.MenuItem{Separator: true},
				s.pptMenuCommand(c, "ribbon.toolbar.gridlines", "grid", "flag:pgrid"),
				widget.MenuItem{Label: i18n.T("slides.dropdown.home.gridGuides"), Run: func() { v.home.mode = "grid" }})
			return options
		}
		rotate := func() []widget.MenuItem {
			var options []widget.MenuItem
			for _, op := range []struct {
				name  string
				delta int
				h, v  bool
			}{{i18n.T("pdf.pages.rotateLeft90"), 270, false, false}, {i18n.T("pdf.pages.rotateRight90"), 90, false, false}, {i18n.T("slides.menus.flipHorizontal"), 0, true, false}, {i18n.T("slides.menus.flipVertical"), 0, false, true}} {
				options = append(options, run(op.name, "rotate", func() bool {
					if len(view.Selected) == 0 {
						return false
					}
					view.Checkpoint()
					for _, id := range view.Selected {
						if x := slideview.Xfrm(view.Shape(id)); x != nil {
							x.RotDeg60k = (x.RotDeg60k + op.delta*60000) % 21600000
							x.FlipH, x.FlipV = x.FlipH != op.h, x.FlipV != op.v
						}
					}
					v.current().Touch()
					return true
				}))
			}
			return options
		}
		switch title {
		case i18n.T("ribbon.toolbar.align"):
			items = align()
		case i18n.T("ribbon.toolbar.rotate"):
			items = rotate()
		default:
			items = []widget.MenuItem{act(i18n.T("ribbon.toolbar.bringToFront"), "up", "z:top", ""), act(i18n.T("ribbon.toolbar.sendToBack"), "down", "z:bottom", ""),
				act(i18n.T("ribbon.toolbar.bringForward"), "up", "z:1", ""), act(i18n.T("ribbon.toolbar.sendBackward"), "down", "z:-1", ""),
				s.pptMenuCommand(c, "slides.ribbon.selectAll", "select", "p:select:all"), {Separator: true},
				act(i18n.T("slides.anim.group"), "", "group", ""), act(i18n.T("slides.commands.ungroup"), "", "ungroup", ""), {Separator: true},
				{Label: i18n.T("ribbon.toolbar.align"), Icon: "layout", Sub: align}, {Label: i18n.T("ribbon.toolbar.rotate"), Icon: "rotate", Sub: rotate}}
		}
	case i18n.T("ribbon.toolbar.symbol"):
		for _, value := range []string{"©", "®", "™", "✓", "★", "∞", "±", "×", "μ", "Ω", "€", "¥", "→"} {
			items = append(items, run(value, "", func() bool {
				if v.edit != nil {
					return v.writeText(value)
				}
				return v.insertText(value, false)
			}))
		}
		items = append(items, widget.MenuItem{Separator: true},
			widget.MenuItem{Label: i18n.T("slides.dropdown.insert.moreSymbols"), Run: func() { v.insertExtras.mode = "symbols" }},
			act(i18n.T("ribbon.toolbar.date"), "calendar", "date", ""))
	case i18n.T("ribbon.toolbar.textAlignment"):
		for _, op := range []struct{ name, anchor string }{{i18n.T("slides.menus.alignTop"), "t"}, {i18n.T("slides.menus.alignMiddle2"), "ctr"}, {i18n.T("slides.menus.alignBottom"), "b"}} {
			items = append(items, run(op.name, "", func() bool { return v.format("anchor", op.anchor) }))
		}
	case i18n.T("ribbon.toolbar.textDirection"):
		items = []widget.MenuItem{run(i18n.T("slides.menus.horizontal"), "", func() bool { return v.format("vertical", "horz") }), run(i18n.T("slides.menus.vertical"), "", func() bool { return v.format("vertical", "vert") })}
	case i18n.T("ribbon.toolbar.insert"), i18n.T("ribbon.toolbar.delete"):
		if tab.RibbonTab != "ribbon.tab.tableTools" {
			return false
		}
		for _, op := range []struct {
			name     string
			row, add bool
		}{{title + i18n.T("slides.menus.rows"), true, title == i18n.T("ribbon.toolbar.insert")}, {title + i18n.T("slides.menus.columns"), false, title == i18n.T("ribbon.toolbar.insert")}} {
			items = append(items, run(op.name, "table", func() bool { return v.changePPTTable(op.row, op.add) }))
		}
		if title == i18n.T("ribbon.toolbar.delete") {
			items = append(items, act(i18n.T("word.insert.deleteTable"), "trash", "del", ""))
		}
	case i18n.T("ribbon.toolbar.shapeEffects"):
		items = []widget.MenuItem{run(i18n.T("slides.menus.noEffects"), "", func() bool { return v.setPPTShadow(false) }), run(i18n.T("slides.menus.outerShadow"), "", func() bool { return v.setPPTShadow(true) })}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Y+r.H+3))
	return true
}

func (v *pptDocument) applyPPTColor(action, value string) bool {
	switch action {
	case "background":
		v.view().Checkpoint()
		bg := dml.Paint{}
		if value != "theme" {
			bg = dml.Paint{Kind: "solidFill", Color: pptRGB(value)}
		}
		v.current().Background = bg
		v.current().Touch()
		return true
	case "table-fill":
		frame := v.pptTable()
		if frame == nil {
			return false
		}
		v.view().Checkpoint()
		for i := range frame.Table.Rows {
			for j := range frame.Table.Rows[i].Cells {
				p := pptRGB(value)
				if value == "theme" {
					p = pptAccent()
				}
				frame.Table.Rows[i].Cells[j].Fill = dml.Paint{Kind: "solidFill", Color: p}
			}
		}
		v.current().Touch()
		return true
	default:
		return v.format(action, value)
	}
}
func (v *pptDocument) pptTable() *pptx.GraphicFrame {
	if len(v.view().Selected) != 1 {
		return nil
	}
	frame, _ := v.view().Shape(v.view().Selected[0]).(*pptx.GraphicFrame)
	if frame != nil && frame.Table != nil {
		return frame
	}
	return nil
}
func (v *pptDocument) changePPTTable(row, add bool) bool {
	frame := v.pptTable()
	if frame == nil {
		return false
	}
	t := frame.Table
	if (row && !add && len(t.Rows) <= 1) || (!row && !add && len(t.ColumnWidthsEMU) <= 1) {
		return false
	}
	v.view().Checkpoint()
	if row {
		if add {
			row := pptx.TableRow{HeightEMU: frame.Xfrm.ExtCY / int64(len(t.Rows)+1), Cells: make([]pptx.TableCell, len(t.ColumnWidthsEMU))}
			t.Rows = append(t.Rows, row)
		} else {
			t.Rows = t.Rows[:len(t.Rows)-1]
		}
	} else if add {
		t.ColumnWidthsEMU = append(t.ColumnWidthsEMU, frame.Xfrm.ExtCX/int64(len(t.ColumnWidthsEMU)+1))
		for i := range t.Rows {
			t.Rows[i].Cells = append(t.Rows[i].Cells, pptx.TableCell{})
		}
	} else {
		t.ColumnWidthsEMU = t.ColumnWidthsEMU[:len(t.ColumnWidthsEMU)-1]
		for i := range t.Rows {
			if len(t.Rows[i].Cells) > 1 {
				t.Rows[i].Cells = t.Rows[i].Cells[:len(t.Rows[i].Cells)-1]
			}
		}
	}
	v.current().Touch()
	return true
}
func (v *pptDocument) setPPTShadow(shadow bool) bool {
	if len(v.view().Selected) == 0 {
		return false
	}
	v.view().Checkpoint()
	for _, id := range v.view().Selected {
		if shape, ok := v.view().Shape(id).(*pptx.SpShape); ok {
			shape.OuterShadow = shadow
		}
	}
	v.current().Touch()
	return true
}

func (s *Shell) usePPTClipboard(c *ui.Context, v *pptDocument, action string) {
	switch action {
	case i18n.T("ribbon.toolbar.copy"), i18n.T("ribbon.toolbar.cut"):
		s.pptClipboard.shapes = v.view().Copy()
		s.pptClipboard.slide = v.current()
		if action == i18n.T("ribbon.toolbar.cut") && v.view().Delete() {
			v.changed(s.ws.Active())
		}
	case i18n.T("ribbon.toolbar.paste"):
		if v.pasteObjects(s.pptClipboard.slide, s.pptClipboard.shapes) {
			v.changed(s.ws.Active())
		}
	}
	widget.Changed(c)
}

func (s *Shell) registerPPTContext(add func(command.Command)) {
	for id, label := range map[string]string{"p:photo:replace": i18n.T("slides.commands.changePicture"), "p:photo:crop": i18n.T("ribbon.toolbar.crop")} {
		add(command.Command{ID: id, Label: label, Enabled: func() bool { return s.activePPT() != nil }, Run: func(string) {
			v := s.activePPT()
			if len(v.view().Selected) != 1 {
				return
			}
			img, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
			if !ok {
				return
			}
			if id == "p:photo:crop" {
				v.dialog.cropOpen = true
				l, t, r, b := img.Crop()
				for i, value := range []string{l, t, r, b} {
					n, _ := strconv.Atoi(value)
					formSignal(&v.dialog.params[i]).Set(fmt.Sprintf("%.2f", float64(n)/1000))
				}
			} else if s.pdf.pickImage != nil {
				data, err := s.pdf.pickImage()
				if err != nil {
					s.pdfDialogError(err)
					return
				}
				v.view().Checkpoint()
				if err := v.current().ReplacePicture(img, data); err != nil {
					widget.Toast(err.Error())
					return
				}
				clear(v.images)
				v.changed(s.ws.Active())
			}
		}})
	}
}

func (v *pptDocument) applyCrop() bool {
	if len(v.view().Selected) != 1 {
		return false
	}
	img, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	if !ok {
		return false
	}
	var values [4]int
	for i := range values {
		n, err := strconv.ParseFloat(formSignal(&v.dialog.params[i]).Peek(), 64)
		if err != nil || math.IsNaN(n) || n < 0 || n >= 100 {
			return false
		}
		values[i] = int(n * 1000)
	}
	if values[0]+values[2] >= 100000 || values[1]+values[3] >= 100000 {
		return false
	}
	v.view().Checkpoint()
	img.SetCrop(values)
	clear(v.images)
	v.current().Touch()
	return true
}

type pptClipboardState struct {
	shapes []pptx.Shape
	slide  *pptx.Slide
}

func (v *pptDocument) pasteObjects(source *pptx.Slide, objects []pptx.Shape) bool {
	shapes := slideview.CloneShapes(objects)
	if len(shapes) == 0 {
		return false
	}
	if err := v.current().ImportShapeLinks(source, shapes); err != nil {
		widget.Toast(i18n.T("slides.menus.couldnTPaste") + err.Error())
		return false
	}
	return v.view().Paste(shapes, false)
}

func (s *Shell) pptStageMenu(c *ui.Context, v *pptDocument, point slideview.Point, at geom.Point) {
	view := v.view()
	tab := s.ws.Active()
	id := view.Hit(point)
	var items []widget.MenuItem
	action := func(title, icon, shortcut string, run func()) widget.MenuItem {
		return widget.MenuItem{Label: title, Icon: icon, Shortcut: shortcut, Run: func() { run(); widget.Changed(c) }}
	}
	command := func(title, icon, shortcut, id string) widget.MenuItem {
		return action(title, icon, shortcut, func() { s.run(c, id) })
	}
	paste := action(i18n.T("ribbon.toolbar.paste"), "paste", "⌘V", func() { s.usePPTClipboard(c, v, i18n.T("ribbon.toolbar.paste")) })
	paste.Disabled = len(s.pptClipboard.shapes) == 0
	if id != 0 {
		if !slices.Contains(view.Selected, id) {
			view.Selected = []int{id}
		}
		items = []widget.MenuItem{
			action(i18n.T("ribbon.toolbar.cut"), "cut", "⌘X", func() { s.usePPTClipboard(c, v, i18n.T("ribbon.toolbar.cut")) }),
			action(i18n.T("ribbon.toolbar.copy"), "copy", "⌘C", func() { s.usePPTClipboard(c, v, i18n.T("ribbon.toolbar.copy")) }),
			paste, command(i18n.T("ribbon.toolbar.delete"), "trash", "⌫", "p:del"), {Separator: true},
		}
		if _, ok := view.Shape(id).(*pptx.SpShape); ok {
			items = append(items, action(i18n.T("ribbon.toolbar.editText"), "text", "↵", func() { v.startText(id, point, true); c.SetFocus(v.focus) }))
		} else if v.chartFrame(id) != nil {
			items = append(items, action(i18n.T("slides.chart.editChartData"), "chart", "", func() { v.openChartEditor(id) }))
		} else if v.smartArtFrame(id) != nil {
			items = append(items, action(i18n.T("word.smartart.editSmartartText"), "text", "", func() { v.openSmartArtEditor(id) }))
		}
		items = append(items, command(i18n.T("ribbon.toolbar.bringToFront"), "up", "", "p:z:top"), command(i18n.T("ribbon.toolbar.sendToBack"), "down", "", "p:z:bottom"),
			command(i18n.T("slides.anim.group"), "layout", "", "p:group"), command(i18n.T("slides.commands.ungroup"), "layout", "", "p:ungroup"),
			action(i18n.T("ribbon.toolbar.align"), "layout", "", func() { s.openPPTDropdown(c, geom.R(at.X, at.Y, 1, 1), i18n.T("ribbon.toolbar.align")) }),
			command(i18n.T("slides.menus.sizeAndPosition"), "crop", "", "p:size2"),
			action(i18n.T("slides.menus.formatObject"), "fill", "", func() {
				if tabs := v.contextTabs(); len(tabs) > 0 {
					tab.RibbonTab = tabs[0]
				}
			}))
	} else {
		view.Selected = nil
		items = []widget.MenuItem{paste, {Separator: true},
			action(i18n.T("ribbon.toolbar.layout"), "layout", "", func() { s.openPPTDropdown(c, geom.R(at.X, at.Y, 1, 1), i18n.T("ribbon.toolbar.layout")) }),
			action(i18n.T("slides.menus.formatBackground"), "fill", "", func() { s.openPPTDropdown(c, geom.R(at.X, at.Y, 1, 1), i18n.T("ribbon.toolbar.background")) }),
			command(i18n.T("ribbon.toolbar.newSlide"), "newslide", "", "p:new"),
		}
	}
	widget.OpenMenu(c, i18n.T("slides.menus.slide"), items, at)
}
