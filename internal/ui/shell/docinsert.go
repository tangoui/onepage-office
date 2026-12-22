package shell

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	uilayout "github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

type wordInsertState struct {
	noteSettings                                                               wordNoteSettings
	convertTable                                                               string
	tableSeparator                                                             string
	codeOpen                                                                   bool
	barcodeOpen                                                                bool
	barcodeQR                                                                  bool
	barcodeText                                                                string
	iconGallery                                                                bool
	tablePicker, tableDialog, headerDialog, noteDialog, linkDialog, textDialog bool
	reference                                                                  wordCaption
	caption                                                                    wordCaption
	equationOpen                                                               bool
	equationTarget                                                             *docx.Equation
	equationInput                                                              string
	cropOpen                                                                   bool
	cropValues                                                                 [4]string
	cropImage                                                                  image.Image
	cropEdge                                                                   int
	hoverRows, hoverCols                                                       int
	endnote                                                                    bool
	noteText, link, linkText, textMode                                         string
	textValue                                                                  *ui.Signal[string]
	section                                                                    int
	image                                                                      *docx.Image
	drag                                                                       *wordObjectDrag
	inlineHeader, inlineFocus                                                  bool
	inlinePage                                                                 int
	returnNote                                                                 *docview.Pos
	headerForm                                                                 *ui.Signal[wordInsertStateHeaderFormValues]
	tableForm                                                                  *ui.Signal[wordInsertStateTableFormValues]
	codeTextState                                                              *ui.Signal[string]
}

type wordInsertStateTableFormValues struct {
	cols        float64
	rows        float64
	tableHeader bool
}

type wordInsertStateHeaderFormValues struct {
	text       string
	footer     bool
	firstPage  bool
	pageNumber bool
}

func (d *wordInsertState) codeTextSignal() *ui.Signal[string] {
	return formSignal(&d.codeTextState)
}

func (d *wordInsertState) colsSignal() *ui.Signal[float64] {
	return ui.Field(formSignal(&d.tableForm), func(v *wordInsertStateTableFormValues) *float64 { return &v.cols })
}

func (d *wordInsertState) rowsSignal() *ui.Signal[float64] {
	return ui.Field(formSignal(&d.tableForm), func(v *wordInsertStateTableFormValues) *float64 { return &v.rows })
}

func (d *wordInsertState) tableHeaderSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.tableForm), func(v *wordInsertStateTableFormValues) *bool { return &v.tableHeader })
}

func (d *wordInsertState) headerTextSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.headerForm), func(v *wordInsertStateHeaderFormValues) *string { return &v.text })
}

func (d *wordInsertState) openTextDialog(mode string) {
	d.textMode, d.textDialog = mode, true
	formSignal(&d.textValue).Set("")
}

func (d *wordInsertState) footerSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.headerForm), func(v *wordInsertStateHeaderFormValues) *bool { return &v.footer })
}

func (d *wordInsertState) firstPageSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.headerForm), func(v *wordInsertStateHeaderFormValues) *bool { return &v.firstPage })
}

func (d *wordInsertState) pageNumberSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.headerForm), func(v *wordInsertStateHeaderFormValues) *bool { return &v.pageNumber })
}

type wordObjectDrag struct {
	image             *docx.Image
	start, current    geom.Point
	resize            bool
	column, gridWidth int
	scale             float32
}

func (s *Shell) wordTabs(tab *workspace.Doc) []ribbon.Tab {
	if diagramKind(tab.Kind) {
		return diagramTabs(tab.Kind)
	}
	if tab.Kind == kind.PPT {
		return s.pptTabs(tab)
	}
	tabs := ribbon.For(tab.Kind)
	if tab.Kind != kind.DOC || !s.wordReady() {
		return tabs
	}
	v := s.activeDocument()
	tabs = wordSpeechTabs(tabs)
	if table, _, _ := v.editor.TableAtCaret(); table != nil {
		tabs = append(slices.Clone(tabs), ribbon.Tab{Name: "ribbon.tab.tableTools", Items: ribbon.Contextual(kind.DOC, "ribbon.tab.tableTools")})
	}
	if v.insert.image != nil {
		tabs = append(slices.Clone(tabs), ribbon.Tab{Name: "ribbon.tab.pictureTools", Items: ribbon.Contextual(kind.DOC, "ribbon.tab.pictureTools")})
	}
	if !slices.ContainsFunc(tabs, func(t ribbon.Tab) bool { return t.Name == tab.RibbonTab }) {
		tab.RibbonTab = "ribbon.tab.home"
	}
	return tabs
}

var wordInsertCommands = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"d:ref":           i18n.T("ribbon.toolbar.crossReference"),
		"d:caption":       i18n.T("ribbon.toolbar.caption"),
		"d:note-settings": i18n.T("doc.dropdown.noteSettings"),
		"d:pagebreak":     i18n.T("ribbon.toolbar.pageBreak"), "d:table": i18n.T("ribbon.toolbar.table"), "d:img": i18n.T("ribbon.toolbar.pictures"), "d:tb": i18n.T("ribbon.toolbar.textBox"),
		"d:hdr": i18n.T("ribbon.toolbar.headerFooter"), "d:num": i18n.T("ribbon.toolbar.pageNumber"), "dlg:link": i18n.T("ribbon.toolbar.link"), "d:eq": i18n.T("ribbon.toolbar.equation"),
		"d:toc": i18n.T("ribbon.toolbar.tableOfContents"), "d:fn": i18n.T("ribbon.toolbar.insertFootnote"), "d:en": i18n.T("ribbon.toolbar.insertEndnote"),
		"dt:hdr": i18n.T("ribbon.toolbar.headerRow"), "dt:band": i18n.T("ribbon.toolbar.bandedRows"), "dt:above": i18n.T("ribbon.toolbar.insertAbove"), "dt:below": i18n.T("ribbon.toolbar.insertBelow"),
		"dt:left": i18n.T("ribbon.toolbar.insertLeft"), "dt:right": i18n.T("ribbon.toolbar.insertRight"), "dt:merge": i18n.T("ribbon.toolbar.mergeCells"), "dt:split": i18n.T("ribbon.toolbar.splitCells"),
		"dt:even": i18n.T("ribbon.toolbar.distributeColumns"), "dt:fit": i18n.T("ribbon.toolbar.autofitContents"), "dt:st-plain": i18n.T("ribbon.toolbar.normal"), "dt:st-grid": i18n.T("ribbon.toolbar.grid"),
		"dt:st-light": i18n.T("ribbon.toolbar.light"), "dt:st-blue": i18n.T("ribbon.toolbar.blue"), "dt:st-green": i18n.T("ribbon.toolbar.green"),
		"dimg:wrap:inline": i18n.T("ribbon.toolbar.inLineWithText"), "dimg:wrap:left": i18n.T("ribbon.toolbar.square"), "dimg:wrap:block": i18n.T("ribbon.toolbar.topAndBottom"),
		"dimg:al:left": i18n.T("ribbon.toolbar.alignLeft"), "dimg:al:center": i18n.T("ribbon.toolbar.center"), "dimg:al:right": i18n.T("ribbon.toolbar.alignRight"),
		"dimg:border": i18n.T("ribbon.toolbar.border"), "dimg:replace": i18n.T("ribbon.toolbar.changePicture"), "dimg:del": i18n.T("ribbon.toolbar.delete"),
	}
})

func (s *Shell) registerWordInsert(add func(command.Command)) {
	for _, key := range sortedWordKeys(wordInsertCommands()) {
		add(command.Command{ID: key, Label: wordInsertCommands()[key], Enabled: func() bool {
			if !s.wordReady() {
				return false
			}
			v := s.activeDocument()
			if strings.HasPrefix(key, "dt:") {
				t, _, _ := v.editor.TableAtCaret()
				return t != nil
			}
			if strings.HasPrefix(key, "dimg:") {
				return v.insert.image != nil
			}
			return true
		}, Run: func(string) { s.wordInsertCommand(key) }})
	}
	add(command.Command{ID: "dimg:crop", Label: i18n.T("ribbon.toolbar.crop"), Enabled: func() bool { return s.wordReady() && s.activeDocument().insert.image != nil }, Run: func(string) { s.wordInsertCommand("dimg:crop") }})
}

func sortedWordKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (s *Shell) wordInsertCommand(key string) {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return
	}
	e, p := v.editor, &v.insert
	switch key {
	case "d:note-settings":
		p.noteSettings = wordNoteSettings{open: true}
		p.noteSettings.load(v)
	case "d:ref":
		p.reference = wordCaption{open: true}
		if options := e.Document.Captions(); len(options) > 0 {
			p.reference.text = options[0].Bookmark
		}
	case "d:caption":
		p.caption = wordCaption{open: true, label: i18n.T("word.caption.figure")}
	case "d:pagebreak":
		e.InsertBreak("page")
	case "d:table":
		p.tablePicker = true
	case "d:img":
		s.pickWordImage(v, false)
	case "d:tb":
		p.openTextDialog(i18n.T("ribbon.toolbar.textBox"))
	case "d:hdr":
		s.openWordHeader(v, e.SectionIndex(), false, false)
	case "d:num":
		s.openWordHeader(v, e.SectionIndex(), true, true)
	case "d:fn", "d:en":
		p.endnote, p.noteText, p.noteDialog = key == "d:en", "", true
	case "d:toc":
		e.InsertTOC(3)
	case "d:eq":
		p.equationOpen, p.equationInput, p.equationTarget = true, "", e.CurrentEquation()
		if p.equationTarget != nil {
			p.equationInput = p.equationTarget.Linear()
		}
	case "dlg:link":
		p.link, p.linkText, p.linkDialog = "", e.SelectedText(), true
	case "dimg:crop":
		if p.image != nil {
			for i, edge := range p.image.Crop {
				p.cropValues[i] = strconv.FormatFloat(float64(edge)/1000, 'f', -1, 64)
			}
			p.cropImage, _, _ = image.Decode(bytes.NewReader(e.Document.ImageData(p.image)))
			p.cropEdge, p.cropOpen = -1, true
		}
	case "dimg:replace":
		s.pickWordImage(v, true)
	case "dimg:del":
		e.DeleteImage(p.image)
		p.image = nil
	case "dimg:wrap:inline", "dimg:wrap:left", "dimg:wrap:block":
		wrap := map[string]string{"inline": "inline", "left": "square", "block": "topBottom"}[strings.TrimPrefix(key, "dimg:wrap:")]
		s.setWordImageWrap(v, wrap)
	case "dimg:al:left", "dimg:al:center", "dimg:al:right":
		page := v.pages()[min(v.page, len(v.pages())-1)]
		free := max(0, int64((page.Size.W-page.Margins.Left-page.Margins.Right)*12700)-p.image.WidthEMU)
		p.image = e.UpdateImage(p.image, func(img *docx.Image) {
			img.Floating = true
			if img.Wrap == "inline" || img.Wrap == "" {
				img.Wrap = "topBottom"
			}
			img.OffsetXEMU = map[string]int64{"left": 0, "center": free / 2, "right": free}[strings.TrimPrefix(key, "dimg:al:")]
		})
	case "dimg:border":
		p.image = e.UpdateImage(p.image, func(img *docx.Image) { img.Border = !img.Border })
	default:
		if strings.HasPrefix(key, "dt:") {
			e.TableCommand(strings.TrimPrefix(key, "dt:"))
		}
	}
	s.wordChanged(v)
}

func (s *Shell) setWordImageWrap(v *wordDocument, wrap string) {
	if v.insert.image != nil {
		v.insert.image = v.editor.UpdateImage(v.insert.image, func(img *docx.Image) {
			img.Floating = wrap != "inline"
			img.Wrap = wrap
			if wrap == "tight" && len(img.Contour) == 0 {
				img.Contour = wordImageContour(v.editor.Document.ImageData(img), img.Crop)
			}
		})
		s.wordChanged(v)
	}
}

func (s *Shell) pickWordImage(v *wordDocument, replace bool) {
	if s.pdf.pickImage == nil {
		return
	}
	bytesData, err := s.pdf.pickImage()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	s.insertWordImageData(v, bytesData, replace)
}

func (s *Shell) insertWordImageData(v *wordDocument, bytesData []byte, replace bool) bool {
	if v.editor == nil || v.editor.Document.Settings.ReadOnly {
		return false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(bytesData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 80_000_000 {
		widget.Toast(i18n.T("word.insert.couldnTReadThePicture"))
		return false
	}
	id := v.editor.Document.AddImage(bytesData, format)
	if id == "" {
		widget.Toast(i18n.T("word.insert.couldnTInsertThePicture"))
		return false
	}
	if replace {
		v.insert.image = v.editor.UpdateImage(v.insert.image, func(img *docx.Image) { img.RelID = id })
	} else {
		points := min(260, float64(cfg.Width)*.75)
		im := &docx.Image{RelID: id, WidthEMU: int64(points * 12700), HeightEMU: int64(points * 12700 * float64(cfg.Height) / float64(cfg.Width))}
		v.editor.InsertInline(im)
		v.insert.image = im
	}
	s.wordChanged(v)
	return true
}

func (s *Shell) openWordHeader(v *wordDocument, section int, footer, pageNumber bool) {
	p := &v.insert
	{
		var nextSection int
		var nextFooter bool
		var nextFirstPage bool
		var nextPageNumber bool
		var nextHeaderDialog bool
		nextSection, nextFooter, nextFirstPage, nextPageNumber, nextHeaderDialog = section, footer, false, pageNumber, true
		p.section = nextSection
		p.footerSignal().Set(nextFooter)
		p.firstPageSignal().Set(nextFirstPage)
		p.pageNumberSignal().Set(nextPageNumber)
		p.headerDialog = nextHeaderDialog
	}
	page := v.pages()[min(v.page, len(v.pages())-1)]
	boxes := page.Header
	if footer {
		boxes = page.Footer
	}
	var content []string
	for _, b := range boxes {
		if para, ok := b.(layout.ParaBox); ok {
			content = append(content, (layout.Para{Runs: para.Runs}).Text())
		}
	}
	text := strings.Join(content, "\n")
	if pageNumber && text == "" {
		text = i18n.T("word.insert.page")
	}
	p.headerTextSignal().Set(text)
}

func (s *Shell) wordObjectMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	e, p := v.editor, &v.insert
	var items []widget.MenuItem
	add := func(label string, run func()) {
		items = append(items, widget.MenuItem{Label: label, Run: func() { run(); s.wordChanged(v); widget.Changed(c) }})
	}
	switch title {
	case i18n.T("ribbon.toolbar.pageBreak"), i18n.T("doc.parity.breaks"):
		add(i18n.T("word.insert.pageBreak"), func() { e.InsertBreak("page") })
		add(i18n.T("word.insert.columnBreak"), func() { e.InsertBreak("column") })
		add(i18n.T("doc.dropdown.wrappingBreak"), func() { e.InsertBreak("textWrapping") })
		items = append(items, widget.MenuItem{Separator: true})
		add(i18n.T("word.insert.sectionBreakNextPage"), func() { e.InsertSection(e.Document.Sections[e.SectionIndex()].Landscape) })
		for _, option := range []struct{ label, kind string }{
			{"doc.parity.continuousSection", "continuous"}, {"doc.parity.evenPageSection", "evenPage"},
			{"doc.parity.oddPageSection", "oddPage"},
		} {
			add(i18n.T(option.label), func() { e.InsertSectionBreak(option.kind, e.Document.Sections[e.SectionIndex()].Landscape) })
		}
		add(i18n.T("word.insert.sectionBreakLandscape"), func() { e.InsertSection(true) })
	case i18n.T("ribbon.toolbar.columns"):
		for n, label := range []string{i18n.T("word.insert.oneColumn"), i18n.T("word.insert.twoColumns"), i18n.T("word.insert.threeColumns")} {
			add(label, func() {
				e.EditSections(func(sections []docx.Section) []docx.Section {
					sections[e.SectionIndex()].Cols = n + 1
					return sections
				})
			})
		}
		add(i18n.T("doc.dropdown.moreColumns"), func() { s.openWordPageExtras(v, "columns") })
	case i18n.T("ribbon.toolbar.tableOfContents"):
		add(i18n.T("doc.dropdown.insertTOC"), func() { e.InsertTOC(3) })
		add(i18n.T("doc.dropdown.removeTOC"), e.RemoveTOC)
		items = append(items, widget.MenuItem{Separator: true})
		add(i18n.T("word.insert.automaticTableOfContents2Levels"), func() { e.InsertTOC(2) })
		add(i18n.T("word.insert.automaticTableOfContents3Levels"), func() { e.InsertTOC(3) })
		add(i18n.T("word.insert.updateTable"), e.UpdateTOC)
	case i18n.T("ribbon.toolbar.pictures"):
		add(i18n.T("word.insert.thisDevice"), func() { s.pickWordImage(v, false) })
	case i18n.T("ribbon.toolbar.size"):
		if p.image == nil {
			return false
		}
		for _, percent := range []int{25, 50, 75, 100} {
			add(fmt.Sprintf(i18n.T("word.insert.ofPageWidth"), percent), func() {
				page := v.pages()[min(v.page, len(v.pages())-1)]
				w := (page.Size.W - page.Margins.Left - page.Margins.Right) * float64(percent) / 100
				p.image = e.UpdateImage(p.image, func(im *docx.Image) {
					ratio := float64(im.HeightEMU) / float64(max(1, im.WidthEMU))
					im.WidthEMU, im.HeightEMU = int64(w*12700), int64(w*12700*ratio)
				})
			})
		}
		add(i18n.T("word.insert.tight"), func() { s.setWordImageWrap(v, "tight") })
		add(i18n.T("word.insert.behindText"), func() { s.setWordImageWrap(v, "behind") })
		add(i18n.T("word.insert.inFrontOfText"), func() { s.setWordImageWrap(v, "front") })
	case i18n.T("ribbon.toolbar.pageNumber"):
		items = append(items, widget.MenuItem{Label: i18n.T("word.insert.insertPageNumber"), Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("word.insert.footer"), Run: func() { s.openWordHeader(v, e.SectionIndex(), true, true); widget.Changed(c) }},
				{Label: i18n.T("word.insert.header"), Run: func() { s.openWordHeader(v, e.SectionIndex(), false, true); widget.Changed(c) }},
			}
		}})
		add(i18n.T("doc.dropdown.removePageNumber"), e.RemovePageNumbers)
	case i18n.T("ribbon.toolbar.shapes"):
		for _, shape := range wordShapes() {
			add(shape.name, func() {
				e.InsertInline(&docx.TextBox{Geometry: shape.geometry, WidthEMU: 120 * 12700, HeightEMU: 80 * 12700,
					Blocks: []docx.Block{&docx.Paragraph{}}})
			})
		}
	case i18n.T("ribbon.toolbar.textBox"):
		add(i18n.T("word.insert.horizontalTextBox"), func() { p.openTextDialog(i18n.T("ribbon.toolbar.textBox")) })
		add(i18n.T("word.insert.verticalTextBox"), func() { p.openTextDialog(i18n.T("word.insert.verticalTextBox")) })
		add(i18n.T("doc.dropdown.multilineText"), func() { p.openTextDialog(i18n.T("doc.dropdown.multilineText")) })
	case i18n.T("ribbon.toolbar.equation"):
		for _, formula := range wordEquations() {
			add(formula.name, func() {
				if eq, err := docx.ParseEquation(formula.input); err == nil {
					e.InsertInline(eq)
				}
			})
		}
		add(i18n.T("word.insert.insertNewEquation"), func() { s.wordInsertCommand("d:eq") })
		add(i18n.T("doc.dropdown.insertLatex"), func() { s.wordInsertCommand("d:eq") })
	case i18n.T("ribbon.toolbar.symbol"):
		for _, symbol := range []string{"©", "®", "™", "§", "°", "±", "×", "÷", "≤", "≥", "→", "★", "✓", "…"} {
			add(symbol, func() { e.Paste(symbol) })
		}
		add(i18n.T("ribbon.toolbar.date"), func() { e.Paste(time.Now().Format(i18n.T("word.insert.january22006"))) })
	case i18n.T("ribbon.toolbar.delete"):
		if s.ws.Active().RibbonTab != "ribbon.tab.tableTools" {
			return false
		}
		for _, command := range []struct{ label, key string }{{i18n.T("word.insert.deleteRows"), "row"}, {i18n.T("word.insert.deleteColumns"), "column"}, {i18n.T("word.insert.deleteTable"), "table"}} {
			add(command.label, func() { e.TableCommand(command.key) })
		}
	case i18n.T("ribbon.toolbar.shading"):
		for _, shade := range []struct{ name, color string }{{i18n.T("word.insert.noShading"), ""}, {i18n.T("word.appearance.lightBlue"), "dbeafe"}, {i18n.T("word.appearance.lightGreen"), "dcfce7"}, {i18n.T("word.appearance.lightYellow"), "fef3c7"}, {i18n.T("word.appearance.lightGray"), "f3f4f6"}} {
			add(shade.name, func() { e.EditTable(func(t *docx.Table, r, c int) { t.Rows[r].Cells[c].Shading = shade.color }) })
		}
		for i, alignment := range wordAlignLabels() {
			add(alignment, func() { e.FormatParagraphs(func(p *docx.ParaProps) { p.Align = docx.Align(wordAlign[i]) }) })
		}
		add(i18n.T("word.insert.allBorders"), func() { e.TableCommand("st-grid") })
		add(i18n.T("word.insert.noBorder"), func() {
			e.EditTable(func(t *docx.Table, _, _ int) {
				t.Props.Borders = map[string]docx.Border{"top": {Style: "nil"}, "right": {Style: "nil"}, "bottom": {Style: "nil"}, "left": {Style: "nil"}, "insideH": {Style: "nil"}, "insideV": {Style: "nil"}}
			})
		})
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Y+r.H+3))
	return true
}

func (s *Shell) drawWordInsertDialogs(c *ui.Context, v *wordDocument) {
	s.drawWordNoteSettings(c, v)
	s.drawWordTableConversion(c, v)
	s.drawWordCodeBlock(c, v)
	s.drawWordBarcode(c, v)
	s.drawWordCrop(c, v)
	s.drawWordEquation(c, v)
	s.drawWordCaption(c, v)
	s.drawWordReference(c, v)
	e, p := v.editor, &v.insert
	w := s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.insert.insertTable"), Width: 285, NoFooter: true, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			caption := i18n.T("word.insert.selectTheNumberOfRowsAndColumns")
			if p.hoverRows > 0 {
				caption = fmt.Sprintf(i18n.T("word.insert.rowsColumns"), p.hoverRows, p.hoverCols)
			}
			label(c, caption, 12, w.Ink2)
			for y := 1; y <= 7; y++ {
				ui.Row(c, func() {
					for x := 1; x <= 9; x++ {
						name := fmt.Sprintf(i18n.T("word.insert.rowsColumns"), y, x)
						box := ui.Div(c, uilayout.Size(24, 22)).Border(1, w.Line2).Radius(3)
						if y <= p.hoverRows && x <= p.hoverCols {
							box.Bg(w.AccentSoft)
						}
						hit := buttonHit(c, box, name, false, w.AccentSoft)
						if hit.Hovered() && (p.hoverRows != y || p.hoverCols != x) {
							p.hoverRows, p.hoverCols = y, x
							widget.Changed(c)
						}
						if hit.Clicked {
							e.InsertTable(y, x, true)
							p.tablePicker = false
							s.wordChanged(v)
							widget.Changed(c)
						}
					}
				}, uilayout.Gap(3))
			}
			if ui.Button(c, i18n.T("word.insert.insertTable2")).Clicked() {
				p.tablePicker, p.tableDialog = false, true
				p.colsSignal().Set(4)
				p.rowsSignal().Set(3)
				p.tableHeaderSignal().Set(true)
				widget.Changed(c)
			}
		}, uilayout.Gap(3), uilayout.Pad(14))
	}}, &p.tablePicker)
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.insert.insertTable"), Width: 380, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			label(c, i18n.T("word.insert.tableSize"), 13, w.Ink2)
			wordField(c, i18n.T("word.insert.numberOfColumns"), func() {
				ui.InputNumber(c, p.colsSignal()).A11yLabel(i18n.T("word.insert.numberOfColumns")).Min(1).Max(20).Step(1).Changed()
			})
			wordField(c, i18n.T("word.insert.numberOfRows"), func() {
				ui.InputNumber(c, p.rowsSignal()).A11yLabel(i18n.T("word.insert.numberOfRows")).Min(1).Max(60).Step(1).Changed()
			})
			ui.Checkbox(c, i18n.T("word.insert.useFirstRowAsHeader"), p.tableHeaderSignal()).Changed()
		}, uilayout.Gap(9), uilayout.Pad(16))
	}, OnOK: func() bool {
		e.InsertTable(int(p.rowsSignal().Peek()), int(p.colsSignal().Peek()), p.tableHeaderSignal().Peek())
		s.wordChanged(v)
		return true
	}}, &p.tableDialog)
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.headerFooter"), Width: 440, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			wordTextSignal(c, i18n.T("word.insert.content"), p.headerTextSignal())
			ui.Checkbox(c, i18n.T("word.insert.editFooter"), p.footerSignal()).Changed()
			ui.Checkbox(c, i18n.T("word.insert.differentFirstPage"), p.firstPageSignal()).Changed()
			ui.Checkbox(c, i18n.T("word.insert.insertPageNumber"), p.pageNumberSignal()).Changed()
		}, uilayout.Gap(9), uilayout.Pad(16))
	}, OnOK: func() bool {
		where := "default"
		if p.firstPageSignal().Peek() {
			where = "first"
			e.EditSections(func(sections []docx.Section) []docx.Section { sections[p.section].TitlePg = true; return sections })
		}
		if err := e.SetHeaderFooter(p.section, where, p.footerSignal().Peek(), p.headerTextSignal().Peek(), p.pageNumberSignal().Peek()); err != nil {
			widget.Toast(err.Error())
			return false
		}
		s.wordChanged(v)
		return true
	}}, &p.headerDialog)
	noteLabel := i18n.T("ribbon.toolbar.insertFootnote")
	if p.endnote {
		noteLabel = i18n.T("ribbon.toolbar.insertEndnote")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: noteLabel, Width: 440, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			wordTextValue(c, i18n.T("word.insert.content"), func() string { return p.noteText }, func(next string) { p.noteText = next })
		}, uilayout.Pad(16))
	}, OnOK: func() bool { e.InsertNote(p.endnote, p.noteText); s.wordChanged(v); return true }}, &p.noteDialog)
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.insert.insertLink"), Width: 450, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			wordTextValue(c, i18n.T("word.insert.textToDisplay"), func() string { return p.linkText }, func(next string) { p.linkText = next })
			wordTextValue(c, i18n.T("word.insert.address"), func() string { return p.link }, func(next string) { p.link = next })
		}, uilayout.Gap(9), uilayout.Pad(16))
	}, OnOK: func() bool {
		target := strings.TrimSpace(p.link)
		u, err := url.Parse(target)
		if err != nil || target == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto" && !strings.HasPrefix(target, "#")) {
			widget.Toast(i18n.T("word.insert.enterAWebEmailOrBookmarkAddress"))
			return false
		}
		title := p.linkText
		if title == "" {
			title = target
		}
		font := e.CurrentFont()
		font.Color, font.Underline = "2b6cf0", "single"
		e.InsertInline(e.Document.NewHyperlink(target, title, font))
		s.wordChanged(v)
		return true
	}}, &p.linkDialog)
	widget.Dialog(c, &widget.DialogSpec{Title: p.textMode, Width: 420, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			if p.textMode == i18n.T("doc.dropdown.multilineText") {
				ui.TextArea(c, formSignal(&p.textValue)).A11yLabel(i18n.T("word.insert.content")).Rows(5).Changed()
			} else {
				wordTextSignal(c, i18n.T("word.insert.content"), formSignal(&p.textValue))
			}
		}, uilayout.Pad(16))
	}, OnOK: func() bool {
		r := &docx.Run{Text: formSignal(&p.textValue).Peek(), Props: e.CurrentFont()}
		e.InsertInline(&docx.TextBox{
			WidthEMU: 210 * 12700, HeightEMU: 55 * 12700, OffsetXEMU: 170 * 12700,
			Vertical: p.textMode == i18n.T("word.insert.verticalTextBox"), Blocks: []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{r}}},
		})
		s.wordChanged(v)
		return true
	}}, &p.textDialog)
}

func (s *Shell) wordPointerObject(c *ui.Context, v *wordDocument, pageIndex int, page layout.Page, r geom.Rect, g wordPageGeometry, event input.Pointer) bool {
	e, p := v.editor, &v.insert
	point := event.Pos
	x, y := float64(point.X-r.X)/float64(g.scale), float64(point.Y-r.Y)/float64(g.scale)
	if event.Kind == input.Press && r.Contains(point) && event.Button == input.ButtonLeft {
		for _, b := range page.Body {
			if table, ok := b.(layout.TableBox); ok && wordContains(table.Frame, x, y) {
				for _, cell := range table.Cells {
					frame := cell.Bounds
					frame.X += table.Frame.X
					frame.Y += table.Frame.Y
					col := cell.Column + cell.ColumnSpan - 1
					if col < len(table.Table.Grid) && math.Abs(frame.X+frame.W-x) < 4 &&
						y >= frame.Y && y <= frame.Y+frame.H {
						if pos, ok := e.HitTest(pageIndex, frame.X+frame.W/2, y); ok {
							e.SetCaret(pos, false)
							p.drag = &wordObjectDrag{start: point, current: point, column: col, gridWidth: table.Table.Grid[col], scale: g.scale}
							widget.Changed(c)
							return true
						}
					}
				}
			}
			imageBox, ok := b.(layout.ImageBox)
			if !ok {
				if para, ok := b.(layout.ParaBox); ok {
					for _, im := range para.Images {
						im.Frame.X += para.X
						im.Frame.Y += para.Y
						if wordContains(im.Frame, x, y) {
							imageBox = im
							break
						}
					}
				}
			}
			if imageBox.Image != nil && wordContains(imageBox.Frame, x, y) {
				resize := imageBox.Image == p.image && x > imageBox.Frame.X+imageBox.Frame.W-11 && y > imageBox.Frame.Y+imageBox.Frame.H-11
				p.image = imageBox.Image
				p.drag = &wordObjectDrag{image: p.image, start: point, current: point, resize: resize, scale: g.scale}
				widget.Changed(c)
				return true
			}
		}
		p.image = nil
		if event.Clicks >= 2 {
			if y < page.Margins.Top || y > page.Size.H-page.Margins.Bottom && len(page.Footnotes) == 0 {
				s.openWordHeader(v, page.Section, y > page.Size.H-page.Margins.Bottom, false)
				p.headerDialog = false
				p.inlineHeader, p.inlineFocus, p.inlinePage = true, true, pageIndex
				widget.Changed(c)
				return true
			}
		}
	}
	drag := p.drag
	if drag == nil || event.Kind != input.Move && event.Kind != input.Release {
		return false
	}
	drag.current = point
	if event.Kind == input.Move {
		widget.Changed(c)
		return true
	}
	p.drag = nil
	dx, dy := float64(point.X-drag.start.X)/float64(drag.scale), float64(point.Y-drag.start.Y)/float64(drag.scale)
	if math.Abs(dx)+math.Abs(dy) < 1 {
		return true
	}
	if drag.image == nil {
		e.ResizeTableColumn(drag.column, drag.gridWidth+int(math.Round(dx*20)))
	} else {
		p.image = e.UpdateImage(drag.image, func(im *docx.Image) {
			if drag.resize {
				width := max(8*12700, im.WidthEMU+int64(dx*12700))
				im.HeightEMU = int64(float64(im.HeightEMU) * float64(width) / float64(max(1, im.WidthEMU)))
				im.WidthEMU = width
			} else {
				im.Floating = true
				if im.Wrap == "inline" || im.Wrap == "" {
					im.Wrap = "square"
				}
				im.OffsetXEMU += int64(dx * 12700)
				im.OffsetYEMU += int64(dy * 12700)
			}
		})
	}
	s.wordChanged(v)
	widget.Changed(c)
	return true
}

func wordContains(r layout.Rect, x, y float64) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

func (s *Shell) drawWordInlineHeader(c *ui.Context, v *wordDocument, i int, page layout.Page, g wordPageGeometry) {
	state := &v.insert
	if !state.inlineHeader || state.inlinePage != i {
		return
	}
	title := i18n.T("word.insert.editHeader")
	lines := page.Header
	y := page.Margins.Top / 2
	if state.footerSignal().Peek() {
		title = i18n.T("word.insert.editFooter")
		lines = page.Footer
		y = page.Size.H - page.Margins.Bottom/2 - 23
	}
	if len(lines) > 0 {
		y = lines[0].Bounds().Y - 8
	}
	x := g.x + float32(page.Margins.Left)*g.scale
	width := float32(page.Size.W-page.Margins.Left-page.Margins.Right) * g.scale
	ui.Row(c, func() {
		field := ui.Input(c, state.headerTextSignal()).A11yLabel(title).Layout(uilayout.Grow(1), uilayout.H(25))
		field.Changed()
		if state.inlineFocus {
			field.Focus()
			state.inlineFocus = false
		}
		c.ClaimEscape(field.ID())
		if c.EscapeAt(field.ID()) {
			state.inlineHeader = false
			widget.Changed(c)
			return
		}
		r, ok := c.RectOf(field.ID())
		if field.Submitted() || ok && c.PointerDownOutside(r) {
			if err := v.editor.SetHeaderFooter(state.section, "default", state.footerSignal().Peek(), state.headerTextSignal().Peek(), state.pageNumberSignal().Peek()); err != nil {
				widget.Toast(err.Error())
				return
			}
			state.inlineHeader = false
			s.wordChanged(v)
			widget.Changed(c)
		}
	}, uilayout.Abs(x, g.y+float32(y)*g.scale, uilayout.Unset, uilayout.Unset), uilayout.W(width))
}

func (s *Shell) wordJumpNote(v *wordDocument, anchor docview.NoteAnchor) {
	for i, page := range v.pages() {
		for _, note := range page.NoteLocations {
			if note.ID == anchor.ID && note.Endnote == anchor.Endnote {
				at := anchor.Pos
				v.insert.returnNote = &at
				v.jump, v.jumpPage, v.jumpOffset = true, i, float32(max(0, note.Frame.Y-200))
				return
			}
		}
	}
}

func (s *Shell) drawWordNoteLinks(c *ui.Context, v *wordDocument, page layout.Page, g wordPageGeometry, i int) {
	if v.editor == nil {
		return
	}
	for _, anchor := range v.editor.NoteAnchors() {
		current, rect, _, found := v.editor.VisualCaret(anchor.Pos)
		if !found || current != i {
			continue
		}
		rect = page.BodyDisplayRect(rect)
		title := i18n.T("word.insert.goToFootnote")
		if anchor.Endnote {
			title = i18n.T("word.insert.goToEndnote")
		}
		name := fmt.Sprintf("%s %d", title, anchor.ID)
		link := ui.Div(c, uilayout.Size(14, 14),
			uilayout.Abs(g.x+float32(rect.X)*g.scale, g.y+float32(rect.Y)*g.scale, uilayout.Unset, uilayout.Unset))
		if hit := buttonHit(c, link, name, false, s.palette().AccentSoft); hit.Clicked {
			s.wordJumpNote(v, anchor)
			widget.Changed(c)
		}
	}
	if v.insert.returnNote == nil {
		return
	}
	for _, note := range page.NoteLocations {
		frame := note.Frame
		link := ui.Div(c, uilayout.Size(18, 16),
			uilayout.Abs(g.x+float32(frame.X)*g.scale, g.y+float32(frame.Y)*g.scale, uilayout.Unset, uilayout.Unset))
		if hit := buttonHit(c, link, i18n.T("word.insert.backToBodyText"), false, s.palette().AccentSoft); hit.Clicked {
			at := *v.insert.returnNote
			v.insert.returnNote = nil
			s.revealWordSelection(v, docview.Selection{Anchor: at, Focus: at})
			widget.Changed(c)
		}
	}
}
