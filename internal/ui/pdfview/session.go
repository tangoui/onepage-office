package pdfview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
)

const maxUndo = 60

var ErrExternalChange = i18n.Error("pdfview.theFileWasModifiedByAnotherProgram")
var errReadOnly = i18n.Error("pdfview.theFixedLayoutDocumentIsReadOnly")

type Session struct {
	readOnly bool
	mu       sync.Mutex
	eng      engine.Engine
	doc      engine.Doc
	path     string
	dir      string
	password string
	original os.FileInfo
	rev      int
	state    int
	saved    int
	past     []change
	future   []change
}

type change struct {
	undo, redo    func() error
	discard       func()
	before, after int
	eraseOnSave   bool
}

func Open(ctx context.Context, eng engine.Engine, path, password string) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return nil, err
	}

	dir, err := os.MkdirTemp("", "onepage-office-pdf-")
	if err != nil {
		return nil, err
	}
	s := &Session{eng: eng, path: path, dir: dir, password: password, original: info}
	work := filepath.Join(dir, "working.pdf")
	if err := atomicfile.Write(ctx, work, func(w io.Writer) error {
		_, err := io.Copy(w, contextReader{ctx: ctx, Reader: in})
		return err
	}); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.doc, err = eng.Open(ctx, work, password)
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	if err := os.Remove(work); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// OpenReadOnly takes ownership of a fixed-layout document for viewing and
// exporting through the same page cache and selection workflows as PDF.
func OpenReadOnly(doc engine.Doc) *Session {
	return &Session{doc: doc, readOnly: true}
}

func (s *Session) ReadOnly() bool { return s.readOnly }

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

// Doc is valid until the next page operation or Close. Use WithDoc to
// coordinate concurrent readers with edits and close operations.
func (s *Session) Doc() engine.Doc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc
}

func (s *Session) WithDoc(fn func(engine.Doc) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc == nil {
		return engine.ErrClosed
	}
	return fn(s.doc)
}

// WithRevision calls fn only if the working document is still at revision.
func (s *Session) WithRevision(revision int, fn func(engine.Doc) error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc == nil || s.rev != revision {
		return false, nil
	}
	return true, fn(s.doc)
}

func (s *Session) Rev() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rev
}

func (s *Session) Dirty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state != s.saved
}

func (s *Session) remember(edit change) {
	s.rev++
	edit.before, edit.after = s.state, s.rev
	s.state = edit.after
	for _, abandoned := range s.future {
		if abandoned.discard != nil {
			abandoned.discard()
		}
	}
	s.future = nil
	s.past = append(s.past, edit)
	if len(s.past) > maxUndo {
		if old := s.past[0]; old.discard != nil {
			old.discard()
		}
		s.past = slices.Delete(s.past, 0, 1)
	}
}

func (s *Session) Undo() bool {
	return s.travel(false)
}

func (s *Session) Redo() bool {
	return s.travel(true)
}

func (s *Session) travel(redo bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	from, to := &s.past, &s.future
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 || s.doc == nil {
		return false
	}
	last := len(*from) - 1
	edit := (*from)[last]
	run, state := edit.undo, edit.before
	if redo {
		run, state = edit.redo, edit.after
	}
	if err := run(); err != nil {
		return false
	}
	*from = slices.Delete(*from, last, last+1)
	*to = append(*to, edit)
	s.rev++
	s.state = state
	return true
}

func (s *Session) AddAnnot(ctx context.Context, page int, a engine.Annot) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return "", errReadOnly
	}
	if s.doc == nil {
		return "", engine.ErrClosed
	}
	a = cloneAnnot(a)
	setModified(&a)
	id, err := s.doc.AddAnnot(ctx, page, a)
	if err != nil {
		return "", err
	}
	a.ID = id
	bg := context.Background()
	s.remember(change{
		undo: func() error { return s.doc.DeleteAnnot(bg, page, id) },
		redo: func() error { _, err := s.doc.AddAnnot(bg, page, a); return err },
	})
	return id, nil
}

func (s *Session) UpdateAnnot(ctx context.Context, page int, a engine.Annot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errReadOnly
	}
	before, err := s.findAnnot(ctx, page, a.ID)
	if err != nil {
		return err
	}
	a = cloneAnnot(a)
	setModified(&a)
	if err := s.doc.UpdateAnnot(ctx, page, a); err != nil {
		return err
	}
	bg := context.Background()
	s.remember(change{
		undo: func() error { return s.doc.UpdateAnnot(bg, page, before) },
		redo: func() error { return s.doc.UpdateAnnot(bg, page, a) },
	})
	return nil
}

func (s *Session) DeleteAnnot(ctx context.Context, page int, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errReadOnly
	}
	before, err := s.findAnnot(ctx, page, id)
	if err != nil {
		return err
	}
	if err := s.doc.DeleteAnnot(ctx, page, id); err != nil {
		return err
	}
	bg := context.Background()
	s.remember(change{
		undo: func() error { _, err := s.doc.AddAnnot(bg, page, before); return err },
		redo: func() error { return s.doc.DeleteAnnot(bg, page, id) },
	})
	return nil
}

func setModified(a *engine.Annot) {
	if a.Modified.IsZero() {
		a.Modified = time.Now()
	}
}

func cloneAnnot(a engine.Annot) engine.Annot {
	a.Replies = slices.Clone(a.Replies)
	a.QuadRects = slices.Clone(a.QuadRects)
	a.Image = slices.Clone(a.Image)
	a.Ink = slices.Clone(a.Ink)
	for i := range a.Ink {
		a.Ink[i] = slices.Clone(a.Ink[i])
	}
	return a
}

func (s *Session) findAnnot(ctx context.Context, page int, id string) (engine.Annot, error) {
	if s.doc == nil {
		return engine.Annot{}, engine.ErrClosed
	}
	items, err := s.doc.Annotations(ctx, page)
	if err != nil {
		return engine.Annot{}, err
	}
	for _, a := range items {
		if a.ID == id {
			return cloneAnnot(a), nil
		}
	}
	return engine.Annot{}, engine.ErrAnnot
}

// Page operations take one-based page numbers, matching the PDF tools.
func (s *Session) Rotate(pages []int, deg int) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		return ops.Rotate(ctx, in, out, pages, (deg%360+360)%360)
	})
}

func (s *Session) DeletePages(pages []int) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		if err := validatePages(pages, s.doc.PageCount()); err != nil {
			return err
		}
		if len(pages) == s.doc.PageCount() {
			return errors.New(i18n.T("pdfview.youCanTDeleteAllPages"))
		}
		return ops.Delete(ctx, in, out, pages)
	})
}

func (s *Session) InsertBlank(after int) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		w, h := s.doc.PageSize(max(0, after-1))
		return ops.InsertBlank(ctx, in, out, after, w, h)
	})
}

// Move inserts the selected pages, in caller order, before a page in the
// original order. Pass PageCount()+1 to move the selection to the end.
func (s *Session) Move(pages []int, before int) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		n := s.doc.PageCount()
		if err := validatePages(pages, n); err != nil {
			return err
		}
		if before < 1 || before > n+1 {
			return engine.ErrPage
		}
		order := make([]int, 0, n)
		for i := 1; i <= n+1; i++ {
			if i == before {
				order = append(order, pages...)
			}
			if i <= n && !slices.Contains(pages, i) {
				order = append(order, i)
			}
		}
		if slices.IsSorted(order) {
			return errUnchanged
		}
		return ops.Reorder(ctx, in, out, order)
	})
}

func (s *Session) Extract(pages []int, out string, eachFile bool) error {
	if s.readOnly {
		return errReadOnly
	}
	return s.WithDoc(func(doc engine.Doc) error {
		if !engine.SecurityOf(doc).Annotate {
			return errors.New(i18n.T("pdfview.thisDocumentDoesNotAllowAddingOrEditing"))
		}
		if !engine.SecurityOf(doc).Annotate {
			return errors.New(i18n.T("pdfview.thisDocumentDoesNotAllowAddingOrEditing"))
		}
		if !engine.SecurityOf(doc).Annotate {
			return errors.New(i18n.T("pdfview.thisDocumentDoesNotAllowAddingOrEditing"))
		}
		if err := validatePages(pages, doc.PageCount()); err != nil {
			return err
		}
		files, cleanup, err := s.stage()
		if err != nil {
			return err
		}
		defer cleanup()
		ctx := ops.WithPassword(context.Background(), s.password)
		if err := doc.Save(ctx, files[0]); err != nil {
			return err
		}
		if !eachFile {
			return ops.Extract(ctx, files[0], out, pages)
		}
		base := strings.TrimSuffix(filepath.Base(s.path), filepath.Ext(s.path))
		for _, page := range pages {
			path := filepath.Join(out, fmt.Sprintf("%s-%d.pdf", base, page))
			if err := ops.Extract(ctx, files[0], path, []int{page}); err != nil {
				return err
			}
		}
		return nil
	})
}

func validatePages(pages []int, count int) error {
	if len(pages) == 0 {
		return engine.ErrPage
	}
	seen := make(map[int]bool, len(pages))
	for _, p := range pages {
		if p < 1 || p > count || seen[p] {
			return engine.ErrPage
		}
		seen[p] = true
	}
	return nil
}

var errUnchanged = errors.New("pdfview: page order is unchanged")

func (s *Session) editPages(transform func(context.Context, string, string) error) error {
	return s.editDocument(context.Background(), false, func(ctx context.Context, _ engine.Doc, in, out string) error {
		return transform(ops.WithPassword(ctx, s.password), in, out)
	})
}

func (s *Session) ApplyRedactions(ctx context.Context, regions map[int][]engine.Rect) error {
	return s.Rewrite(ctx, true, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.ApplyRedactions(ctx, doc, regions)
	})
}

func (s *Session) Rewrite(ctx context.Context, eraseOnSave bool, rewrite func(context.Context, engine.Doc) ([]byte, error)) error {
	return s.editDocument(ctx, eraseOnSave, func(ctx context.Context, doc engine.Doc, _, out string) error {
		data, err := rewrite(ctx, doc)
		if err != nil {
			return err
		}
		return atomicfile.Write(ctx, out, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
	})
}

func (s *Session) editDocument(ctx context.Context, eraseOnSave bool, transform func(context.Context, engine.Doc, string, string) error) error {
	return s.WithDoc(func(doc engine.Doc) error {
		if s.readOnly {
			return errReadOnly
		}
		if !engine.SecurityOf(doc).Edit {
			return errors.New(i18n.T("pdfview.thisDocumentDoesNotAllowEditingContent"))
		}
		files, cleanup, err := s.stage()
		if err != nil {
			return err
		}
		keep := false
		defer func() {
			if !keep {
				cleanup()
			}
		}()
		if err := doc.Save(ctx, files[0]); err != nil {
			return err
		}
		if err := transform(ctx, doc, files[0], files[1]); err != nil {
			if errors.Is(err, errUnchanged) {
				return nil
			}
			return err
		}
		if err := s.restore(ctx, files[1]); err != nil {
			return err
		}
		bg := context.Background()
		s.remember(change{
			undo:        func() error { return s.restore(bg, files[0]) },
			redo:        func() error { return s.restore(bg, files[1]) },
			discard:     cleanup,
			eraseOnSave: eraseOnSave,
		})
		keep = true
		return nil
	})
}

func (s *Session) stage() ([2]string, func(), error) {
	dir, err := os.MkdirTemp(s.dir, "edit-")
	if err != nil {
		return [2]string{}, nil, err
	}
	return [2]string{filepath.Join(dir, "before.pdf"), filepath.Join(dir, "after.pdf")}, func() { _ = os.RemoveAll(dir) }, nil
}

func (s *Session) restore(ctx context.Context, file string) error {
	doc, err := s.eng.Open(ctx, file, s.password)
	if err != nil {
		return err
	}
	old := s.doc
	s.doc = doc
	_ = old.Close()
	return nil
}

func (s *Session) SourceInfo() os.FileInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.original
}

func (s *Session) Save(ctx context.Context) error {
	return s.WithDoc(func(doc engine.Doc) error {
		if s.readOnly {
			return errReadOnly
		}
		current, err := os.Stat(s.path)
		if os.IsNotExist(err) {
			return ErrExternalChange
		}
		if err != nil {
			return err
		}
		if s.original == nil || !os.SameFile(current, s.original) || current.Size() != s.original.Size() || !current.ModTime().Equal(s.original.ModTime()) {
			return ErrExternalChange
		}
		return s.save(ctx, doc, s.path)
	})
}

func (s *Session) SaveAs(ctx context.Context, path string) error {
	return s.WithDoc(func(doc engine.Doc) error {
		if s.readOnly {
			return errReadOnly
		}
		return s.save(ctx, doc, path)
	})
}

func (s *Session) save(ctx context.Context, doc engine.Doc, path string) error {
	if err := doc.Save(ctx, path); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	s.path, s.saved, s.original = path, s.state, info
	for i := len(s.past) - 1; i >= 0; i-- {
		if !s.past[i].eraseOnSave {
			continue
		}
		for _, edit := range s.past[:i+1] {
			if edit.discard != nil {
				edit.discard()
			}
		}
		s.past = slices.Delete(s.past, 0, i+1)
		break
	}
	return nil
}

func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var err error
	if s.doc != nil {
		err = s.doc.Close()
		s.doc = nil
	}
	s.past, s.future, s.password = nil, nil, ""
	if s.dir != "" {
		err = errors.Join(err, os.RemoveAll(s.dir))
	}
	return err
}

func (s *Session) Duplicate(pages []int) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		n := s.doc.PageCount()
		if err := validatePages(pages, n); err != nil {
			return err
		}
		selected := filepath.Join(filepath.Dir(out), "selected.pdf")
		defer os.Remove(selected)
		if err := ops.Extract(ctx, in, selected, pages); err != nil {
			return err
		}
		return s.insertPDFs(ctx, in, out, n, pages[len(pages)-1], []string{selected})
	})
}

func (s *Session) LayoutPages(count int) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		return ops.LayoutPages(ctx, in, out, count)
	})
}

func (s *Session) InsertFiles(after int, paths []string) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		n := s.doc.PageCount()
		if after < 0 || after > n || len(paths) == 0 {
			return engine.ErrPage
		}
		return s.insertPDFs(ctx, in, out, n, after, paths)
	})
}

func (s *Session) insertPDFs(ctx context.Context, in, out string, n, after int, paths []string) error {
	merged := filepath.Join(filepath.Dir(out), "merged.pdf")
	defer os.Remove(merged)
	if err := ops.Merge(ctx, merged, append([]string{in}, paths...)...); err != nil {
		return err
	}
	doc, err := s.eng.Open(ctx, merged, "")
	if err != nil {
		return err
	}
	count := doc.PageCount()
	if err := doc.Close(); err != nil {
		return err
	}
	order := make([]int, 0, count)
	for i := 1; i <= after; i++ {
		order = append(order, i)
	}
	for i := n + 1; i <= count; i++ {
		order = append(order, i)
	}
	for i := after + 1; i <= n; i++ {
		order = append(order, i)
	}
	return ops.Reorder(ctx, merged, out, order)
}

// WriteCopy serializes the current document without updating its save point.
func (s *Session) WriteCopy(ctx context.Context, path string) error {
	return s.WithDoc(func(doc engine.Doc) error { return doc.Save(ctx, path) })
}
