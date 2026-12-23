package shell

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/sheet/formula"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

const xlsAISelectionLimit = 2000

type workbookAI struct {
	shell *Shell
	x     *xlsDocument
}

var workbookAIOperations = [...]ai.Operation{ai.Formula, ai.ExplainFormula, ai.AnalyzeRange}

func isWorkbookAIOperation(op ai.Operation) bool {
	return op == ai.Formula || op == ai.ExplainFormula || op == ai.AnalyzeRange
}

func (a workbookAI) eligible(op ai.Operation) bool {
	if a.x.calculating {
		return false
	}
	switch op {
	case ai.Formula:
		ws, view := a.x.current()
		return a.x.edit == nil && a.canWriteCell(ws, view.Active())
	case ai.ExplainFormula:
		ws, view := a.x.current()
		at := view.Active()
		return a.visibleFormula(ws, at) != ""
	case ai.AnalyzeRange:
		return true
	}
	return false
}

func (a workbookAI) visibleFormula(ws *sheet.Sheet, at sheet.Ref) string {
	cell := ws.Cell(at.Row, at.Col)
	if ws.Protected() && a.x.book.Style(cell.StyleID).FormulaHidden {
		return ""
	}
	return cell.Formula
}

func (a workbookAI) canWriteCell(ws *sheet.Sheet, at sheet.Ref) bool {
	if !ws.Protected() {
		return true
	}
	return !a.x.book.Style(ws.Cell(at.Row, at.Col).StyleID).Locked
}

func (a workbookAI) capture(op ai.Operation, arg string) (aiInput, error) {
	x := a.x
	if x.calculating {
		return aiInput{}, sheet.ErrAISourceChanged
	}
	ws, view := x.current()
	book, name, at := x.book, ws.Name(), view.Active()
	source := book.AISource()
	input := aiInput{task: ai.Task{Operation: op}}
	input.sourceCurrent = source.Current
	input.recapture = func() (aiInput, error) {
		if a.shell.ws.Active() != x.doc || x.book != book {
			return aiInput{}, sheet.ErrAISourceChanged
		}
		retryArg := arg
		if op == ai.ExplainFormula && book.ActiveSheet() != ws {
			retryArg = ""
		}
		return a.capture(op, retryArg)
	}
	available := func() bool {
		return a.shell.aiEnabled() && a.shell.ws.Active() == x.doc && x.book == book && !x.calculating && x.edit == nil
	}
	switch op {
	case ai.Formula:
		if !a.eligible(op) {
			return aiInput{}, sheet.ErrAISourceChanged
		}
		rng := view.Primary()
		input.task.Instruction = strings.TrimSpace(arg)
		input.load = func(ctx context.Context) ([]ai.Section, error) {
			return xlsAIFormulaContext(ctx, source, name, at, rng)
		}
		input.review = func(ctx context.Context, text string) (string, error) {
			return source.PreviewFormula(ctx, name, at, text)
		}
		input.write.target = sheet.FormatRef(sheet.Ref{Sheet: name, Row: at.Row, Col: at.Col})
		input.write.valid = func() bool {
			return available() && source.Current() && book.ActiveSheet() == ws && a.canWriteCell(ws, at)
		}
		input.write.insertLabel = "ai.xlsWriteFormula"
		input.write.insert = func(text string) bool {
			if !input.write.valid() {
				return false
			}
			// Use the captured cell even if the selection moved. Like
			// setCellInput, keep the existing style and honor validation.
			cell, _ := sheetview.ParseEntry(text, ws.Cell(at.Row, at.Col))
			err := book.ValidateInput(name, at, cell)
			if err == nil {
				err = x.mutate(sheet.SetCells{Sheet: name, At: at, Cells: [][]sheet.Cell{{cell}}})
			}
			xlsToast(err)
			if err != nil {
				return false
			}
			x.recalc([]sheet.Ref{{Sheet: name, Row: at.Row, Col: at.Col}})
			return true
		}
	case ai.ExplainFormula:
		if arg != "" {
			var err error
			at, err = sheet.ParseRef(arg)
			if err != nil || at.Sheet != "" {
				return aiInput{}, ai.ErrRequest
			}
		}
		expression := a.visibleFormula(ws, at)
		if expression == "" {
			return aiInput{}, ai.ErrRequest
		}
		input.load = func(ctx context.Context) ([]ai.Section, error) {
			return xlsAIExplanationContext(ctx, source, name, at, expression)
		}
	case ai.AnalyzeRange:
		ranges, truncated := xlsAIBoundedSelection(view.Ranges(), view.Primary())
		if truncated {
			input.notice = i18n.T("ai.xlsSelectionTruncated", "count", i18n.FormatNumber(xlsAISelectionLimit))
		}
		input.load = func(ctx context.Context) ([]ai.Section, error) {
			return xlsAIAnalysisContext(ctx, source, name, ranges, truncated)
		}
		input.write.valid = func() bool { return available() && !book.StructureLocked() }
		input.write.insertLabel = "ai.xlsInsertSheet"
		input.write.insert = func(text string) bool {
			return input.write.valid() && a.insertAnalysis(text)
		}
	default:
		return aiInput{}, ai.ErrRequest
	}
	return input, nil
}

// Stop copying selection coordinates once the requested sample is bounded.
func xlsAIBoundedSelection(ranges []sheet.Range, primary sheet.Range) ([]sheet.Range, bool) {
	if len(ranges) == 0 {
		return []sheet.Range{primary}, false
	}
	var bounded []sheet.Range
	var cells int64
	for i, rng := range ranges {
		bounded = append(bounded, rng)
		top, left, bottom, right := rng.Limits()
		cells += int64(bottom-top+1) * int64(right-left+1)
		if cells >= xlsAISelectionLimit {
			return bounded, cells > xlsAISelectionLimit || i+1 < len(ranges)
		}
	}
	return bounded, false
}

func xlsAIFormulaContext(ctx context.Context, source sheet.AISource, name string, at sheet.Ref, rng sheet.Range) ([]ai.Section, error) {
	rows, cols, err := source.Bounds(ctx, name)
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Worksheet: %q\nTarget cell: %s\n", name, sheet.FormatRef(at))
	switch {
	case rows == 0 || cols == 0:
		out.WriteString("Used range: (empty)\nHeader row 1: (empty)\n")
	default:
		fmt.Fprintf(&out, "Used range: %s\nHeader row 1 (CSV):\n", xlsAIAddress(xlsRange(0, 0, rows-1, cols-1)))
		if _, err := xlsAIWriteCSV(ctx, &out, source, name, xlsRange(0, 0, 0, cols-1), xlsAISelectionLimit, false); err != nil {
			return nil, err
		}
	}
	top, left, bottom, right := rng.Limits()
	fmt.Fprintf(&out, "Selected range: %s\nFirst 20 selected rows (CSV):\n", xlsAIAddress(rng))
	sample := xlsRange(top, left, min(top+19, bottom), right)
	if _, err := xlsAIWriteCSV(ctx, &out, source, name, sample, xlsAISelectionLimit, false); err != nil {
		return nil, err
	}
	return []ai.Section{{Text: out.String()}}, nil
}

func xlsAIExplanationContext(ctx context.Context, source sheet.AISource, name string, at sheet.Ref, expression string) ([]ai.Section, error) {
	var out strings.Builder
	fmt.Fprintf(&out, "Worksheet: %q\nCell: %s\nFormula: =%s\nReferenced cell values (address,value CSV):\n", name, sheet.FormatRef(at), expression)
	left := xlsAISelectionLimit
	for _, ref := range formula.Refs(expression) {
		target := ref.Ref.Start.Sheet
		if target == "" {
			target = name
		}
		count, err := xlsAIWriteCSV(ctx, &out, source, target, ref.Ref, left, true)
		if errors.Is(err, sheet.ErrAIFormula) {
			fmt.Fprintf(&out, "%q: unavailable\n", ref.Text)
			continue
		}
		if err != nil {
			return nil, err
		}
		left -= count
		if left == 0 {
			out.WriteString("Reference values limited to 2000 cells.\n")
			break
		}
	}
	return []ai.Section{{Text: out.String()}}, nil
}

func xlsAIAnalysisContext(ctx context.Context, source sheet.AISource, name string, ranges []sheet.Range, truncated bool) ([]ai.Section, error) {
	prefix := fmt.Sprintf("Worksheet: %q\n", name)
	if truncated {
		prefix += fmt.Sprintf("Selection truncated to the first %d cells in row order.\n", xlsAISelectionLimit)
	}
	var sections []ai.Section
	left := xlsAISelectionLimit
	for _, rng := range ranges {
		metadata := prefix + fmt.Sprintf("Selected range: %s\nCSV (worksheet row number, then values from the first column of the range):", xlsAIAddress(rng))
		top, col, bottom, right := rng.Limits()
		width := right - col + 1
		var out strings.Builder
		writer := csv.NewWriter(&out)
		for row := top; row <= bottom && left > 0; row++ {
			n := min(width, left)
			cells := make([]sheet.Cell, n)
			if err := source.ReadRow(ctx, name, row, col, cells); err != nil {
				return nil, err
			}
			values := make([]string, n+1)
			values[0] = strconv.Itoa(row + 1)
			for i, cell := range cells {
				values[i+1] = sheetview.EditText(sheet.Cell{Value: cell.Value}, nil)
			}
			_ = writer.Write(values)
			writer.Flush()
			sections = append(sections, ai.Section{Text: out.String(), CSVPrefix: metadata})
			out.Reset()
			left -= n
		}
	}
	return sections, nil
}

func xlsAIAddress(rng sheet.Range) string {
	top, left, bottom, right := rng.Limits()
	first := sheet.FormatRef(sheet.Ref{Row: top, Col: left})
	last := sheet.FormatRef(sheet.Ref{Row: bottom, Col: right})
	if first == last {
		return first
	}
	return first + ":" + last
}

func xlsAIWriteCSV(ctx context.Context, out *strings.Builder, source sheet.AISource, name string, rng sheet.Range, limit int, addresses bool) (int, error) {
	top, left, bottom, right := rng.Limits()
	width := min(limit, right-left+1)
	cells := make([]sheet.Cell, width)
	values := make([]string, width)
	writer := csv.NewWriter(out)
	count := 0
	for row := top; row <= bottom && count < limit; row++ {
		n := min(width, limit-count)
		if err := source.ReadRow(ctx, name, row, left, cells[:n]); err != nil {
			return count, err
		}
		for i, cell := range cells[:n] {
			values[i] = sheetview.EditText(sheet.Cell{Value: cell.Value}, nil)
		}
		if addresses {
			for i, value := range values[:n] {
				at := sheet.FormatRef(sheet.Ref{Sheet: name, Row: row, Col: left + i})
				_ = writer.Write([]string{at, value})
			}
		} else {
			_ = writer.Write(values[:n])
		}
		count += n
	}
	writer.Flush()
	return count, writer.Error()
}

func (a workbookAI) insertAnalysis(text string) bool {
	x := a.x
	base := i18n.T("ai.xlsAnalysisSheet")
	name := base
	for n := 2; x.book.Sheet(name) != nil; n++ {
		name = base + " " + strconv.Itoa(n)
	}
	var rows [][]sheet.Cell
	for _, line := range strings.Split(text, "\n") {
		for len(line) > 0 && utf8.RuneCountInString(line) > 16000 {
			// 16,000 code points fit even if all use UTF-16 pairs.
			end := 0
			for range 16000 {
				_, size := utf8.DecodeRuneInString(line[end:])
				end += size
			}
			rows = append(rows, xlsAITextRow(line[:end]))
			line = line[end:]
		}
		rows = append(rows, xlsAITextRow(line))
	}
	err := x.mutate(sheet.AddSheet{Name: name}, sheet.SetCells{Sheet: name, Cells: rows})
	if err == nil {
		err = x.switchSheet(name)
	}
	xlsToast(err)
	return err == nil
}

func xlsAITextRow(text string) []sheet.Cell {
	return []sheet.Cell{{Value: sheet.Value{Kind: sheet.String, Str: text}}}
}

func reviewAIFormula(ctx context.Context, stream ai.StreamFunc, budget int, plan ai.Plan, input aiInput, progress func(int, int), sent func()) (string, string, error) {
	const maxFormulaBytes = 8192
	for attempt := 1; attempt <= 2; attempt++ {
		progress(attempt, 2)
		var response strings.Builder
		err := plan.Run(ctx, stream, nil, func(delta string) {
			sent()
			response.WriteString(delta[:min(len(delta), maxFormulaBytes+1-response.Len())])
		})
		if err != nil {
			return "", "", err
		}
		text := strings.TrimSpace(response.String())
		if response.Len() > maxFormulaBytes {
			err = fmt.Errorf("%w: return a shorter formula", sheet.ErrAIFormula)
		} else {
			var preview string
			preview, err = input.review(ctx, text)
			if err == nil {
				return text, preview, nil
			}
		}
		if attempt == 2 || !errors.Is(err, sheet.ErrAIFormula) {
			return "", "", err
		}
		task := input.task
		task.FormulaFeedback = err.Error()
		plan, err = ai.Prepare(input.locale, task, input.sections, budget)
		if err != nil {
			return "", "", err
		}
	}
	return "", "", sheet.ErrAIFormula
}

func workbookAIError(err error) string {
	switch {
	case errors.Is(err, sheet.ErrAIFormula):
		return "ai.xlsInvalidFormula"
	case errors.Is(err, sheet.ErrAISourceChanged):
		return "ai.xlsSourceChanged"
	default:
		return ""
	}
}

func (s *Shell) registerXLSAICommands(add func(command.Command)) {
	for _, op := range workbookAIOperations {
		id := "ai:" + string(op)
		add(command.Command{ID: id, Label: aiOperationLabel(op), Keywords: id,
			Enabled: func() bool {
				format, ok := s.aiFor(s.ws.Active()).(workbookAI)
				return ok && format.eligible(op)
			}, Run: func(string) { s.beginAI(op, "") }})
	}
}

func workbookAIRibbonButton(op ai.Operation) ribbon.Item {
	return ribbon.B(aiOperationLabel(op), "ai", "ai:"+string(op))
}

func (s *Shell) workbookAIMenu(operations ...ai.Operation) []widget.MenuItem {
	format, ok := s.aiFor(s.ws.Active()).(workbookAI)
	if !ok {
		return nil
	}
	items := make([]widget.MenuItem, 0, len(operations))
	for _, op := range operations {
		items = append(items, widget.MenuItem{Label: aiOperationLabel(op), Icon: "ai", Disabled: !format.eligible(op),
			Run: func() { s.beginAI(op, "") }})
	}
	return items
}

func (s *Shell) xlsAIContextItems(x *xlsDocument, at *sheet.Ref) []widget.MenuItem {
	if !s.aiEnabled() || x.doc.PartialContent {
		return nil
	}
	ws, _ := x.current()
	items := []widget.MenuItem{{Separator: true}}
	format := workbookAI{shell: s, x: x}
	if at != nil && format.visibleFormula(ws, *at) != "" {
		items = append(items, widget.MenuItem{Label: aiOperationLabel(ai.ExplainFormula), Icon: "ai", Disabled: x.calculating,
			Run: func() { s.beginAI(ai.ExplainFormula, sheet.FormatRef(*at)) }})
	}
	return append(items, s.workbookAIMenu(ai.AnalyzeRange)...)
}

func (s *Shell) drawXLSAIActions(c *ui.Context, format aiFormat) {
	if format != nil && ui.Button(c, aiOperationLabel(ai.AnalyzeRange)).Primary().Disabled(!format.eligible(ai.AnalyzeRange)).Clicked() {
		s.beginAI(ai.AnalyzeRange, "")
		widget.Changed(c)
	}
}

func (s *Shell) drawXLSAIFormulaButton(c *ui.Context, x *xlsDocument) {
	formSignal(&x.editRevision).Get(c)
	formSignal(&x.selectionRevision).Get(c)
	if !s.aiEnabled() || x.doc.PartialContent {
		return
	}
	format := workbookAI{shell: s, x: x}
	if ui.Button(c, i18n.T("ai.tab")).Text().Small().A11yLabel(i18n.T("ai.xlsFormulaBar")).
		Disabled(!format.eligible(ai.Formula)).Layout(layout.Shrink(0)).Clicked() {
		s.beginAI(ai.Formula, "")
		widget.Changed(c)
	}
}

func (s *Shell) drawXLSAIPreview(c *ui.Context, entry *aiResult) {
	value := entry.preview
	if value == "" {
		value = i18n.T("ai.xlsEmptyResult")
	}
	ui.Text(c, i18n.T("ai.xlsFormulaResult", "cell", entry.input.write.target, "value", value)).
		Size(12).Color(s.palette().Ink2).Layout(layout.MinW(0))
	if !entry.written && !entry.input.write.valid() {
		ui.Text(c, i18n.T("ai.xlsSourceChanged")).Size(12).Color(s.palette().Warn).Layout(layout.MinW(0))
	}
}
