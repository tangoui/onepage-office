package sheet

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/efp"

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
	err = s.read(ctx, name, func(ws *Sheet) { rows, cols = ws.aiBounds() })
	return
}

// The cached extent remains an upper bound after deletions. An AI sample
// never needs to scan the full worksheet to trim empty cells.
func (s *Sheet) aiBounds() (rows, cols int) {
	s.guard.RLock()
	defer s.guard.RUnlock()
	return s.boundsRows, s.boundsCols
}

func (s AISource) ReadRow(ctx context.Context, name string, row, col int, cells []Cell) error {
	return s.readRow(ctx, name, row, col, cells, false)
}

func (s AISource) readRow(ctx context.Context, name string, row, col int, cells []Cell, scalarOnly bool) error {
	const batchSize = 128
	for start := 0; start < len(cells); start += batchSize {
		batch := cells[start:min(start+batchSize, len(cells))]
		var spilled bool
		if err := s.read(ctx, name, func(ws *Sheet) {
			ws.guard.RLock()
			defer ws.guard.RUnlock()
			for i := range batch {
				column := col + start + i
				cell := ws.cells[row].get(column)
				if value, ok := ws.spill[row][column]; ok && cell.Value.Kind == Empty && cell.Formula == "" {
					spilled = true
					cell.Value = value
				}
				batch[i] = cell
			}
		}); err != nil {
			return err
		}
		if scalarOnly && spilled {
			return fmt.Errorf("%w: use scalar cell references rather than spilled results", ErrAIFormula)
		}
	}
	return nil
}

// Keep generated formulas to scalar functions with bounded inputs and
// output. Names here must be supported by both Excelize and workbook Recalc.
var aiFormulaFunctions = map[string]bool{
	"ABS": true, "AND": true, "AVERAGE": true, "AVERAGEIF": true,
	"COUNT": true, "COUNTA": true, "COUNTIF": true, "COUNTBLANK": true,
	"IF": true, "IFERROR": true, "INT": true,
	"ISBLANK": true, "ISERROR": true, "ISNUMBER": true, "ISTEXT": true,
	"LEN": true, "MAX": true, "MIN": true, "MOD": true, "NOT": true,
	"OR": true, "ROUND": true, "ROUNDDOWN": true, "ROUNDUP": true,
	"SQRT": true, "SUM": true, "SUMIF": true, "SUMIFS": true, "VLOOKUP": true,
}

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
	remainingNodes := 128
	var check func(*arrayNode) error
	check = func(node *arrayNode) error {
		remainingNodes--
		if remainingNodes < 0 {
			return fmt.Errorf("%w: use a shorter calculation", ErrAIFormula)
		}
		switch token := node.token; {
		case token.TValue == "&" && token.TType == efp.TokenTypeOperatorInfix:
			return fmt.Errorf("%w: use a bounded scalar calculation", ErrAIFormula)
		case token.TType == "Invoke":
			return fmt.Errorf("%w: use built-in functions directly", ErrAIFormula)
		case token.TType == efp.TokenTypeFunction:
			if !aiFormulaFunctions[strings.ToUpper(token.TValue)] {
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

// PreviewFormula calculates the candidate and its bounded dependency
// closure using the regular workbook evaluator on a detached workbook.
func (s AISource) PreviewFormula(ctx context.Context, name string, at Ref, text string) (string, error) {
	expression, ok := strings.CutPrefix(text, "=")
	if !ok || expression == "" || !at.Valid() {
		return "", fmt.Errorf("%w: return one line beginning with =", ErrAIFormula)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	scratch := NewWorkbook()
	defer scratch.Close()
	if err := scratch.file.SetSheetName("Sheet1", name); err != nil {
		return "", err
	}
	scratch.sheets[0].name = name
	preview := aiFormulaPreview{
		source: s, book: scratch, remaining: 200_000, textBytes: 2 << 20,
		pending: make(map[Ref]bool), copied: make(map[Ref]bool), footprint: make(map[*Sheet]Ref),
	}
	at = depKey(at, name)
	if err := preview.copyCell(ctx, at, Cell{Formula: expression}); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", fmt.Errorf("%w: preview exceeded its time budget", ErrAIFormula)
		}
		return "", err
	}
	if err := scratch.Recalc(ctx, nil); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", fmt.Errorf("%w: preview exceeded its time budget", ErrAIFormula)
		}
		return "", err
	}
	if !s.Current() {
		return "", ErrAISourceChanged
	}
	value := scratch.ActiveSheet().Cell(at.Row, at.Col).Value
	switch value.Kind {
	case Error:
		return "", fmt.Errorf("%w: calculation returned %s", ErrAIFormula, value.Str)
	case Number:
		return strconv.FormatFloat(value.Num, 'f', -1, 64), nil
	case Bool:
		if value.Bool {
			return "TRUE", nil
		}
		return "FALSE", nil
	default:
		return value.Str, nil
	}
}

type aiFormulaPreview struct {
	source              AISource
	book                *Workbook
	pending, copied     map[Ref]bool
	footprint           map[*Sheet]Ref
	remaining           int64
	textBytes, formulas int
}

func (p *aiFormulaPreview) copyCell(ctx context.Context, at Ref, cell Cell) error {
	if p.pending[at] {
		return fmt.Errorf("%w: circular reference", ErrAIFormula)
	}
	if p.copied[at] || cell == (Cell{}) {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ws, err := p.worksheet(at.Sheet)
	if err != nil {
		return err
	}
	if err := p.reserve(ws, at); err != nil {
		return err
	}
	p.textBytes -= len(cell.Formula) + len(cell.Value.Str)
	if p.textBytes < 0 {
		return fmt.Errorf("%w: referenced text is too large for preview", ErrAIFormula)
	}
	if cell.Formula != "" {
		p.formulas++
		if p.formulas > 128 || len(p.pending) >= 32 {
			return fmt.Errorf("%w: too many linked formulas for preview", ErrAIFormula)
		}
		refs, err := aiFormulaSyntax("=" + cell.Formula)
		if err != nil {
			return err
		}
		p.pending[at] = true
		defer delete(p.pending, at)
		for _, rng := range refs {
			if err := p.copyRange(ctx, at.Sheet, rng); err != nil {
				return err
			}
		}
	}
	cell.StyleID = 0
	if err := p.book.writeCell(ws, at.Row, at.Col, cell); err != nil {
		return fmt.Errorf("%w: could not prepare referenced values", ErrAIFormula)
	}
	p.copied[at] = true
	return nil
}

func (p *aiFormulaPreview) worksheet(name string) (*Sheet, error) {
	if ws := p.book.Sheet(name); ws != nil {
		return ws, nil
	}
	if _, err := p.book.file.NewSheet(name); err != nil {
		return nil, fmt.Errorf("%w: invalid worksheet reference", ErrAIFormula)
	}
	ws := newSheet(name)
	p.book.sheets = append(p.book.sheets, ws)
	return ws, nil
}

// Excelize can allocate dense backing storage up to the farthest write.
func (p *aiFormulaPreview) reserve(ws *Sheet, at Ref) error {
	before := p.footprint[ws]
	after := Ref{Row: max(before.Row, at.Row+1), Col: max(before.Col, at.Col+1)}
	p.remaining -= int64(after.Row)*int64(after.Col) - int64(before.Row)*int64(before.Col)
	if p.remaining < 0 {
		return fmt.Errorf("%w: worksheet coordinates exceed the preview budget", ErrAIFormula)
	}
	p.footprint[ws] = after
	return nil
}

func (p *aiFormulaPreview) copyRange(ctx context.Context, local string, rng Range) error {
	name := rng.Start.Sheet
	if name == "" {
		name = local
	}
	var rows, cols int
	if err := p.source.read(ctx, name, func(ws *Sheet) {
		name = ws.name
		rows, cols = ws.aiBounds()
	}); err != nil {
		return err
	}
	top, left, bottom, right := rng.Limits()
	for at := range p.pending {
		if at.Sheet == name && top <= at.Row && at.Row <= bottom && left <= at.Col && at.Col <= right {
			return fmt.Errorf("%w: circular reference", ErrAIFormula)
		}
	}
	wholeCol, wholeRow := bottom == MaxRows-1, right == MaxCols-1
	if wholeCol {
		bottom = max(top, rows-1)
		for at := range p.pending {
			if at.Sheet == name {
				bottom = max(bottom, at.Row)
			}
		}
	}
	if wholeRow {
		right = max(left, cols-1)
		for at := range p.pending {
			if at.Sheet == name {
				right = max(right, at.Col)
			}
		}
	}
	p.remaining -= int64(bottom-top+1) * int64(right-left+1)
	if p.remaining < 0 {
		return fmt.Errorf("%w: use a smaller reference range for preview", ErrAIFormula)
	}
	cells := make([]Cell, right-left+1)
	for row := top; row <= bottom; row++ {
		if err := p.source.readRow(ctx, name, row, left, cells, true); err != nil {
			return err
		}
		for i, cell := range cells {
			if cell.Value.Kind == Empty && cell.Formula == "" {
				continue
			}
			if err := p.copyCell(ctx, Ref{Sheet: name, Row: row, Col: left + i}, cell); err != nil {
				return err
			}
		}
	}
	ws, err := p.worksheet(name)
	if err != nil {
		return err
	}
	// Seed row/column bounds for blank whole references so the evaluator
	// never allocates a matrix covering an entire empty Excel grid.
	if wholeCol || wholeRow {
		at := Ref{Sheet: name, Row: bottom, Col: right}
		if !p.copied[at] {
			if err := p.reserve(ws, at); err != nil {
				return err
			}
			return p.book.file.SetCellValue(name, FormatRef(depKey(at, "")), nil)
		}
	}
	return nil
}
