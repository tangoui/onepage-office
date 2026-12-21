package shell

import (
	"slices"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordEfficiencyMenu(c *ui.Context) []widget.MenuItem {
	v := s.activeDocument()
	hasTables := slices.ContainsFunc(v.editor.Document.Body, func(block docx.Block) bool {
		_, ok := block.(*docx.Table)
		return ok
	})
	return []widget.MenuItem{
		{Label: i18n.T("doc.dropdown.extractTables"), Disabled: !hasTables, Run: func() {
			book, err := wordTablesWorkbook(v.editor.Document)
			if err != nil {
				s.pdfDialogError(err)
				return
			}
			tab := s.ws.New(kind.XLS)
			tab.Payload, tab.Dirty = newXLSDocument(tab, book), true
			widget.Changed(c)
		}},
		{Label: i18n.T("doc.dropdown.correctionService"), Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("word.compare.compareDocuments"), Run: func() { s.run(c, "d:compare") }},
				{Label: i18n.T("ribbon.toolbar.spelling"), Run: func() { s.run(c, "d:spell") }},
			}
		}},
	}
}

func wordTablesWorkbook(doc *docx.Document) (*sheet.Workbook, error) {
	book := sheet.NewWorkbook()
	for i, rows := range doc.TableValues() {
		name := i18n.T("doc.dropdown.extractSheetName", "number", i+1)
		var setup sheet.Op = sheet.AddSheet{Name: name}
		if i == 0 {
			setup = sheet.RenameSheet{From: book.ActiveSheet().Name(), To: name}
		}
		values := make([][]sheet.Cell, len(rows))
		for r, row := range rows {
			values[r] = make([]sheet.Cell, len(row))
			for c, value := range row {
				if value != "" {
					values[r][c].Value = sheet.Value{Kind: sheet.String, Str: value}
				}
			}
		}
		if err := book.Do(setup, sheet.SetCells{Sheet: name, Cells: values}); err != nil {
			_ = book.Close()
			return nil, err
		}
	}
	return book, nil
}
