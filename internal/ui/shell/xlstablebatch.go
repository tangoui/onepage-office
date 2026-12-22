package shell

import (
	"context"
	"errors"
	"strings"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsTableBatchDialog struct {
	key, sheetName, region, column, name string
	sheets                               []string
	selected                             []*ui.Signal[bool]
	form                                 *ui.Signal[xlsTableBatchDialogFormValues]
}

type xlsTableBatchDialogFormValues struct {
	open   bool
	header bool
}

func (d *xlsTableBatchDialog) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsTableBatchDialogFormValues) *bool { return &v.open })
}

func (d *xlsTableBatchDialog) headerSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsTableBatchDialogFormValues) *bool { return &v.header })
}

func (s *Shell) xlsTableBatchMenu(x *xlsDocument, title string) []widget.MenuItem {
	entry := func(key, icon string) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon,
			Disabled: key == "sheet.dropdown.splitWorkbook" && s.pdf.output == nil,
			Run:      func() { x.openXLSTableBatch(key) },
		}
	}
	switch title {
	case i18n.T("sheet.dropdown.splitTables"):
		return []widget.MenuItem{entry("sheet.dropdown.splitWorksheet", "cols"), entry("sheet.dropdown.splitWorkbook", "save")}
	case i18n.T("sheet.dropdown.mergeTables"):
		return []widget.MenuItem{entry("sheet.dropdown.mergeWorksheets", "merge"), entry("sheet.dropdown.mergeRanges", "grid")}
	}
	return nil
}

func (x *xlsDocument) openXLSTableBatch(key string) {
	ws, view := x.current()
	d := xlsTableBatchDialog{key: key, sheetName: ws.Name(), region: xlsAdvancedRange(x.dataRegion()), column: sheet.FormatRef(sheet.Ref{Col: view.Active().Col}), name: i18n.T("sheet.dropdown.batchName"), form: ui.NewSignal(xlsTableBatchDialogFormValues{open: true, header: true})}
	for _, name := range x.sheetNames() {
		d.sheets = append(d.sheets, name)
		d.selected = append(d.selected, ui.NewSignal(true))
	}
	x.tableBatch = d
}

func (s *Shell) drawXLSTableBatch(c *ui.Context, x *xlsDocument) {
	d := &x.tableBatch
	if !d.openSignal().Get(c) {
		return
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T(d.key), 470, func() {
		ui.Column(c, func() {
			if d.key != "sheet.dropdown.splitWorkbook" {
				label(c, i18n.T("sheet.dropdown.batchValues"), 13, s.palette().Ink2)
			}
			if d.key == "sheet.dropdown.splitWorksheet" || d.key == "sheet.dropdown.mergeRanges" {
				s.xlsFieldValue(c, i18n.T("sheet.advanced.dataRange"), func() string { return d.region }, func(next string) { d.region = next }, nil)
			}
			if d.key == "sheet.dropdown.splitWorksheet" {
				s.xlsFieldValue(c, i18n.T("sheet.dropdown.splitColumn"), func() string { return d.column }, func(next string) { d.column = next }, nil)
				ui.Checkbox(c, i18n.T("sheet.data.myDataHasHeaders"), d.headerSignal()).Changed()
				return
			}
			if d.key != "sheet.dropdown.splitWorkbook" {
				s.xlsFieldValue(c, i18n.T("sheet.advanced.newWorksheet"), func() string { return d.name }, func(next string) { d.name = next }, nil)
			}
			s.xlsDialogSection(c, i18n.T("sheet.dropdown.batchSelectSheets"))
			ui.Scroll(c, func() {
				for i, name := range d.sheets {
					ui.Key(c, name, func() {
						ui.Checkbox(c, name, d.selected[i]).Changed()
					})
				}
			}, layout.H(min(170, 28*float32(len(d.sheets))+4)), layout.Gap(4))
		}, layout.Pad(16), layout.Gap(8))
	}, func() error { return s.applyXLSTableBatch(x, d) })
}

func (s *Shell) applyXLSTableBatch(x *xlsDocument, d *xlsTableBatchDialog) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	var selected []string
	for i, name := range d.sheets {
		if d.selected[i].Peek() && x.book.Sheet(name) != nil {
			selected = append(selected, name)
		}
	}
	if d.key != "sheet.dropdown.splitWorksheet" && len(selected) == 0 {
		return i18n.Error("sheet.dropdown.batchSelectSheets")
	}
	if d.key == "sheet.dropdown.splitWorkbook" {
		folder, err := s.pdf.output(i18n.T(d.key), "", true)
		if errors.Is(err, dialog.ErrCanceled) || err == nil && folder == "" {
			return nil
		}
		if err != nil {
			return err
		}
		if err := x.book.ExportWorksheets(context.Background(), folder, selected); err != nil {
			return err
		}
		widget.Toast(i18n.T("sheet.dropdown.splitSaved"))
		return nil
	}
	var region sheet.Range
	if d.key == "sheet.dropdown.splitWorksheet" || d.key == "sheet.dropdown.mergeRanges" {
		var err error
		region, err = sheet.ParseRange(strings.TrimSpace(d.region))
		if err != nil || region.Start.Sheet != "" || region.End.Sheet != "" {
			return i18n.Error("sheet.dropdown.batchRangeError")
		}
	}
	if d.key == "sheet.dropdown.splitWorksheet" {
		text := strings.ToUpper(strings.TrimSpace(d.column))
		if len(text) > 0 && text[len(text)-1] >= 'A' && text[len(text)-1] <= 'Z' {
			text += "1"
		}
		column, err := sheet.ParseRef(text)
		if err != nil || column.Sheet != "" {
			return i18n.Error("sheet.dropdown.batchRangeError")
		}
		before := len(x.book.Sheets())
		if err := x.mutate(sheet.SplitWorksheetData{Sheet: d.sheetName, Region: region, KeyColumn: column.Col, Header: d.headerSignal().Peek()}); err != nil {
			return err
		}
		return x.switchSheet(x.book.Sheets()[before].Name())
	}
	var sources []sheet.WorksheetDataRange
	for _, name := range selected {
		rng := region
		if d.key == "sheet.dropdown.mergeWorksheets" {
			rows, cols := x.book.Sheet(name).Bounds()
			if rows == 0 || cols == 0 {
				continue
			}
			rng = xlsRange(0, 0, rows-1, cols-1)
		}
		sources = append(sources, sheet.WorksheetDataRange{Sheet: name, Region: rng})
	}
	name := strings.TrimSpace(d.name)
	if err := x.mutate(sheet.MergeWorksheetData{Name: name, Sources: sources}); err != nil {
		return err
	}
	return x.switchSheet(name)
}
