package shell

import (
	"context"
	"fmt"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/spelling"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

type officeProofing struct {
	title, empty string
	open         bool
	results      []proofingResult
}

type proofingResult struct {
	location, text string
	jump           func()
}

const proofingLimit = 500

func (s *Shell) registerOfficeProofing(add func(command.Command)) {
	xls := func() bool { return s.xlsReady() && !s.activeXLS().calculating }
	spell := i18n.T("ribbon.toolbar.spelling")
	add(command.Command{ID: "x:spell", Label: spell, Enabled: xls, Run: func(string) {
		x := s.activeXLS()
		if x.review.skipProofing {
			widget.Toast(i18n.T("sheet.dropdown.skipProofing"))
			return
		}
		results := checkWorkbookSpelling(x.book)
		for i := range results {
			r := &results[i]
			name, at := r.sheet, r.at
			r.result.jump = func() {
				if err := x.switchSheet(name); err != nil {
					xlsToast(err)
					return
				}
				ws, view := x.current()
				view.Select(ws, at.Row, at.Col, sheetview.Cell, false, false)
			}
		}
		s.openWorkbookProofing(spell, i18n.T("word.spelling.noMoreSpellingIssuesFound"), results)
	}})
	add(command.Command{ID: "x:compare-files", Label: i18n.T("ribbon.toolbar.compareFiles"), Enabled: xls, Run: func(string) {
		s.compareWorkbook(s.activeXLS())
	}})
}

type workbookProofingResult struct {
	result proofingResult
	sheet  string
	at     sheet.Ref
}

var workbookCells = sheet.Range{End: sheet.Ref{Row: sheet.MaxRows - 1, Col: sheet.MaxCols - 1}}

func cellProofingResult(name string, row, col int, value string) workbookProofingResult {
	at := sheet.Ref{Row: row, Col: col}
	return workbookProofingResult{sheet: name, at: at,
		result: proofingResult{location: name + " · " + sheet.FormatRef(at), text: value}}
}

func checkWorkbookSpelling(book *sheet.Workbook) []workbookProofingResult {
	var results []workbookProofingResult
	for _, ws := range book.Sheets() {
		ws.Iter(workbookCells, func(row, col int, cell sheet.Cell) bool {
			if cell.Formula == "" && cell.Value.Kind == sheet.String {
				for _, issue := range spelling.Check(cell.Value.Str) {
					results = append(results, cellProofingResult(ws.Name(), row, col, issue.Word))
					if len(results) == proofingLimit {
						return false
					}
				}
			}
			return true
		})
		if len(results) == proofingLimit {
			break
		}
	}
	return results
}

func (s *Shell) compareWorkbook(x *xlsDocument) {
	if s.opener == nil || x.edit != nil {
		return
	}
	paths, err := s.opener(kind.XLS)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	before, err := loadSheetFile(context.Background(), paths[0])
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	defer before.Close()
	s.openWorkbookProofing(i18n.T("ribbon.toolbar.compareFiles"), i18n.T("sheet.compare.noDifferences"), compareWorkbookCells(before, x.book))
}

func compareWorkbookCells(before, after *sheet.Workbook) []workbookProofingResult {
	var names []string
	for _, book := range []*sheet.Workbook{before, after} {
		for _, ws := range book.Sheets() {
			if !slices.Contains(names, ws.Name()) {
				names = append(names, ws.Name())
			}
		}
	}
	cellText := func(c sheet.Cell) string {
		if c.Formula != "" {
			return "=" + c.Formula
		}
		return xlsDisplay(c.Value, "")
	}
	var results []workbookProofingResult
	for _, name := range names {
		old, current := before.Sheet(name), after.Sheet(name)
		if old == nil || current == nil {
			key := "sheet.compare.added"
			if current == nil {
				key = "sheet.compare.removed"
			}
			results = append(results, workbookProofingResult{result: proofingResult{location: name, text: i18n.T(key)}})
		} else {
			same := func(a, b sheet.Cell) bool {
				return a.Formula == b.Formula && (a.Formula != "" || a.Value == b.Value)
			}
			report := func(row, col int, a, b sheet.Cell) bool {
				results = append(results, cellProofingResult(name, row, col, fmt.Sprintf("%s → %s", cellText(a), cellText(b))))
				return len(results) < proofingLimit
			}
			old.Iter(workbookCells, func(row, col int, cell sheet.Cell) bool {
				n := current.Cell(row, col)
				return same(cell, n) || report(row, col, cell, n)
			})
			if len(results) < proofingLimit {
				current.Iter(workbookCells, func(row, col int, cell sheet.Cell) bool {
					m := old.Cell(row, col)
					return m.Formula != "" || m.Value.Kind != sheet.Empty || report(row, col, m, cell)
				})
			}
		}
		if len(results) == proofingLimit {
			break
		}
	}
	return results
}

func (s *Shell) openWorkbookProofing(title, empty string, results []workbookProofingResult) {
	s.proofing = officeProofing{title: title, empty: empty, open: true}
	for _, result := range results {
		s.proofing.results = append(s.proofing.results, result.result)
	}
}

func (s *Shell) drawOfficeProofing(c *ui.Context) {
	d := &s.proofing
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: d.title, Width: 480, Centered: true, NoCancel: true,
		OK: i18n.T("shell.commands.close"), Body: func(c *ui.Context, _ int) {
			if len(d.results) == 0 {
				label(c, d.empty, 13, s.palette().Ink2).Layout(layout.Pad(16))
				return
			}
			ui.Scroll(c, func() {
				for _, result := range d.results {
					title := result.location + "  " + result.text
					if result.jump == nil {
						label(c, title, 13, s.palette().Ink2).Ellipsis()
					} else if ui.Button(c, title).AutoInsertSpace(false).Clicked() {
						result.jump()
						d.open = false
						widget.Changed(c)
					}
				}
			}, layout.H(min(360, float32(34*len(d.results)))), layout.Pad(12), layout.Gap(4))
		},
	}, &d.open)
}
