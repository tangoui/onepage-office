package shell

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfPagesDialog struct {
	deleteOpen, extractOpen bool
	pages                   []int
	form                    *ui.Signal[pdfPagesDialogFormValues]
}

type pdfPagesDialogFormValues struct {
	rangeText string
	remove    bool
	separate  bool
}

func (d *pdfPagesDialog) rangeTextSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfPagesDialogFormValues) *string { return &v.rangeText })
}

func (d *pdfPagesDialog) removeSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pdfPagesDialogFormValues) *bool { return &v.remove })
}

func (d *pdfPagesDialog) separateSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pdfPagesDialogFormValues) *bool { return &v.separate })
}

func parsePDFRange(input string, count int) []int {
	var pages []int
	seen := make(map[int]bool)
	for _, part := range strings.FieldsFunc(input, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '，' }) {
		start, end, hasRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(start)
		if err != nil || !decimalDigits(start) {
			continue
		}
		b := a
		if hasRange {
			b, err = strconv.Atoi(end)
			if err != nil || !decimalDigits(end) {
				continue
			}
		}
		for page := max(1, min(a, b)); page <= min(count, max(a, b)); page++ {
			if !seen[page] {
				seen[page] = true
				pages = append(pages, page)
			}
		}
	}
	slices.Sort(pages)
	return pages
}

func decimalDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (s *Shell) registerPDFPages(add func(command.Command)) {
	for _, entry := range []struct {
		id, title string
		run       func(*pdfDocument)
	}{
		{"blank", i18n.T("pdf.pages.insertBlankPage"), s.insertPDFBlank}, {"del", i18n.T("ribbon.toolbar.deletePages"), s.confirmPDFDelete}, {"extract", i18n.T("ribbon.toolbar.extractPages"), s.openPDFExtract},
		{"rotr", i18n.T("pdf.pages.rotateRight"), func(v *pdfDocument) { s.rotatePDFPages(v, 90) }}, {"rotl", i18n.T("pdf.pages.rotateLeft"), func(v *pdfDocument) { s.rotatePDFPages(v, -90) }},
		{"up", i18n.T("ribbon.toolbar.moveUp"), func(v *pdfDocument) { s.shiftPDFPages(v, -1) }}, {"down", i18n.T("ribbon.toolbar.moveDown"), func(v *pdfDocument) { s.shiftPDFPages(v, 1) }},
		{"dup", i18n.T("pdf.pages.duplicatePage"), s.duplicatePDFPages},
	} {
		add(command.Command{ID: "pd:pg:" + entry.id, Label: entry.title, Enabled: s.pdfEditable, Run: func(string) { entry.run(s.activePDF()) }})
	}
	for _, entry := range []struct {
		count int
		key   string
	}{{2, "pdf.dropdown.layoutTwo"}, {4, "pdf.dropdown.layoutFour"}} {
		add(command.Command{ID: fmt.Sprintf("pd:layout:%d", entry.count), Label: i18n.T(entry.key), Enabled: s.pdfEditable, Run: func(string) {
			v := s.activePDF()
			s.applyPDFPageOp(v, v.Session.LayoutPages(entry.count))
		}})
	}
}

func (s *Shell) travelPDF(v *pdfDocument, redo bool) {
	work, message := v.Session.Undo, i18n.T("pdf.pages.nothingToUndo")
	if redo {
		work, message = v.Session.Redo, i18n.T("pdf.pages.nothingToRedo")
	}
	if !work() {
		widget.Toast(message)
		return
	}
	s.applyPDFPageOp(v, nil)
}

func (s *Shell) confirmPDFDelete(v *pdfDocument) {
	pages := v.SelectedPages()
	if len(pages) >= len(v.Sizes) {
		widget.Toast(i18n.T("pdfview.youCanTDeleteAllPages"))
		return
	}
	v.pagesDialog.pages, v.pagesDialog.deleteOpen = pages, true
}

func (s *Shell) openPDFExtract(v *pdfDocument) {
	pages := v.SelectedPages()
	parts := make([]string, len(pages))
	for i, p := range pages {
		parts[i] = strconv.Itoa(p)
	}
	v.pagesDialog = pdfPagesDialog{extractOpen: true, form: ui.NewSignal(pdfPagesDialogFormValues{rangeText: strings.Join(parts, ",")})}
}

func (s *Shell) drawPDFPageDialogs(c *ui.Context, v *pdfDocument) {
	d := &v.pagesDialog
	if d.deleteOpen {
		what := fmt.Sprintf(i18n.T("pdf.pages"), len(d.pages))
		if len(d.pages) == 1 {
			what = fmt.Sprintf(i18n.T("pdf.pages.page"), d.pages[0])
		}
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.deletePages"), Width: 420, Centered: true, OK: i18n.T("ribbon.toolbar.delete"),
			Body: func(c *ui.Context, _ int) {
				label(c, i18n.T("pdf.pages.delete")+what+i18n.T("pdf.pages.youCanUndoThis"), 13, s.palette().Ink).Layout(layout.Pad(16))
			},
			OnOK: func() bool { s.applyPDFPageOp(v, v.Session.DeletePages(d.pages)); return true }}, &d.deleteOpen)
	}
	if d.extractOpen {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.extractPages"), Width: 420, OK: i18n.T("pdf.pages.extract"), Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, i18n.T("pdf.convert.pageRange"), 13, s.palette().Ink2).Layout(layout.W(75))
					ui.Input(c, d.rangeTextSignal()).A11yLabel(i18n.T("pdf.convert.pageRange")).Layout(layout.Grow(1)).Changed()
				}, layout.Middle())
				label(c, fmt.Sprintf(i18n.T("pdf.pages.forExample135PagesTotal"), len(v.Sizes)), 12, s.palette().Ink3)
				ui.Checkbox(c, i18n.T("pdf.pages.deleteTheExtractedPagesFromTheOriginal"), d.removeSignal()).Changed()
				ui.Checkbox(c, i18n.T("pdf.pages.saveEachPageAsASeparateFile"), d.separateSignal()).Changed()
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			pages := parsePDFRange(d.rangeTextSignal().Peek(), len(v.Sizes))
			if len(pages) == 0 {
				widget.Toast(i18n.T("pdf.annot.invalidPageRange"))
				return false
			}
			if d.removeSignal().Peek() && len(pages) == len(v.Sizes) {
				widget.Toast(i18n.T("pdfview.youCanTDeleteAllPages"))
				return false
			}
			if s.pdf.output == nil {
				return false
			}
			path := s.ws.Active().Path
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + i18n.T("pdf.pages.extractedPdf")
			out, err := s.pdf.output(i18n.T("ribbon.toolbar.extractPages"), name, d.separateSignal().Peek())
			if err != nil {
				s.pdfDialogError(err)
				return false
			}
			if samePDFPath(out, path) {
				widget.Toast(i18n.T("shell.ofd.chooseADifferentSaveLocation"))
				return false
			}
			if err := v.Session.Extract(pages, out, d.separateSignal().Peek()); err != nil {
				widget.Toast(err.Error())
				return false
			}
			if d.removeSignal().Peek() {
				s.applyPDFPageOp(v, v.Session.DeletePages(pages))
			}
			widget.Toast(fmt.Sprintf(i18n.T("pdf.pages.extractedPages"), len(pages)))
			return true
		}}, &d.extractOpen)
	}
}

func samePDFPath(x, y string) bool {
	a, errA := filepath.Abs(x)
	b, errB := filepath.Abs(y)
	return errA == nil && errB == nil && a == b
}

func (s *Shell) shiftPDFPages(v *pdfDocument, direction int) {
	pages := v.SelectedPages()
	before := max(1, pages[0]-1)
	if direction > 0 {
		before = min(len(v.Sizes)+1, pages[len(pages)-1]+2)
	}
	s.applyPDFPageOp(v, v.Session.Move(pages, before))
}

func (s *Shell) duplicatePDFPages(v *pdfDocument) {
	pages := v.SelectedPages()
	s.applyPDFPageOp(v, v.Session.Duplicate(pages))
}

func (s *Shell) pdfPageRibbonMenu(v *pdfDocument, title string) []widget.MenuItem {
	if title == i18n.T("ribbon.toolbar.rotate") {
		return []widget.MenuItem{{Label: i18n.T("pdf.pages.rotateRight90"), Icon: "rotate", Run: func() { s.rotatePDFPages(v, 90) }},
			{Label: i18n.T("pdf.pages.rotateLeft90"), Run: func() { s.rotatePDFPages(v, -90) }}, {Separator: true},
			{Label: i18n.T("pdf.pages.rotateAllPages"), Run: func() {
				pages := make([]int, len(v.Sizes))
				for i := range pages {
					pages[i] = i + 1
				}
				s.applyPDFPageOp(v, v.Session.Rotate(pages, 90))
			}},
		}
	}
	source := pdfImportSources[0]
	return []widget.MenuItem{
		{Label: i18n.T("pdf.pages.blankPage"), Icon: "inspage", Run: func() { s.insertPDFBlank(v) }},
		{Label: i18n.T(source.label), Icon: "open", Disabled: s.pdf.pickPageImport == nil, Run: func() { s.pickPDFPages(v, source) }},
		{Separator: true},
		{Label: i18n.T("pdf.pages.duplicateCurrentPage"), Icon: "dup", Run: func() { s.duplicatePDFPages(v) }},
		{Label: i18n.T("pdf.pages.insertFromFile"), Icon: "open", Run: func() { s.insertPDFFile(v) }},
		{Label: i18n.T("pdf.pages.fromScanner"), Stage: "M5"},
	}
}

func (s *Shell) insertPDFFile(v *pdfDocument) {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	pages := v.SelectedPages()
	s.applyPDFPageOp(v, v.Session.InsertFiles(pages[len(pages)-1], paths))
}
