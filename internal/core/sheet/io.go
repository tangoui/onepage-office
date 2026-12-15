package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/pdf/perftrace"
)

// Workbook owns the editable sheets and original spreadsheet package. Use it
// and its sheets serially. Recalc may run while the model is read.
type Workbook struct {
	structureLocked bool
	file            *excelize.File
	sheets          []*Sheet
	styles          map[int]Style
	active          int
	history         history
	calc            calculation
	modelMu         sync.RWMutex // Protects bounded background reads from edits and history restores.
	modelVersion    atomic.Uint64
}

// NewWorkbook returns a blank workbook with one worksheet.
func NewWorkbook() *Workbook {
	s := newSheet("Sheet1")
	s.part = "xl/worksheets/sheet1.xml"
	return &Workbook{file: excelize.NewFile(), sheets: []*Sheet{s}}
}

// Sheets returns the worksheets in display order.
func (w *Workbook) Sheets() []*Sheet { return slices.Clone(w.sheets) }

// Sheet looks up a worksheet by its case-insensitive Excel name.
func (w *Workbook) Sheet(name string) *Sheet {
	for _, s := range w.sheets {
		if strings.EqualFold(s.name, name) {
			return s
		}
	}
	return nil
}

// ActiveSheet returns the sheet used for CSV export.
func (w *Workbook) ActiveSheet() *Sheet { return w.sheets[w.active] }

// SetActiveSheet changes the current worksheet.
func (w *Workbook) SetActiveSheet(name string) error {
	for i, s := range w.sheets {
		if strings.EqualFold(s.name, name) {
			w.active = i
			index, err := w.file.GetSheetIndex(s.name)
			if err != nil {
				return err
			}
			w.file.SetActiveSheet(index)
			return nil
		}
	}
	return fmt.Errorf("unknown worksheet %q", name)
}

// Close releases temporary storage used by the workbook.
func (w *Workbook) Close() error { return w.file.Close() }

// Open opens an XLSX-family workbook or a CSV. The source file is opened read-only.
func Open(ctx context.Context, path string) (*Workbook, error) {
	return OpenWithPassword(ctx, path, "")
}

func OpenWithPassword(ctx context.Context, path, password string) (*Workbook, error) {
	if strings.EqualFold(filepath.Ext(path), ".csv") {
		return OpenCSV(ctx, path)
	}
	return openXLSX(ctx, path, password)
}

// OpenXLSX loads an OOXML workbook regardless of its filename extension.
func OpenXLSX(ctx context.Context, path string) (*Workbook, error) {
	return openXLSX(ctx, path, "")
}

func openXLSX(ctx context.Context, path, password string) (*Workbook, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	source, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return nil, err
	}
	reader, size, err := agile.Reader(ctx, source, info.Size(), password)
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(reader, size)
	if err != nil {
		return nil, err
	}
	unpack := perftrace.Start(ctx, "xlsx_unpack")
	file, err := excelize.OpenReader(contextReader{ctx, io.NewSectionReader(reader, 0, size)}, excelize.Options{UnzipXMLSizeLimit: 64 << 20})
	unpack()
	if err != nil {
		if file != nil {
			_ = file.Close()
		}
		return nil, err
	}
	book := &Workbook{file: file}
	read := perftrace.Start(ctx, "xlsx_parse_and_model")
	err = book.readPackage(ctx, z, true)
	read()
	if err != nil {
		_ = book.Close()
		return nil, err
	}
	return book, nil
}

// Save writes a file in the destination directory, then atomically replaces
// the destination. A .csv destination exports the current worksheet's values.
func (w *Workbook) Save(ctx context.Context, path string) error {
	return w.SaveWithPassword(ctx, path, "")
}

func (w *Workbook) SaveWithPassword(ctx context.Context, path, password string) error {
	if err := w.WriteCopyWithPassword(ctx, path, password); err != nil {
		return err
	}
	w.history.saved = w.history.revision
	return nil
}

// WriteCopy exports a workbook without advancing its saved revision.
func (w *Workbook) WriteCopy(ctx context.Context, path string) error {
	return w.WriteCopyWithPassword(ctx, path, "")
}

func (w *Workbook) WriteCopyWithPassword(ctx context.Context, path, password string) error {
	if password != "" {
		if strings.EqualFold(filepath.Ext(path), ".csv") {
			return errors.New("CSV 文件不支持加密，请另存为 Excel 工作簿")
		}
		return agile.Save(ctx, path, password, func(out io.Writer) error { return w.writeXLSX(ctx, out) })
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	mode := os.FileMode(0600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".onepage-office-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	out := contextWriter{ctx, f}
	if strings.EqualFold(filepath.Ext(path), ".csv") {
		err = w.writeCSV(out)
	} else {
		err = w.writeXLSX(ctx, out)
	}
	if err != nil {
		return err
	}
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return nil
}

func (w *Workbook) writeXLSX(ctx context.Context, out io.Writer) error {
	if err := w.syncFilterRows(ctx); err != nil {
		return err
	}
	parts, cacheErr := w.cachedParts(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	file, err := w.withSpillCache()
	if err != nil {
		return err
	}
	if file != w.file {
		defer file.Close()
	}
	previous := file.ZipWriter
	file.SetZipWriter(func(writer io.Writer) excelize.ZipWriter {
		return &cacheZipWriter{ctx: ctx, Writer: zip.NewWriter(contextWriter{ctx, writer}), parts: parts}
	})
	defer file.SetZipWriter(previous)
	return file.Write(out)
}

func (w *Workbook) withSpillCache() (*excelize.File, error) {
	if !slices.ContainsFunc(w.sheets, func(s *Sheet) bool { return len(s.spillAreas) > 0 }) {
		return w.file, nil
	}
	data, err := w.file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	file, err := excelize.OpenReader(bytes.NewReader(data.Bytes()))
	if err != nil {
		return nil, err
	}
	for _, s := range w.sheets {
		if err := s.saveSpillCache(file); err != nil {
			file.Close()
			return nil, err
		}
	}
	return file, nil
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

type contextWriter struct {
	ctx context.Context
	io.Writer
}

func (w contextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}

func (w *Workbook) writeCell(s *Sheet, r, c int, cell Cell) error {
	ref := Ref{Row: r, Col: c}
	if !ref.Valid() {
		return fmt.Errorf("cell coordinates outside worksheet: %d, %d", r, c)
	}
	axis := FormatRef(ref)
	before := s.cells[r].get(c)
	if before.Value != cell.Value || before.Formula != cell.Formula {
		var err error
		switch cell.Value.Kind {
		case Empty:
			err = w.file.SetCellValue(s.name, axis, nil)
		case Number:
			err = w.file.SetCellFloat(s.name, axis, cell.Value.Num, -1, 64)
		case String:
			if cell.Formula == "" {
				err = w.file.SetCellStr(s.name, axis, cell.Value.Str)
			} else {
				err = w.file.SetCellDefault(s.name, axis, cell.Value.Str)
			}
		case Bool:
			err = w.file.SetCellBool(s.name, axis, cell.Value.Bool)
		case Error:
			err = w.file.SetCellDefault(s.name, axis, cell.Value.Str)
		default:
			return errors.New("unknown spreadsheet value kind")
		}
		if err != nil {
			return err
		}
		if cell.Formula != "" {
			if err := w.file.SetCellFormula(s.name, axis, cell.Formula); err != nil {
				return err
			}
		}
	}
	if before.StyleID != cell.StyleID {
		if err := w.file.SetCellStyle(s.name, axis, axis, cell.StyleID); err != nil {
			return err
		}
	}
	if before.Formula != cell.Formula {
		w.calc.graph = nil
	}
	s.setCell(r, c, cell)
	return nil
}

type Font struct {
	Name      string
	Size      float64
	Bold      bool
	Italic    bool
	Underline string
	Strike    bool
	Color     string
}

type BorderSide struct {
	Style int
	Color string
}

// Style describes display formatting. Colors are RGB hex, and borders are
// ordered left, right, top, bottom.
type Style struct {
	Font                  Font
	Fill                  string
	Border                [4]BorderSide
	HAlign                string
	VAlign                string
	Wrap                  bool
	NumFmt                string
	Indent                int
	TextRotation          int
	Locked, FormulaHidden bool
}

var borderNames = [...]string{"left", "right", "top", "bottom"}

// Style returns the display format for a workbook-local style ID.
func (w *Workbook) Style(id int) Style {
	if s, ok := w.styles[id]; ok {
		return s
	}
	xs, err := w.file.GetStyle(id)
	if err != nil || xs == nil {
		return Style{}
	}
	s := Style{Locked: true}
	if xs.Font != nil {
		f := xs.Font
		s.Font = Font{f.Family, f.Size, f.Bold, f.Italic, f.Underline, f.Strike,
			w.file.GetBaseColor(f.Color, f.ColorIndexed, f.ColorTheme)}
	}
	if len(xs.Fill.Color) > 0 {
		s.Fill = xs.Fill.Color[0]
	}
	for _, b := range xs.Border {
		if i := slices.Index(borderNames[:], b.Type); i >= 0 {
			s.Border[i] = BorderSide{b.Style, b.Color}
		}
	}
	if a := xs.Alignment; a != nil {
		s.HAlign, s.VAlign, s.Wrap = a.Horizontal, a.Vertical, a.WrapText
		s.Indent = a.Indent
		s.TextRotation = a.TextRotation
	}
	if xs.Protection != nil {
		s.Locked, s.FormulaHidden = xs.Protection.Locked, xs.Protection.Hidden
	}
	if xs.CustomNumFmt != nil {
		s.NumFmt = *xs.CustomNumFmt
	} else {
		s.NumFmt = standardNumberFormats[xs.NumFmt]
	}
	if w.styles == nil {
		w.styles = make(map[int]Style)
	}
	w.styles[id] = s
	return s
}

var standardNumberFormats = map[int]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy",
	18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss",
	22: "m/d/yy h:mm", 37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)",
	39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

func setIndex[K comparable, V any](m *map[K]V, i K, value V) {
	if *m == nil {
		*m = make(map[K]V)
	}
	(*m)[i] = value
}
