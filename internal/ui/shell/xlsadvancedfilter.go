package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsAdvancedFilter struct {
	previewOnly              bool
	source, criteria, target string
	mode, name, preview      string
	form                     *ui.Signal[xlsAdvancedFilterFormValues]
}

type xlsAdvancedFilterFormValues struct {
	open   bool
	unique bool
}

func (d *xlsAdvancedFilter) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsAdvancedFilterFormValues) *bool { return &v.open })
}

func (d *xlsAdvancedFilter) uniqueSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsAdvancedFilterFormValues) *bool { return &v.unique })
}

func (x *xlsDocument) xlsFilterMenu(home bool) []widget.MenuItem {
	ws, _ := x.current()
	_, filtered := ws.FilterRange()
	items := []widget.MenuItem{
		{Label: i18n.T("ribbon.toolbar.filter"), Icon: "filter", Checked: filtered, Run: func() { xlsToast(x.toggleFilter()) }},
		{Label: i18n.T("sheet.dropdown.advancedFilter"), Icon: "filter", Run: func() { x.openAdvancedFilter(false) }},
		{Label: i18n.T("sheet.dropdown.filterEffect"), Icon: "find", Run: func() { x.openAdvancedFilter(true) }},
	}
	if home {
		items = append(items, widget.MenuItem{Separator: true},
			widget.MenuItem{Label: i18n.T("sheet.parity.reapply"), Icon: "xls-filter-reapply", Run: func() {
				xlsToast(x.mutate(sheet.ReapplyFilter{Sheet: ws.Name()}))
			}},
			widget.MenuItem{Label: i18n.T("sheet.parity.showAll"), Icon: "xls-filter-clear", Run: func() {
				xlsToast(x.mutate(sheet.ResetFilterCriteria{Sheet: ws.Name()}))
			}})
	}
	return items
}

func (x *xlsDocument) openAdvancedFilter(previewOnly bool) {
	ws, _ := x.current()
	d := &x.advanced.filterTools
	if d.name != ws.Name() {
		*d = xlsAdvancedFilter{name: ws.Name(), mode: "in-place", source: xlsAdvancedRange(x.dataRegion())}
	}
	{
		var nextOpen bool
		var nextPreviewOnly bool
		var nextPreview string
		nextOpen, nextPreviewOnly, nextPreview = true, previewOnly, ""
		d.openSignal().Set(nextOpen)
		d.previewOnly = nextPreviewOnly
		d.preview = nextPreview
	}
}

func (d *xlsAdvancedFilter) operation() (sheet.AdvancedFilter, error) {
	source, sourceErr := sheet.ParseRange(strings.TrimSpace(d.source))
	criteria, criteriaErr := sheet.ParseRange(strings.TrimSpace(d.criteria))
	if sourceErr != nil || criteriaErr != nil || source.Start.Sheet != "" && !strings.EqualFold(source.Start.Sheet, d.name) {
		return sheet.AdvancedFilter{}, i18n.Error("sheet.dropdown.filterRanges")
	}
	op := sheet.AdvancedFilter{Sheet: d.name, Source: source, Criteria: criteria, Unique: d.uniqueSignal().Peek()}
	if d.mode == "copy" && !d.previewOnly {
		at, err := sheet.ParseRef(strings.TrimSpace(d.target))
		if err != nil {
			return op, i18n.Error("sheet.dropdown.filterRanges")
		}
		op.CopyTo = &at
	}
	return op, nil
}

func (s *Shell) drawXLSAdvancedFilter(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.filterTools
	if !d.openSignal().Get(c) {
		return
	}
	title := i18n.T("sheet.dropdown.advancedFilter")
	if d.previewOnly {
		title = i18n.T("sheet.dropdown.filterEffect")
	}
	xlsAdvancedModal(c, d.openSignal(), title, 490, func() {
		ui.Column(c, func() {
			s.xlsFieldValue(c, i18n.T("sheet.parity.source"), func() string { return d.source }, func(next string) { d.source = next }, nil)
			s.xlsFieldValue(c, i18n.T("sheet.dropdown.criteriaRange"), func() string { return d.criteria }, func(next string) { d.criteria = next }, nil)
			if !d.previewOnly {
				s.xlsFieldValue(c, i18n.T("sheet.dropdown.filterDestination"), func() string { return d.mode }, func(next string) { d.mode = next },
					xlsOptions([]string{i18n.T("sheet.dropdown.filterInPlace"), i18n.T("sheet.dropdown.filterCopy")}, []string{"in-place", "copy"}))
				if d.mode == "copy" {
					s.xlsFieldValue(c, i18n.T("sheet.advanced.startingCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
				}
			}
			ui.Checkbox(c, i18n.T("sheet.dropdown.filterUnique"), d.uniqueSignal()).Changed()
			if s.xlsDialogButton(c, i18n.T("sheet.m6.preview"), false, x.calculating) {
				op, err := d.operation()
				if err == nil {
					var rows []int
					rows, err = x.book.AdvancedFilterMatches(op)
					if err == nil {
						d.preview = i18n.T("sheet.dropdown.filterMatches", "count", strconv.Itoa(len(rows)))
					}
				}
				xlsToast(err)
			}
			if d.preview != "" {
				label(c, d.preview, 12, s.palette().Ink)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		if d.previewOnly {
			return nil
		}
		op, err := d.operation()
		if err != nil {
			return err
		}
		return x.mutate(op)
	})
}
