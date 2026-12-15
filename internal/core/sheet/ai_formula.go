package sheet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/xuri/efp"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/sheet/formula"
)

var (
	ErrAISourceChanged = errors.New("worksheet data changed while preparing the AI request")
	ErrAIFormula       = errors.New("invalid generated formula")
)

// AISource is a versioned view of worksheet values. Background readers take
// short locks and reject results captured across workbook edits or calculation.
type AISource struct {
	book    *Workbook
	version uint64
}

func (w *Workbook) AISource() AISource {
	return AISource{book: w, version: w.modelVersion.Load()}
}

func (s AISource) Current() bool { return s.book.modelVersion.Load() == s.version }

func (s AISource) read(ctx context.Context, name string, read func(*Sheet)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.book.modelMu.RLock()
	defer s.book.modelMu.RUnlock()
	if !s.Current() || !s.book.calc.mu.TryRLock() {
		return ErrAISourceChanged
	}
	defer s.book.calc.mu.RUnlock()
	if !s.Current() {
		return ErrAISourceChanged
	}
	ws := s.book.Sheet(name)
	if ws == nil {
		return fmt.Errorf("%w: unknown worksheet", ErrAIFormula)
	}
	read(ws)
	return nil
}

func (s AISource) Bounds(ctx context.Context, name string) (rows, cols int, err error) {
	err = s.read(ctx, name, func(ws *Sheet) { rows, cols = ws.Bounds() })
	return
}

func (s AISource) ReadRow(ctx context.Context, name string, row, col int, cells []Cell) error {
	const batchSize = 128
	for start := 0; start < len(cells); start += batchSize {
		batch := cells[start:min(start+batchSize, len(cells))]
		if err := s.read(ctx, name, func(ws *Sheet) {
			for i := range batch {
				batch[i] = ws.Cell(row, col+start+i)
			}
		}); err != nil {
			return err
		}
	}
	return nil
}

// Only built-in calculation functions can be generated. In particular, an
// unknown name may be a VBA or XLM function in the user's workbook.
var aiFormulaFunctions = sync.OnceValue(func() map[string]bool {
	names := make(map[string]bool)
	for _, fn := range formula.Functions() {
		names[fn.Name] = true
	}
	for _, name := range strings.Fields(`
		ADDRESS AGGREGATE AVERAGEIFS CEILING CHAR CHOOSE CLEAN
		COLUMN COLUMNS CONCATENATE COUNTBLANK COUNTIFS DATE DATEDIF DATEVALUE DAY
		DAYS EDATE EOMONTH EXACT FILTER FIND FLOOR HLOOKUP IFNA IFS INDEX
		ISBLANK ISERROR ISLOGICAL ISNA ISNUMBER ISTEXT LARGE LOG LOG10 MATCH
		MAXIFS MEDIAN MINIFS N NETWORKDAYS PI PROPER RANK.EQ REGEXEXTRACT
		REGEXREPLACE REGEXTEST REPLACE REPT ROW ROWS SEARCH SEQUENCE SIGN SMALL
		SORT SORTBY STDEV STDEV.S STDEV.P SUBSTITUTE SUBTOTAL SUMIFS SUMPRODUCT
		SWITCH TEXT TEXTAFTER TEXTBEFORE TEXTJOIN TIME TRANSPOSE UNIQUE VALUE
		WEEKDAY WORKDAY XMATCH
	`) {
		names[name] = true
	}
	return names
})

func aiFormulaSyntax(text string) ([]Range, error) {
	if len(text) > 8192 || len(text) < 2 || text[0] != '=' || strings.ContainsAny(text, "\r\n\x00") {
		return nil, fmt.Errorf("%w: return one line beginning with =", ErrAIFormula)
	}
	parser := efp.ExcelParser()
	tokens := parser.Parse(text)
	if parser.InString || parser.InPath || parser.InRange || parser.InError || len(parser.TokenStack.Items) != 0 {
		return nil, fmt.Errorf("%w: close all quotes, references and parentheses", ErrAIFormula)
	}
	tree := parseArrayTokens(tokens)
	if tree == nil {
		return nil, fmt.Errorf("%w: check operands, operators and parentheses", ErrAIFormula)
	}
	var refs []Range
	var check func(*arrayNode) error
	check = func(node *arrayNode) error {
		switch token := node.token; {
		case token.TType == "Invoke":
			return fmt.Errorf("%w: use built-in functions directly", ErrAIFormula)
		case token.TType == efp.TokenTypeFunction:
			if !aiFormulaFunctions()[arrayName(token.TValue)] {
				return fmt.Errorf("%w: use supported built-in calculations only", ErrAIFormula)
			}
		case token.TSubType == efp.TokenSubTypeRange:
			// Only accept a complete local A1 reference. Defined names,
			// external workbook references and DDE links are excluded.
			found := formula.Refs(token.TValue)
			if len(found) != 1 || found[0].Text != token.TValue ||
				strings.ContainsAny(token.TValue, "[]|") {
				return fmt.Errorf("%w: use local A1 references only", ErrAIFormula)
			}
			refs = append(refs, found[0].Ref)
		}
		for _, child := range node.args {
			if child == nil {
				if node.token.TType == efp.TokenTypeFunction {
					continue // Empty optional argument.
				}
				return fmt.Errorf("%w: missing operand", ErrAIFormula)
			}
			if err := check(child); err != nil {
				return err
			}
		}
		return nil
	}
	return refs, check(tree)
}

// PreviewFormula validates an AI candidate and calculates it in a detached
// workbook of literals. Existing formulas, macros and external links in the
// user's workbook cannot be executed while populating the preview.
func (s AISource) PreviewFormula(ctx context.Context, name string, at Ref, text string) (string, error) {
	refs, err := aiFormulaSyntax(text)
	if err != nil {
		return "", err
	}
	scratch := excelize.NewFile()
	defer scratch.Close()
	if err := scratch.SetSheetName("Sheet1", name); err != nil {
		return "", err
	}
	knownSheets := map[string]string{strings.ToLower(name): name}
	remaining := 200_000
	for _, rng := range refs {
		target := rng.Start.Sheet
		if target == "" {
			target = name
		}
		rows, cols, err := s.Bounds(ctx, target)
		if err != nil {
			return "", err
		}
		if canonical, ok := knownSheets[strings.ToLower(target)]; ok {
			target = canonical
		} else {
			if _, err := scratch.NewSheet(target); err != nil {
				return "", fmt.Errorf("%w: use valid worksheet names", ErrAIFormula)
			}
			knownSheets[strings.ToLower(target)] = target
		}
		top, left, bottom, right := rng.Limits()
		if strings.EqualFold(name, target) && top <= at.Row && at.Row <= bottom && left <= at.Col && at.Col <= right {
			return "", fmt.Errorf("%w: the formula references its target cell", ErrAIFormula)
		}
		// Excelize limits whole-column and whole-row calculations to its
		// populated worksheet dimensions. Count blank coordinates in an
		// explicit range too, because the evaluator allocates a matrix.
		evalBottom, evalRight := bottom, right
		if bottom == MaxRows-1 {
			evalBottom = max(top, rows-1)
		}
		if right == MaxCols-1 {
			evalRight = max(left, cols-1)
		}
		if strings.EqualFold(name, target) {
			if bottom == MaxRows-1 {
				evalBottom = max(evalBottom, at.Row)
			}
			if right == MaxCols-1 {
				evalRight = max(evalRight, at.Col)
			}
		}
		size := int64(evalBottom-top+1) * int64(evalRight-left+1)
		if size > int64(remaining) {
			return "", fmt.Errorf("%w: use a smaller reference range for preview", ErrAIFormula)
		}
		remaining -= int(size)
		bottom, right = min(bottom, rows-1), min(right, cols-1)
		if top > bottom || left > right {
			if evalBottom != rng.End.Row || evalRight != rng.End.Col {
				// Seed an empty in-scope cell so Excelize bounds a whole
				// row/column instead of allocating the entire Excel grid.
				_ = scratch.SetCellValue(target, FormatRef(Ref{Row: evalBottom, Col: evalRight}), nil)
			}
			continue
		}
		cells := make([]Cell, right-left+1)
		for row := top; row <= bottom; row++ {
			if err := s.ReadRow(ctx, target, row, left, cells); err != nil {
				return "", err
			}
			for offset, cell := range cells {
				axis := FormatRef(Ref{Row: row, Col: left + offset})
				var err error
				switch value := cell.Value; value.Kind {
				case Number:
					err = scratch.SetCellFloat(target, axis, value.Num, -1, 64)
				case String:
					err = scratch.SetCellStr(target, axis, value.Str)
				case Bool:
					err = scratch.SetCellBool(target, axis, value.Bool)
				case Error:
					err = scratch.SetCellDefault(target, axis, value.Str)
				}
				if err != nil {
					return "", fmt.Errorf("%w: could not prepare referenced values", ErrAIFormula)
				}
			}
		}
	}
	if !s.Current() {
		return "", ErrAISourceChanged
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	at.Sheet = ""
	axis := FormatRef(at)
	if err := scratch.SetCellFormula(name, axis, text); err != nil {
		return "", fmt.Errorf("%w: the calculation engine could not read the formula", ErrAIFormula)
	}
	result, err := scratch.CalcCellValue(name, axis, excelize.Options{RawCellValue: true})
	if err != nil {
		return "", fmt.Errorf("%w: the calculation engine could not evaluate the formula", ErrAIFormula)
	}
	if !s.Current() {
		return "", ErrAISourceChanged
	}
	return result, nil
}
