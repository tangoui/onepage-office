package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/xuri/excelize/v2"
)

// Op applies one edit and returns an operation that reverses it. An operation
// that returns an error must leave the workbook unchanged.
type Op interface {
	Apply(*Workbook) (inverse Op, err error)
}

// Change describes a redraw after a successful edit or history operation.
// A structural change with an empty Sheet applies to the whole workbook.
type Change struct {
	Sheet      string
	Rng        Range
	Structural bool
}

type historyEntry struct {
	ops      []Op
	revision uint64
}

type history struct {
	undo, redo   []historyEntry
	revision     uint64
	nextRevision uint64
	saved        uint64
	onChange     func(Change)
	changes      *[]Change
}

// Do applies the operations as one transaction and one undo step.
func (w *Workbook) Do(ops ...Op) error {
	if len(ops) == 0 {
		return nil
	}
	inverses, changes, err := w.applyBatch(ops)
	if err != nil {
		return err
	}
	if len(inverses) == 0 {
		return nil
	}
	w.history.undo = append(w.history.undo, historyEntry{inverses, w.history.revision})
	w.history.redo = nil
	w.history.nextRevision++
	w.history.revision = w.history.nextRevision
	w.publish(changes)
	return nil
}

func (w *Workbook) applyBatch(ops []Op) ([]Op, []Change, error) {
	if w.history.changes != nil {
		return nil, nil, errors.New("nested workbook edit")
	}
	w.modelMu.Lock()
	defer w.modelMu.Unlock()
	// A failed operation can also restore worksheet models.
	w.modelVersion.Add(1)
	var changes []Change
	w.history.changes = &changes
	defer func() { w.history.changes = nil }()
	inverses := make([]Op, 0, len(ops))
	for _, op := range ops {
		inverse, err := op.Apply(w)
		if err != nil {
			for i := len(inverses) - 1; i >= 0; i-- {
				_, rollbackErr := inverses[i].Apply(w)
				err = errors.Join(err, rollbackErr)
			}
			return nil, nil, err
		}
		if inverse != nil {
			inverses = append(inverses, inverse)
		}
	}
	slices.Reverse(inverses)
	return inverses, changes, nil
}

// Undo restores the previous revision and reports whether an edit was undone.
func (w *Workbook) Undo() bool {
	return w.replay(&w.history.undo, &w.history.redo)
}

// Redo reapplies the next revision and reports whether an edit was reapplied.
func (w *Workbook) Redo() bool {
	return w.replay(&w.history.redo, &w.history.undo)
}

func (w *Workbook) replay(from, to *[]historyEntry) bool {
	if len(*from) == 0 {
		return false
	}
	last := len(*from) - 1
	entry := (*from)[last]
	inverses, changes, err := w.applyBatch(entry.ops)
	if err != nil {
		return false
	}
	(*from)[last] = historyEntry{}
	*from = (*from)[:last]
	*to = append(*to, historyEntry{inverses, w.history.revision})
	w.history.revision = entry.revision
	w.publish(changes)
	return true
}

// Dirty reports whether the current revision differs from the last saved one.
func (w *Workbook) Dirty() bool { return w.history.revision != w.history.saved }

// OnChange replaces the workbook's change callback. Pass nil to remove it.
// The callback runs synchronously after the transaction is committed.
func (w *Workbook) OnChange(fn func(Change)) { w.history.onChange = fn }

func (w *Workbook) changed(change Change) {
	if w.history.changes != nil {
		*w.history.changes = append(*w.history.changes, change)
	} else {
		w.publish([]Change{change})
	}
}

func (w *Workbook) publish(changes []Change) {
	if fn := w.history.onChange; fn != nil {
		for _, change := range changes {
			fn(change)
		}
	}
}

// Structure edits can affect parts of the XLSX package beyond the worksheet
// (for example, defined names and relationships). Their inverse restores the
// complete package as well as the model.
type workbookState struct {
	structureLocked bool
	data            []byte
	sheets          []*Sheet
	model           []Sheet
	active          int
}

func (w *Workbook) checkpoint() (workbookState, error) {
	data, err := w.file.WriteToBuffer()
	if err != nil {
		return workbookState{}, err
	}
	state := workbookState{data: data.Bytes(), sheets: slices.Clone(w.sheets), active: w.active, structureLocked: w.structureLocked}
	state.model = make([]Sheet, len(w.sheets))
	for i, s := range w.sheets {
		state.model[i] = cloneSheet(s)
	}
	return state, nil
}

func cloneSheet(s *Sheet) Sheet {
	model := *s
	model.cells = make(map[int]cellRow, len(s.cells))
	for r, row := range s.cells {
		model.cells[r] = row.clone()
	}
	model.colWidths = maps.Clone(s.colWidths)
	model.rowHeights = maps.Clone(s.rowHeights)
	model.hiddenRows = maps.Clone(s.hiddenRows)
	model.filterHidden = maps.Clone(s.filterHidden)
	model.hiddenCols = maps.Clone(s.hiddenCols)
	model.merges = slices.Clone(s.merges)
	model.sparklines = slices.Clone(s.sparklines)
	model.spillAreas = maps.Clone(s.spillAreas)
	model.spill = maps.Clone(s.spill)
	for row, values := range model.spill {
		model.spill[row] = maps.Clone(values)
	}
	model.conditions = slices.Clone(s.conditions)
	return model
}

func (w *Workbook) restore(state workbookState) error {
	file, err := excelize.OpenReader(bytes.NewReader(state.data))
	if err != nil {
		if file != nil {
			_ = file.Close()
		}
		return err
	}
	_ = w.file.Close()
	w.file, w.active, w.styles = file, state.active, nil
	w.structureLocked = state.structureLocked
	w.sheets = slices.Clone(state.sheets)
	w.calc.graph = nil
	for i, sheet := range w.sheets {
		*sheet = cloneSheet(&state.model[i])
	}
	return nil
}

type restoreWorkbook struct {
	state  workbookState
	change Change
}

func (op restoreWorkbook) Apply(w *Workbook) (Op, error) {
	inverse, err := w.checkpoint()
	if err != nil {
		return nil, err
	}
	if err := w.restore(op.state); err != nil {
		return nil, err
	}
	w.changed(op.change)
	return restoreWorkbook{inverse, op.change}, nil
}

func (w *Workbook) reshape(change Change, rename [2]string, fn func() error) (Op, error) {
	before, err := w.checkpoint()
	if err != nil {
		return nil, err
	}
	if err = fn(); err == nil {
		err = w.refreshSheets(rename)
	}
	if err != nil {
		return nil, errors.Join(err, w.restore(before))
	}
	w.changed(change)
	return restoreWorkbook{before, change}, nil
}

func (w *Workbook) refreshSheets(rename [2]string) error {
	data, err := w.file.WriteToBuffer()
	if err != nil {
		return err
	}
	z, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		return err
	}
	model := Workbook{file: w.file}
	if err := model.readPackage(context.Background(), z, false); err != nil {
		return err
	}
	for i, s := range model.sheets {
		old := w.Sheet(s.name)
		if s.name == rename[1] && rename[0] != "" {
			old = w.Sheet(rename[0])
		}
		if old != nil {
			*old = *s
			model.sheets[i] = old
		}
	}
	w.sheets, w.active = model.sheets, model.active
	w.structureLocked = model.structureLocked
	w.calc.graph = nil
	return nil
}
