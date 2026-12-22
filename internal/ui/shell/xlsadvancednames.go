package shell

import (
	"fmt"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsNameEditor struct {
	deleting  bool
	before    *sheet.DefinedName
	value     sheet.DefinedName
	openState *ui.Signal[bool]
}

func (d *xlsNameEditor) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (x *xlsDocument) openXLSDefinedName() {
	ws, v := x.current()
	start, end := v.Primary().Start, v.Primary().End
	start.Sheet, start.AbsCol, start.AbsRow = ws.Name(), true, true
	end.Sheet, end.AbsCol, end.AbsRow = "", true, true
	ref := sheet.FormatRef(start) + ":" + sheet.FormatRef(end)
	x.advanced.names = xlsNameEditor{value: sheet.DefinedName{Ref: ref, Scope: "Workbook"}, openState: ui.NewSignal[bool](true)}
}

func (s *Shell) drawXLSAdvancedNames(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.names
	if x.namesOpen && !d.openSignal().Get(c) && !d.deleting {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("ribbon.toolbar.nameManager"), Width: 600, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if s.xlsDialogButton(c, i18n.T("sheet.advancednames.newName"), false, false) {
						x.openXLSDefinedName()
						widget.Changed(c)
					}
					names := x.book.DefinedNames()
					if len(names) == 0 {
						label(c, i18n.T("sheet.advancednames.thisWorkbookHasNoDefinedNames"), 13, s.palette().Ink3)
						return
					}
					ui.Scroll(c, func() {
						ui.Column(c, func() {
							for _, item := range names {
								ui.Key(c, item.Scope+"\x00"+item.Name, func() {
									ui.Row(c, func() {
										label(c, item.Name, 13, s.palette().Ink).Ellipsis().Layout(layout.W(130))
										label(c, item.Ref, 12, s.palette().Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
										label(c, xlsNameScope(item.Scope), 12, s.palette().Ink3).Ellipsis().Layout(layout.W(80))
										if s.xlsDialogButton(c, i18n.T("word.review.edit"), false, false) {
											*d = xlsNameEditor{before: &item, value: item, openState: ui.NewSignal[bool](true)}
											widget.Changed(c)
										}
										if s.xlsDialogButton(c, i18n.T("ribbon.toolbar.delete"), false, false) {
											*d = xlsNameEditor{deleting: true, before: &item}
											widget.Changed(c)
										}
									}, layout.Gap(8), layout.H(32), layout.Middle())
								})
							}
						}, layout.Gap(3))
					}, layout.H(min(290, 35*float32(len(names)))))
				}, layout.Pad(16), layout.Gap(8))
			},
		}, &x.namesOpen)
	}
	if d.openSignal().Get(c) {
		title := i18n.T("sheet.advancednames.newName2")
		if d.before != nil {
			title = i18n.T("sheet.advancednames.editName")
		}
		xlsAdvancedModal(c, d.openSignal(), title, 440, func() {
			ui.Column(c, func() {
				s.xlsFieldValue(c, i18n.T("shell.properties.name"), func() string { return d.value.Name }, func(next string) { d.value.Name = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.advancednames.refersTo"), func() string { return d.value.Ref }, func(next string) { d.value.Ref = next }, nil)
				scopes := []ui.Option{{Label: i18n.T("sheet.advancednames.workbook"), Value: "Workbook"}}
				for _, name := range x.sheetNames() {
					scopes = append(scopes, ui.Option{Label: name, Value: name})
				}
				s.xlsFieldValue(c, i18n.T("sheet.advancednames.scope"), func() string { return d.value.Scope }, func(next string) { d.value.Scope = next }, scopes)
			}, layout.Pad(16), layout.Gap(8))
		}, func() error {
			err := x.mutate(sheet.EditDefinedName{Before: d.before, After: &d.value})
			if err == nil {
				x.recalc(nil)
			}
			return err
		})
	}
	if d.deleting && d.before != nil {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("sheet.advancednames.deleteName"), Width: 420, Centered: true, OK: i18n.T("ribbon.toolbar.delete"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					label(c, fmt.Sprintf(i18n.T("sheet.advancednames.inDeleteTheName"), xlsNameScope(d.before.Scope), d.before.Name), 13, s.palette().Ink)
				}, layout.Pad(16))
			},
			OnOK: func() bool {
				err := x.mutate(sheet.EditDefinedName{Before: d.before})
				xlsToast(err)
				if err == nil {
					x.recalc(nil)
				}
				return err == nil
			},
		}, &d.deleting)
	}
}

func xlsNameScope(scope string) string {
	if scope == "" || scope == "Workbook" {
		return i18n.T("sheet.advancednames.workbook")
	}
	return scope
}

func (s *Shell) xlsAdvancedNameMenu(x *xlsDocument, items []widget.MenuItem) []widget.MenuItem {
	ws, _ := x.current()
	var names []widget.MenuItem
	for _, item := range x.book.DefinedNames() {
		if item.Scope != "Workbook" && !strings.EqualFold(item.Scope, ws.Name()) {
			continue
		}
		ref, err := sheet.ParseRange(strings.TrimPrefix(item.Ref, "="))
		if err != nil {
			continue
		}
		names = append(names, widget.MenuItem{Label: item.Name, Run: func() {
			if ref.Start.Sheet != "" {
				if err := x.switchSheet(ref.Start.Sheet); err != nil {
					xlsToast(err)
					return
				}
			}
			current, view := x.current()
			ref.Start.Sheet, ref.End.Sheet = "", ""
			xlsToast(view.GoTo(current, xlsAdvancedRange(ref)))
			x.updateSelection()
		}})
	}
	if len(names) > 0 {
		names = append(names, widget.MenuItem{Separator: true})
	}
	return append(names, items...)
}
