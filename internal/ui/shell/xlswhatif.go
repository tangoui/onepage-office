package shell

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsWhatIf struct {
	action, worksheet, target  string
	input, other, goal, method string
	constraints                []*ui.Signal[xlsSolverConstraint]
	form                       *ui.Signal[xlsWhatIfFormValues]
}

type xlsWhatIfFormValues struct {
	open        bool
	maximize    bool
	nonnegative bool
}

func (d *xlsWhatIf) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsWhatIfFormValues) *bool { return &v.open })
}

func (d *xlsWhatIf) maximizeSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsWhatIfFormValues) *bool { return &v.maximize })
}

func (d *xlsWhatIf) nonnegativeSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsWhatIfFormValues) *bool { return &v.nonnegative })
}

type xlsSolverConstraint struct {
	cell, relation, limit string
}

func whatIfCommands() [][2]string {
	return [][2]string{
		{"x:goal-seek", i18n.T("sheet.m6.goalSeek")},
		{"x:solver", i18n.T("sheet.m6.solver")},
		{"x:data-table", i18n.T("sheet.m6.dataTable")},
	}
}

func (s *Shell) xlsWhatIfMenu(x *xlsDocument) []widget.MenuItem {
	var items []widget.MenuItem
	for _, item := range whatIfCommands() {
		items = append(items, widget.MenuItem{Label: item[1], Icon: "fx", Run: func() {
			_, err := x.runXLSWhatIf(item[0])
			xlsToast(err)
		}})
	}
	return items
}

func (x *xlsDocument) runXLSWhatIf(action string) (bool, error) {
	switch action {
	case "x:goal-seek", "x:data-table", "x:solver":
	default:
		return false, nil
	}
	ws, view := x.current()
	d := xlsWhatIf{action: action, worksheet: ws.Name(), target: sheet.FormatRef(view.Active()), method: "linear", form: ui.NewSignal(xlsWhatIfFormValues{open: true, nonnegative: true, maximize: true})}
	if action == "x:data-table" {
		d.target = xlsAdvancedRange(view.Primary())
	}
	x.advanced.whatIf = d
	return true, nil
}

func (s *Shell) drawXLSWhatIf(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.whatIf
	if !d.openSignal().Get(c) {
		return
	}
	var title string
	for _, item := range whatIfCommands() {
		if item[0] == d.action {
			title = item[1]
		}
	}
	xlsAdvancedModal(c, d.openSignal(), title, 530, func() {
		ui.Column(c, func() {
			switch d.action {
			case "x:goal-seek":
				s.xlsFieldValue(c, i18n.T("sheet.m6.formulaCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.m6.goalValue"), func() string { return d.goal }, func(next string) { d.goal = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.m6.changingCell"), func() string { return d.input }, func(next string) { d.input = next }, nil)
			case "x:data-table":
				s.xlsFieldValue(c, i18n.T("sheet.advanced.dataRange"), func() string { return d.target }, func(next string) { d.target = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.m6.rowInput"), func() string { return d.input }, func(next string) { d.input = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.m6.columnInput"), func() string { return d.other }, func(next string) { d.other = next }, nil)
			case "x:solver":
				s.drawXLSSolver(c, d)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error { return x.applyXLSWhatIf(d) })
}

func (s *Shell) drawXLSSolver(c *ui.Context, d *xlsWhatIf) {
	s.xlsFieldValue(c, i18n.T("sheet.m6.formulaCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
	s.xlsFieldValue(c, i18n.T("sheet.m6.variableRange"), func() string { return d.input }, func(next string) { d.input = next }, nil)
	s.xlsFieldValue(c, i18n.T("sheet.m6.solverMethod"), func() string { return d.method }, func(next string) { d.method = next }, xlsOptions(
		[]string{i18n.T("sheet.m6.linear"), i18n.T("sheet.m6.nonlinear")}, []string{"linear", "nonlinear"}))
	ui.Checkbox(c, i18n.T("sheet.m6.maximize"), d.maximizeSignal()).Changed()
	ui.Checkbox(c, i18n.T("sheet.m6.nonnegative"), d.nonnegativeSignal()).Changed()
	label(c, i18n.T("sheet.m6.constraints"), 12.5, s.palette().Ink2)
	if len(d.constraints) != 0 {
		ui.Scroll(c, func() {
			for _, entry := range d.constraints {
				ui.Key(c, fmt.Sprintf("%p", entry), func() {
					ui.Row(c, func() {
						solverField := i18n.T("sheet.m6.constraintCell")
						ui.Input(c, ui.Field(entry, func(v *xlsSolverConstraint) *string { return &v.cell })).Placeholder(solverField).A11yLabel(solverField).Layout(layout.Grow(1), layout.MinW(0)).Changed()
						comparison := i18n.T("sheet.m6.constraintRelation")
						ui.Select(c, ui.Field(entry, func(v *xlsSolverConstraint) *string { return &v.relation }), ui.Opts("<=", "=", ">=")).A11yLabel(comparison).Layout(layout.W(70)).Changed()
						limit := i18n.T("sheet.m6.constraintLimit")
						ui.Input(c, ui.Field(entry, func(v *xlsSolverConstraint) *string { return &v.limit })).Placeholder(limit).A11yLabel(limit).Layout(layout.Grow(1), layout.MinW(0)).Changed()
					}, layout.Gap(7), layout.Middle())
				})
			}
		}, layout.H(min(150, 38*float32(len(d.constraints)))), layout.Gap(6))
	}
	ui.Row(c, func() {
		if s.xlsDialogButton(c, i18n.T("sheet.m6.addConstraint"), false, len(d.constraints) >= 128) {
			d.constraints = append(d.constraints, ui.NewSignal(xlsSolverConstraint{relation: "<="}))
			widget.Changed(c)
		}
		if s.xlsDialogButton(c, i18n.T("sheet.m6.removeConstraint"), false, len(d.constraints) == 0) {
			d.constraints = d.constraints[:len(d.constraints)-1]
			widget.Changed(c)
		}
	}, layout.Gap(8))
}

func (x *xlsDocument) applyXLSWhatIf(d *xlsWhatIf) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	ws := x.book.Sheet(d.worksheet)
	if ws == nil || ws.Protected() {
		return i18n.Error("sheet.m6.protected")
	}
	invalid := i18n.Error("sheet.m6.whatIfInput")
	parse := func(value string) (sheet.Ref, error) { return sheet.ParseRef(strings.TrimSpace(value)) }
	switch d.action {
	case "x:goal-seek":
		target, targetErr := parse(d.target)
		input, inputErr := parse(d.input)
		goal, goalErr := strconv.ParseFloat(strings.TrimSpace(d.goal), 64)
		if targetErr != nil || inputErr != nil || goalErr != nil {
			return invalid
		}
		return x.runXLSSheetWork(func(ctx context.Context) ([]sheet.Op, error) {
			n, err := x.book.GoalSeek(ctx, ws.Name(), target, input, goal)
			return []sheet.Op{xlsWhatIfValue(ws, input, n)}, err
		})
	case "x:data-table":
		region, err := sheet.ParseRange(strings.TrimSpace(d.target))
		if err != nil {
			return invalid
		}
		var rowInput, colInput *sheet.Ref
		for _, item := range []struct {
			text string
			ref  **sheet.Ref
		}{{d.input, &rowInput}, {d.other, &colInput}} {
			if strings.TrimSpace(item.text) == "" {
				continue
			}
			value, err := parse(item.text)
			if err != nil {
				return invalid
			}
			*item.ref = &value
		}
		return x.runXLSSheetWork(func(ctx context.Context) ([]sheet.Op, error) {
			op, err := x.book.DataTable(ctx, ws.Name(), region, rowInput, colInput)
			return []sheet.Op{op}, err
		})
	case "x:solver":
		target, targetErr := parse(d.target)
		region, regionErr := sheet.ParseRange(strings.TrimSpace(d.input))
		if targetErr != nil || regionErr != nil {
			return invalid
		}
		top, left, bottom, right := region.Limits()
		if (bottom-top+1)*(right-left+1) > 64 {
			return invalid
		}
		options := sheet.SolverOptions{Sheet: ws.Name(), Objective: target, Maximize: d.maximizeSignal().Peek(),
			Nonnegative: d.nonnegativeSignal().Peek(), Linear: d.method == "linear"}
		for r := top; r <= bottom; r++ {
			for c := left; c <= right; c++ {
				options.Variables = append(options.Variables, sheet.Ref{Sheet: region.Start.Sheet, Row: r, Col: c})
			}
		}
		for _, entry := range d.constraints {
			line := entry.Peek()
			cell, err := parse(line.cell)
			if err != nil {
				return invalid
			}
			constraint := sheet.SolverConstraint{Cell: cell, Relation: sheet.SolverRelation(line.relation)}
			if n, err := strconv.ParseFloat(strings.TrimSpace(line.limit), 64); err == nil {
				constraint.Limit = n
			} else if value, err := parse(line.limit); err == nil {
				constraint.LimitRef = &value
			} else {
				return invalid
			}
			options.Constraints = append(options.Constraints, constraint)
		}
		return x.runXLSSheetWork(func(ctx context.Context) ([]sheet.Op, error) {
			values, err := x.book.Solve(ctx, options)
			ops := make([]sheet.Op, len(values))
			for i, value := range values {
				ops[i] = xlsWhatIfValue(ws, options.Variables[i], value)
			}
			return ops, err
		})
	}
	return invalid
}

func xlsWhatIfValue(ws *sheet.Sheet, at sheet.Ref, n float64) sheet.Op {
	cell := ws.Cell(at.Row, at.Col)
	cell.Value = sheet.Value{Kind: sheet.Number, Num: n}
	return sheet.SetCells{Sheet: ws.Name(), At: at, Cells: [][]sheet.Cell{{cell}}}
}

func (x *xlsDocument) runXLSSheetWork(work func(context.Context) ([]sheet.Op, error)) error {
	run := func() ([]sheet.Op, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return work(ctx)
	}
	apply := func(ops []sheet.Op, err error) error {
		if err == nil {
			err = x.mutate(ops...)
		}
		if err == nil {
			x.recalc(nil)
		}
		return err
	}
	if x.calcPost == nil {
		return apply(run())
	}
	x.calculating = true
	wait := make(chan struct{})
	x.calcWait = wait
	go func() {
		ops, err := run()
		close(wait)
		x.calcPost(func() {
			if x.book == nil {
				return
			}
			x.calculating = false
			xlsToast(apply(ops, err))
			x.finishXLSWork()
		})
	}()
	return nil
}
