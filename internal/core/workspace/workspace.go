package workspace

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

var ErrUnsupported = errors.New("暂不支持此格式")

const (
	MinZoom     = 50
	MaxZoom     = 200
	DefaultZoom = 100
	ZoomStep    = 10
)

type Doc struct {
	ID             string
	Kind           kind.Kind
	Path           string
	Title          string
	Dirty          bool
	Pinned         bool
	Zoom           int
	RibbonTab      string
	Payload        any
	ConvertOnSave  bool
	PartialContent bool
	untitledNumber int
	views          int
	zoomRevision   *ui.Signal[struct{}]
}

func (d *Doc) ViewCount() int { return d.views }

// ObserveZoom registers a dependency on this document's zoom.
func (d *Doc) ObserveZoom(c *ui.Context) {
	if d.zoomRevision == nil {
		d.zoomRevision = ui.NewSignal(struct{}{})
	}
	d.zoomRevision.Get(c)
}

// DisplayTitle renders generated titles in the current interface language.
func (d *Doc) DisplayTitle() string {
	if d.Kind == kind.Home || d.Kind == kind.AI || d.Kind == kind.Tools {
		return d.Kind.DisplayLabel()
	}
	if d.Path != "" || d.untitledNumber == 0 {
		return d.Title
	}
	number := i18n.FormatNumber(d.untitledNumber)
	switch d.Kind {
	case kind.DOC:
		return i18n.T("workspace.untitledWord", "number", number)
	case kind.XLS:
		return i18n.T("workspace.untitledSheet", "number", number)
	case kind.PPT:
		return i18n.T("workspace.untitledSlides", "number", number)
	default:
		return i18n.T("workspace.untitledOther", "type", d.Kind.DisplayLabel(), "number", number)
	}
}

type Workspace struct {
	docs     []*Doc
	active   string
	serial   uint64
	untitled map[kind.Kind]int
}

func New() *Workspace {
	return &Workspace{
		docs:     []*Doc{{ID: "home", Kind: kind.Home, Title: "首页", Zoom: DefaultZoom}},
		active:   "home",
		untitled: make(map[kind.Kind]int),
	}
}

func (w *Workspace) Open(path string) (*Doc, error) {
	k, ok := kind.FromPath(path)
	if !ok {
		return nil, ErrUnsupported
	}
	return w.OpenAs(path, k)
}

// OpenAs registers the document type identified by the reader.
func (w *Workspace) OpenAs(path string, k kind.Kind) (*Doc, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if d := w.FindPath(path); d != nil {
		w.active = d.ID
		return d, nil
	}
	return w.append(k, path, filepath.Base(path)), nil
}

func (w *Workspace) FindPath(absPath string) *Doc {
	for _, d := range w.docs {
		if d.Path == absPath || runtime.GOOS == "windows" && strings.EqualFold(d.Path, absPath) {
			return d
		}
	}
	return nil
}

func (w *Workspace) OpenPanel(k kind.Kind) *Doc {
	for _, d := range w.docs {
		if d.Kind == k {
			w.active = d.ID
			return d
		}
	}
	return w.append(k, "", k.Label())
}

func (w *Workspace) New(k kind.Kind) *Doc {
	title := k.Label()
	if k == kind.DOC {
		title = "文字文档"
	}
	w.untitled[k]++
	doc := w.append(k, "", fmt.Sprintf("未命名%s %d", title, w.untitled[k]))
	doc.untitledNumber = w.untitled[k]
	return doc
}

func (w *Workspace) append(k kind.Kind, path, title string) *Doc {
	var id string
	for {
		w.serial++
		id = fmt.Sprintf("doc-%d", w.serial)
		if w.find(id) == nil {
			break
		}
	}
	d := &Doc{ID: id, Kind: k, Path: path, Title: title, Zoom: DefaultZoom, RibbonTab: "ribbon.tab.home", views: 1}
	w.docs = append(w.docs, d)
	w.active = d.ID
	return d
}

// Share attaches the same document to another workspace.
func (w *Workspace) Share(doc *Doc) bool {
	if doc == nil || doc.ID == "home" || doc.views == 0 || w.find(doc.ID) != nil ||
		(doc.Path != "" && w.FindPath(doc.Path) != nil) {
		return false
	}
	doc.views++
	if doc.Pinned {
		i := 1
		for i < len(w.docs) && w.docs[i].Pinned {
			i++
		}
		w.docs = slices.Insert(w.docs, i, doc)
	} else {
		w.docs = append(w.docs, doc)
	}
	w.active = doc.ID
	return true
}

func (w *Workspace) Close(id string) (needConfirm bool) {
	if d := w.find(id); d != nil && d.ID != "home" && d.Dirty && d.views < 2 {
		return true
	}
	w.ForceClose(id)
	return false
}

func (w *Workspace) ForceClose(id string) {
	i := w.index(id)
	if i <= 0 {
		return
	}
	w.docs[i].views--
	w.docs = slices.Delete(w.docs, i, i+1)
	if id == w.active {
		w.active = w.docs[min(i, len(w.docs)-1)].ID
	}
}

func (w *Workspace) CloseOthers(id string) {
	if w.find(id) == nil {
		return
	}
	for _, d := range w.Docs() {
		if d.ID != id {
			w.Close(d.ID)
		}
	}
}

func (w *Workspace) CloseRight(id string) {
	i := w.index(id)
	if i < 0 {
		return
	}
	for _, d := range w.Docs()[i+1:] {
		w.Close(d.ID)
	}
}

func (w *Workspace) Activate(id string) {
	if w.find(id) != nil {
		w.active = id
	}
}

func (w *Workspace) Move(from, to int) {
	if from <= 0 || to <= 0 || from >= len(w.docs) || to >= len(w.docs) || from == to {
		return
	}
	if w.docs[from].Pinned != w.docs[to].Pinned {
		return
	}
	w.move(from, to)
}

func (w *Workspace) Pin(id string) {
	from := w.index(id)
	if from <= 0 {
		return
	}
	d := w.docs[from]
	end := 1
	for end < len(w.docs) && w.docs[end].Pinned {
		end++
	}
	if d.Pinned {
		end--
	}
	d.Pinned = !d.Pinned
	w.move(from, end)
}

func (w *Workspace) move(from, to int) {
	d := w.docs[from]
	if from < to {
		copy(w.docs[from:to], w.docs[from+1:to+1])
	} else {
		copy(w.docs[to+1:from+1], w.docs[to:from])
	}
	w.docs[to] = d
}

func (w *Workspace) Active() *Doc {
	return w.find(w.active)
}

func (w *Workspace) Docs() []*Doc {
	return slices.Clone(w.docs)
}

func (d *Doc) MinZoom() int {
	if d.Kind == kind.PPT {
		return 25
	}
	return MinZoom
}

func (w *Workspace) SetZoom(id string, v int) {
	if d := w.find(id); d != nil {
		zoom := max(d.MinZoom(), min(MaxZoom, v))
		if zoom != d.Zoom {
			d.Zoom = zoom
			if d.zoomRevision != nil {
				d.zoomRevision.Notify()
			}
		}
	}
}

func (w *Workspace) index(id string) int {
	return slices.IndexFunc(w.docs, func(d *Doc) bool { return d.ID == id })
}

func (w *Workspace) find(id string) *Doc {
	if i := w.index(id); i >= 0 {
		return w.docs[i]
	}
	return nil
}
