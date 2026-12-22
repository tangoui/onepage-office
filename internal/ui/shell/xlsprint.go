package shell

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	sysprint "github.com/tangoui/tango/sys/print"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

const (
	xlsPrintSheet = "sheet.print.printSheet"
	xlsPrintBook  = "sheet.print.printBook"
	xlsPrintRange = "sheet.print.printRange"
	xlsFitWidth   = "sheet.print.fitWidth"
	xlsFitHeight  = "sheet.print.fitHeight"
	xlsFitPage    = "sheet.print.fitPage"
	xlsNoFit      = "sheet.print.noFit"
	xlsA4         = "sheet.print.a4"
)

type xlsPrintView struct {
	open, busy                                        bool
	paperOverride, orientationOverride, scaleOverride bool
	rangeMode, scaling, orientation, paper, copies    string
	colour                                            string
	pages                                             []xlsPrintPage
	form                                              *ui.Signal[xlsPrintViewFormValues]
}

type xlsPrintViewFormValues struct {
	grid    bool
	headers bool
}

func (d *xlsPrintView) gridSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsPrintViewFormValues) *bool { return &v.grid })
}

func (d *xlsPrintView) headersSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsPrintViewFormValues) *bool { return &v.headers })
}

type xlsPrintTrack struct {
	index int
	size  float32
}

type xlsPrintPage struct {
	ws                  *sheet.Sheet
	book                *sheet.Workbook
	width, height       float32
	scale               float32
	left, top           float32
	grid, headers, gray bool
	rows, columns       []xlsPrintTrack
}

type xlsPageSetup struct {
	width, height            float32
	left, top, right, bottom float32
	scale                    float32
	fitRows, fitCols         int
	rowBreaks, columnBreaks  []int
	headers, grid, gray      bool
	centerX, centerY         bool
	overThenDown             bool
	titleRows, titleColumns  sheet.PrintTracks
}

func paginateXLS(ws *sheet.Sheet, rng sheet.Range, width, height float32, scaling string, headers bool) []xlsPrintPage {
	setup := xlsPageSetup{
		width: width, height: height, left: 46, right: 46, top: 46, bottom: 46,
		scale: 1, headers: headers, overThenDown: true,
	}
	if scaling == xlsFitWidth || scaling == xlsFitPage {
		setup.fitCols = 1
	}
	if scaling == xlsFitHeight || scaling == xlsFitPage {
		setup.fitRows = 1
	}
	return paginateXLSRegion(ws, rng, setup)
}

func paginateXLSRegion(ws *sheet.Sheet, rng sheet.Range, setup xlsPageSetup) []xlsPrintPage {
	top, left, bottom, right := rng.Limits()
	usableW, usableH := setup.width-setup.left-setup.right, setup.height-setup.top-setup.bottom
	if usableW <= 0 || usableH <= 0 {
		return nil
	}
	rows := make([]xlsPrintTrack, 0, bottom-top+1)
	cols := make([]xlsPrintTrack, 0, right-left+1)
	for col := left; col <= right; col++ {
		if size := xlsPrintColumnWidth(ws, col); !ws.Hidden(false, col) && size > 0 {
			cols = append(cols, xlsPrintTrack{col, size})
		}
	}
	for row := top; row <= bottom; row++ {
		if size := float32(ws.RowHeight(row) * 4 / 3); ws.RowVisible(row) && size > 0 {
			rows = append(rows, xlsPrintTrack{row, size})
		}
	}
	if len(rows) == 0 || len(cols) == 0 {
		return nil
	}
	var titleRows, titleCols []xlsPrintTrack
	for i := setup.titleRows.First - 1; i >= 0 && i < setup.titleRows.Last; i++ {
		if size := float32(ws.RowHeight(i) * 4 / 3); ws.RowVisible(i) && size > 0 {
			titleRows = append(titleRows, xlsPrintTrack{i, size})
		}
	}
	for i := setup.titleColumns.First - 1; i >= 0 && i < setup.titleColumns.Last; i++ {
		if size := xlsPrintColumnWidth(ws, i); !ws.Hidden(false, i) && size > 0 {
			titleCols = append(titleCols, xlsPrintTrack{i, size})
		}
	}
	if len(rows) > len(titleRows) {
		rows = slices.DeleteFunc(rows, func(track xlsPrintTrack) bool { return setup.titleRows.Contains(track.index) })
	} else {
		titleRows = nil
	}
	if len(cols) > len(titleCols) {
		cols = slices.DeleteFunc(cols, func(track xlsPrintTrack) bool { return setup.titleColumns.Contains(track.index) })
	} else {
		titleCols = nil
	}
	headW, headH := float32(0), float32(0)
	if setup.headers {
		headW, headH = 42, 25
	}
	scale := setup.scale
	if setup.fitCols > 0 {
		scale = min(scale, xlsFitScale(cols, usableW, headW+xlsTracksSize(titleCols), setup.fitCols))
	}
	if setup.fitRows > 0 {
		scale = min(scale, xlsFitScale(rows, usableH, headH+xlsTracksSize(titleRows), setup.fitRows))
	}
	rowPages := xlsPaginateAxis(rows, usableH/scale-headH-xlsTracksSize(titleRows), setup.rowBreaks)
	colPages := xlsPaginateAxis(cols, usableW/scale-headW-xlsTracksSize(titleCols), setup.columnBreaks)
	var pages []xlsPrintPage
	addPage := func(rs, cs []xlsPrintTrack) {
		rs = slices.Concat(titleRows, rs)
		cs = slices.Concat(titleCols, cs)
		x, y := setup.left, setup.top
		if setup.centerX {
			x += max(0, usableW-scale*(headW+xlsTracksSize(cs))) / 2
		}
		if setup.centerY {
			y += max(0, usableH-scale*(headH+xlsTracksSize(rs))) / 2
		}
		pages = append(pages, xlsPrintPage{
			ws: ws, width: setup.width, height: setup.height, scale: scale, left: x, top: y,
			rows: rs, columns: cs, grid: setup.grid, headers: setup.headers, gray: setup.gray,
		})
	}
	if setup.overThenDown {
		for _, rs := range rowPages {
			for _, cs := range colPages {
				addPage(rs, cs)
			}
		}
	} else {
		for _, cs := range colPages {
			for _, rs := range rowPages {
				addPage(rs, cs)
			}
		}
	}
	return pages
}

// OOXML column widths contain padding for stored widths. Absent columns use
// the default 8.43 characters plus five pixels of padding at 96 DPI.
func xlsPrintColumnWidth(ws *sheet.Sheet, col int) float32 {
	const digit = 7 // Maximum digit width for the standard 11 pt Calibri font.
	if width, ok := ws.StoredColWidth(col); ok {
		return float32(math.Floor((width + math.Floor(128.0/digit)/256) * digit))
	}
	return 64
}

func xlsTracksSize(tracks []xlsPrintTrack) (size float32) {
	for _, track := range tracks {
		size += track.size
	}
	return size
}

func xlsFitScale(tracks []xlsPrintTrack, usable, heading float32, pages int) float32 {
	if pages == 1 {
		return min(1, usable/(xlsTracksSize(tracks)+heading))
	}
	// Search the discrete packing boundary, since tracks cannot split across pages.
	low, high := float32(0), float32(1)
	for range 20 {
		scale := (low + high) / 2
		available := usable/scale - heading
		used, count := float32(0), 1
		for _, track := range tracks {
			if used > 0 && used+track.size > available+.01 {
				count++
				used = 0
			}
			used += track.size
		}
		if count <= pages {
			low = scale
		} else {
			high = scale
		}
	}
	return low
}

func xlsPaginateAxis(tracks []xlsPrintTrack, available float32, breaks []int) [][]xlsPrintTrack {
	var pages [][]xlsPrintTrack
	first, used := 0, float32(0)
	for i, track := range tracks {
		breakHere := false
		if len(breaks) > 0 && i > 0 {
			at, _ := slices.BinarySearch(breaks, tracks[i-1].index+1)
			breakHere = at < len(breaks) && breaks[at] <= track.index
		}
		if i > first && (breakHere || used+track.size > available+.01) {
			pages = append(pages, tracks[first:i])
			first, used = i, 0
		}
		used += track.size
	}
	if len(tracks) > 0 {
		pages = append(pages, tracks[first:])
	}
	return pages
}

func (x *xlsDocument) openPrint() {
	ws, _ := x.current()
	settings := ws.PrintSettings()
	x.printView = xlsPrintView{open: true, rangeMode: xlsPrintSheet, scaling: xlsNoFit, orientation: "word.view.portrait", paper: xlsA4, copies: "1", colour: "pdf.print.color", form: ui.NewSignal(xlsPrintViewFormValues{grid: settings.Grid, headers: settings.Headings})}
	v := &x.printView
	if settings.Landscape {
		v.orientation = "word.view.landscape"
	}
	switch settings.PaperSize {
	case 1:
		v.paper = "sheet.ribbon.letter"
	case 8:
		v.paper = "sheet.print.a329742Cm"
	case 13:
		v.paper = "sheet.print.b517625Cm"
	}
	if settings.Fit {
		switch {
		case settings.FitWidth == 1 && settings.FitHeight == 1:
			v.scaling = xlsFitPage
		case settings.FitWidth == 1 && settings.FitHeight == 0:
			v.scaling = xlsFitWidth
		case settings.FitWidth == 0 && settings.FitHeight == 1:
			v.scaling = xlsFitHeight
		}
	}
	if settings.BlackAndWhite {
		v.colour = "pdf.print.blackAndWhite"
	}
	x.refreshPrint()
}

func (x *xlsDocument) refreshPrint() {
	v := &x.printView
	ws, view := x.current()
	sheets := []*sheet.Sheet{ws}
	if v.rangeMode == xlsPrintBook {
		sheets = x.book.Sheets()
	}
	v.pages = v.pages[:0]
	for _, worksheet := range sheets {
		if !x.book.SheetVisible(worksheet.Name()) {
			continue
		}
		settings := worksheet.PrintSettings()
		if v.paperOverride {
			settings.PaperSize = map[string]int{
				xlsA4: 9, "sheet.print.a329742Cm": 8, "sheet.print.b517625Cm": 13, "sheet.ribbon.letter": 1,
			}[v.paper]
		}
		if v.orientationOverride {
			settings.Landscape = v.orientation == "word.view.landscape"
		}
		if v.scaleOverride {
			settings.Fit, settings.Scale = v.scaling != xlsNoFit, 100
			settings.FitWidth, settings.FitHeight = 0, 0
			if v.scaling == xlsFitWidth || v.scaling == xlsFitPage {
				settings.FitWidth = 1
			}
			if v.scaling == xlsFitHeight || v.scaling == xlsFitPage {
				settings.FitHeight = 1
			}
		}
		settings.Headings = v.headersSignal().Peek()
		regions := settings.Areas
		if v.rangeMode == xlsPrintRange {
			region := view.Primary()
			if region.End.Row == sheet.MaxRows-1 || region.End.Col == sheet.MaxCols-1 {
				rows, cols := worksheet.Bounds()
				region.End.Row = max(region.Start.Row, min(region.End.Row, rows-1))
				region.End.Col = max(region.Start.Col, min(region.End.Col, cols-1))
			}
			regions = []sheet.Range{region}
		} else if len(regions) == 0 {
			rows, cols := worksheet.Bounds()
			if rows == 0 || cols == 0 {
				continue
			}
			regions = []sheet.Range{xlsRange(0, 0, rows-1, cols-1)}
		}
		for _, region := range regions {
			for _, page := range paginateXLSRegion(worksheet, region, xlsFidelityPageSetup(settings)) {
				page.book = x.book
				v.pages = append(v.pages, page)
			}
		}
	}
}

func localizedChoices(keys ...string) []ui.Option {
	options := make([]ui.Option, len(keys))
	for i, key := range keys {
		options[i] = ui.Option{Label: i18n.T(key), Value: key}
	}
	return options
}

func (s *Shell) drawXLSPrint(c *ui.Context, x *xlsDocument) {
	p := s.palette()
	v := &x.printView
	ui.StackBox(c, func() {
		ui.Row(c, func() {
			ui.Scroll(c, func() {
				ui.Row(c, func() { s.symbol(c, "print", 18, p.Ink); label(c, i18n.T("shell.commands.print"), 16, p.Ink).Strong() }, layout.Gap(8), layout.Middle())
				label(c, i18n.T("pdf.print.printer"), 12, p.Ink3)
				label(c, i18n.T("pdf.print.selectInTheSystemPrintDialog"), 13, p.Ink)
				s.xlsFieldValue(c, i18n.T("pdf.print.copies"), func() string { return v.copies }, func(next string) { v.copies = next }, nil)
				pdfDeskTitle(c, i18n.T("pdf.print.layout"), p)
				s.pdfPropertySelect(c, i18n.T("pdf.print.range"), v.rangeMode, localizedChoices(xlsPrintSheet, xlsPrintBook, xlsPrintRange), func(value string) { v.rangeMode = value; x.refreshPrint() })
				if ui.Checkbox(c, i18n.T("ribbon.toolbar.gridlines"), v.gridSignal()).Changed() {
					widget.Changed(c)
				}
				if ui.Checkbox(c, i18n.T("shell.properties.title"), v.headersSignal()).Changed() {
					x.refreshPrint()
				}
				pdfDeskTitle(c, i18n.T("word.view.paper"), p)
				s.pdfPropertySelect(c, i18n.T("word.view.orientation"), v.orientation, localizedChoices("word.view.portrait", "word.view.landscape"), func(value string) { v.orientation = value; v.orientationOverride = true; x.refreshPrint() })
				s.pdfPropertySelect(c, i18n.T("word.view.paper"), v.paper, localizedChoices(xlsA4, "sheet.print.a329742Cm", "sheet.print.b517625Cm", "sheet.ribbon.letter"), func(value string) { v.paper = value; v.paperOverride = true; x.refreshPrint() })
				s.pdfPropertySelect(c, i18n.T("ribbon.toolbar.zoom2"), v.scaling, localizedChoices(xlsNoFit, xlsFitPage, xlsFitWidth, xlsFitHeight), func(value string) { v.scaling = value; v.scaleOverride = true; x.refreshPrint() })
				s.pdfPropertySelect(c, i18n.T("word.appearance.color"), v.colour, localizedChoices("pdf.print.color", "pdf.print.blackAndWhite"), func(value string) { v.colour = value })
				ui.Row(c, func() {
					if s.xlsDialogButton(c, i18n.T("pdf.print.cancel"), false, false) {
						v.open = false
						widget.Changed(c)
					}
					if s.xlsDialogButton(c, i18n.T("shell.commands.print"), true, v.busy || len(v.pages) == 0 || x.calculating) {
						s.dispatchXLSPrint(x)
						widget.Changed(c)
					}
				}, layout.Gap(8))
			}, layout.W(299), layout.Shrink(0), layout.PadVH(16, 18), layout.Gap(12)).Bg(p.Panel)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Scroll(c, func() {
				for i, page := range v.pages {
					if i == 5 {
						label(c, fmt.Sprintf(i18n.T("pdf.print.theOtherPagesWillAlsoBePrinted"), len(v.pages)-i), 13, p.Ink3)
						break
					}
					maxW := float32(420)
					if page.width > page.height {
						maxW = 560
					}
					ui.Key(c, i, func() {
						ui.Div(c, layout.Size(maxW, maxW*page.height/page.width), layout.Shrink(0)).
							Bg(p.Paper).Shadow(paperShadow()).Paint(func(l *paint.List, r geom.Rect) {
							paintXLSPrintPage(c, l, r, page, v.gridSignal().Peek(), v.headersSignal().Peek(), v.colour == "pdf.print.blackAndWhite")
						})
					})
				}
				if len(v.pages) == 0 {
					label(c, i18n.T("word.print.thereAreNoPagesToPrint"), 13, p.Ink3)
				}
			}, layout.Grow(1), layout.MinW(0), layout.Pad(26), layout.Gap(18), layout.AlignItems(layout.AlignCenter)).Bg(p.Desk)
		}, layout.Fill(), layout.Stretch())
		ui.Row(c, func() {
			label(c, fmt.Sprintf(i18n.T("sheet.print.pagesTotal"), len(v.pages), i18n.T(v.colour)), 12, p.Ink2)
		},
			layout.Abs(layout.Unset, layout.Unset, 16, 12), layout.PadVH(4, 8)).Bg(p.Panel).Radius(8)
	}, layout.Grow(1), layout.MinH(0)).Bg(p.App)
}

func paintXLSPrintPage(c *ui.Context, l *paint.List, r geom.Rect, page xlsPrintPage, grid, headers, gray bool) {
	p := theme.Light()
	factor := r.W / page.width
	settings := page.ws.PrintSettings()
	l.Clip(r, geom.Rad(0))
	headerStyle := c.TextStyle(12*factor, text.Regular)
	if settings.Header != "" {
		drawXLSPrintCaption(c, l, r, r.Y+12*factor, settings.Header, headerStyle, p.PaperInk)
	}
	if settings.Footer != "" {
		drawXLSPrintCaption(c, l, r, r.Bottom()-24*factor, settings.Footer, headerStyle, p.PaperInk)
	}
	l.Pop()
	paintXLSPrintCells(c, l, r, page, grid, headers, gray)
}

func paintXLSPrintCells(c *ui.Context, l *paint.List, r geom.Rect, page xlsPrintPage, grid, headers, gray bool) {
	p := theme.Light()
	factor := r.W / page.width
	l.Clip(r, geom.Rad(0))
	l.Transform(geom.Translate(r.X+page.left*factor, r.Y+page.top*factor).Mul(geom.Scale(factor*page.scale, factor*page.scale)))
	x0, y0 := float32(0), float32(0)
	if headers {
		x0, y0 = 42, 25
	}
	st := c.TextStyle(11*4.0/3, text.Regular)
	x, y := x0, y0
	for _, col := range page.columns {
		if headers {
			name, _ := excelize.ColumnNumberToName(col.index + 1)
			head := geom.R(x, 0, col.size, y0)
			l.Fill(head, geom.Rad(0), p.Panel2)
			l.Stroke(head, geom.Rad(0), 1, p.Line)
			xlsGridText(c, l, name, head, "center", "center", st, p.Ink2, false, false, false)
		}
		x += col.size
	}
	merges := page.ws.Merges()
	type cellBorder struct {
		r     geom.Rect
		sides [4]sheet.BorderSide
	}
	var borders []cellBorder
	for _, row := range page.rows {
		if headers {
			head := geom.R(0, y, x0, row.size)
			l.Fill(head, geom.Rad(0), p.Panel2)
			l.Stroke(head, geom.Rad(0), 1, p.Line)
			xlsGridText(c, l, strconv.Itoa(row.index+1), head, "center", "center", st, p.Ink2, false, false, false)
		}
		x = x0
		for ci, col := range page.columns {
			cell := page.ws.Cell(row.index, col.index)
			rect := geom.R(x, y, col.size, row.size)
			x += col.size
			skip := false
			for _, merge := range merges {
				top, left, bottom, right := merge.Limits()
				if row.index < top || row.index > bottom || col.index < left || col.index > right {
					continue
				}
				if row.index != top || col.index != left {
					skip = true
					break
				}
				for _, next := range page.columns[ci+1:] {
					if next.index > right {
						break
					}
					rect.W += next.size
				}
				for _, next := range page.rows {
					if next.index > top && next.index <= bottom {
						rect.H += next.size
					}
				}
				break
			}
			if skip {
				continue
			}
			style := sheet.Style{}
			if page.book != nil {
				style = page.book.Style(cell.StyleID)
			}
			ink := p.PaperInk
			if !gray {
				ink = xlsColor(style.Font.Color, ink)
				if style.Fill != "" {
					l.Fill(rect, geom.Rad(0), xlsColor(style.Fill, p.Paper))
				}
			}
			if grid {
				l.Stroke(rect, geom.Rad(0), 1, p.Line)
			}
			if style.Border != ([4]sheet.BorderSide{}) {
				borders = append(borders, cellBorder{rect, style.Border})
			}
			font := st
			if style.Font.Bold {
				font.Weight = text.Semibold
			}
			if style.Font.Size > 0 {
				font.Size = float32(style.Font.Size * 4 / 3)
			}
			align := style.HAlign
			if align == "" && cell.Value.Kind == sheet.Number {
				align = "right"
			}
			value := xlsDisplay(cell.Value, style.NumFmt)
			if value != "" {
				font, _ = xlsDocumentFont(font, style.Font, value)
				vertical := style.VAlign
				if vertical == "" {
					vertical = "bottom"
				}
				xlsGridText(c, l, value, rect.Inset(geom.VH(0, 2)), align, vertical, font, ink, style.Wrap, style.Font.Underline != "", style.Font.Strike)
			}
		}
		y += row.size
	}
	for _, border := range borders {
		drawXLSPrintBorders(l, border.r, border.sides, gray)
	}
	l.Pop()
	l.Pop()
}

func drawXLSPrintCaption(c *ui.Context, l *paint.List, r geom.Rect, y float32, title string, style text.Style, ink color.NRGBA) {
	align := "center"
	if strings.HasPrefix(title, "&L") {
		align = "left"
	} else if strings.HasPrefix(title, "&R") {
		align = "right"
	}
	if strings.HasPrefix(title, "&L") || strings.HasPrefix(title, "&C") || strings.HasPrefix(title, "&R") {
		title = title[2:]
	}
	title = strings.ReplaceAll(title, "&&", "&")
	xlsGridText(c, l, title, geom.R(r.X+12, y, max(1, r.W-24), style.Size*1.5), align, "center", style, ink, false, false, false)
}

func drawXLSPrintBorders(l *paint.List, r geom.Rect, sides [4]sheet.BorderSide, gray bool) {
	edges := [4][2]geom.Point{
		{geom.Pt(r.X, r.Y), geom.Pt(r.X, r.Bottom())},
		{geom.Pt(r.Right(), r.Y), geom.Pt(r.Right(), r.Bottom())},
		{geom.Pt(r.X, r.Y), geom.Pt(r.Right(), r.Y)},
		{geom.Pt(r.X, r.Bottom()), geom.Pt(r.Right(), r.Bottom())},
	}
	for i, border := range sides {
		if border.Style == 0 {
			continue
		}
		ink := color.NRGBA{A: 255}
		if !gray {
			ink = xlsColor(border.Color, ink)
		}
		width := float32(1)
		switch border.Style {
		case 2, 8, 10, 12:
			width = 2
		case 5:
			width = 3
		case 7:
			width = .5
		}
		edge := edges[i]
		l.Line(edge[0], edge[1], width, ink)
	}
}

func makeXLSPrintPDF(pages []xlsPrintPage, grid, headers, gray bool) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New(i18n.T("word.print.thereAreNoPagesToPrint"))
	}
	renders := make([]image.Image, 0, len(pages))
	for _, page := range pages {
		driver := ui.NewDriver(func(c *ui.Context) {
			ui.Div(c, layout.Fill()).Bg(color.NRGBA{R: 255, G: 255, B: 255, A: 255}).
				Paint(func(l *paint.List, r geom.Rect) { paintXLSPrintPage(c, l, r, page, grid, headers, gray) })
		}, ui.DriverOptions{Width: page.width, Height: page.height, Theme: NewTangoTheme(false, nil)})
		renders = append(renders, driver.Settle())
		driver.Runner().Close()
	}
	return sysprint.ImagePDF(renders...)
}

func (s *Shell) dispatchXLSPrint(x *xlsDocument) {
	v := &x.printView
	copies, err := strconv.Atoi(v.copies)
	if err != nil || copies < 1 || copies > 999 {
		widget.Toast(i18n.T("word.print.enterAValueFrom1To999Copies"))
		return
	}
	if s.pdf.print == nil {
		widget.Toast(i18n.T("pdf.print.printingIsnTSupportedOnThisSystemYet"))
		return
	}
	v.busy = true
	data, err := makeXLSPrintPDF(v.pages, v.gridSignal().Peek(), v.headersSignal().Peek(), v.colour == "pdf.print.blackAndWhite")
	if err == nil {
		err = s.pdf.print(data, copies)
	}
	v.busy = false
	if err == nil {
		v.open = false
	} else if !errors.Is(err, sysprint.ErrCanceled) {
		xlsToast(err)
	}
}
