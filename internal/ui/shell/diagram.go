package shell

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/diagram"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

type diagramDocument struct {
	model                *diagram.Document
	scene                *diagram.Scene
	selected, connecting int
	drag                 *diagramDrag
	edit, print          bool
	draftState           *ui.Signal[string]
}

func (d *diagramDocument) draftSignal() *ui.Signal[string] {
	return formSignal(&d.draftState)
}

func (v *diagramDocument) layout() diagram.Scene {
	if v.scene == nil {
		scene := v.model.Layout()
		v.scene = &scene
	}
	return *v.scene
}

func (v *diagramDocument) changed(tab *workspace.Doc) {
	v.scene = nil
	tab.Dirty = true
}

func (v *diagramDocument) selectNode(id int) {
	v.selected = id
}

func diagramKind(k kind.Kind) bool { return k == kind.Flow || k == kind.Mind }

func diagramExtension(k kind.Kind) string {
	if k == kind.Mind {
		return ".gmind"
	}
	return ".gflow"
}

func (s *Shell) newDiagram(k kind.Kind) *workspace.Doc {
	tab := s.ws.New(k)
	mode := diagram.Flow
	if k == kind.Mind {
		mode = diagram.Mind
	}
	v := &diagramDocument{model: diagram.New(mode)}
	tab.Payload = v
	if mode == diagram.Mind {
		v.selectNode(v.model.Add(0, diagram.Process, i18n.T("addons.rootTopic"), diagram.Point{}))
	}
	return tab
}

func (s *Shell) openDiagram(path string, k kind.Kind) {
	path, err := filepath.Abs(path)
	if err != nil {
		widget.Toast(i18n.T("addons.invalidDiagram"))
		return
	}
	if existing := s.ws.FindPath(path); existing != nil {
		s.ws.Activate(existing.ID)
		s.addRecent(path)
		return
	}
	mode := diagram.Flow
	if k == kind.Mind {
		mode = diagram.Mind
	}
	file, err := os.Open(path)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	defer file.Close()
	model, err := diagram.Read(file, mode)
	if err != nil {
		widget.Toast(i18n.T("addons.invalidDiagram"))
		return
	}
	tab, err := s.ws.OpenAs(path, k)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	view := &diagramDocument{model: model}
	if len(model.Nodes) > 0 {
		view.selected = model.Nodes[0].ID
	}
	tab.Payload = view
	s.addRecent(path)
}

func (s *Shell) activeDiagram() *diagramDocument {
	v, _ := s.ws.Active().Payload.(*diagramDocument)
	return v
}

func (s *Shell) bindDiagramOutput(app *tango.App, surface *tango.Surface) {
	s.diagramOutput = func(title, name, ext string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: title, Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{{Name: strings.ToUpper(ext[1:]), Patterns: []string{"*" + ext}}}})
	}
}

func (s *Shell) diagramPath(tab *workspace.Doc, title, ext string) (string, error) {
	if s.diagramOutput == nil {
		return "", dialog.ErrCanceled
	}
	name := tab.DisplayTitle()
	if tab.Path != "" {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	path, err := s.diagramOutput(title, name+ext, ext)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", dialog.ErrCanceled
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	return filepath.Abs(path)
}

func (s *Shell) saveDiagram(tab *workspace.Doc, v *diagramDocument, saveAs bool) bool {
	path := tab.Path
	if saveAs || path == "" {
		var err error
		path, err = s.diagramPath(tab, i18n.T("shell.commands.saveAs"), diagramExtension(tab.Kind))
		if err != nil {
			s.pdfDialogError(err)
			return false
		}
	}
	if other := s.ws.FindPath(path); other != nil && other != tab {
		widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
		return false
	}
	if err := atomicfile.Write(context.Background(), path, v.model.Write); err != nil {
		widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
		return false
	}
	tab.Path, tab.Title, tab.Dirty = path, filepath.Base(path), false
	s.addRecent(path)
	return true
}

func diagramFrame(v *diagramDocument) wordPrintFrame {
	scene := v.layout()
	size := geom.Size{W: float32(scene.Bounds.W), H: float32(scene.Bounds.H)}
	frame := wordPrintFrame{size: size}
	layout.PaintDiagram(&frame.list, scene, geom.R(0, 0, size.W, size.H), 1, 0, 0)
	return frame
}

func diagramPDF(ctx context.Context, v *diagramDocument) ([]byte, error) {
	return buildWordPrintPDF(ctx, []wordPrintFrame{diagramFrame(v)}, false)
}

func (s *Shell) exportDiagram(tab *workspace.Doc, v *diagramDocument, ext string) {
	if ext == ".pdf" {
		s.exportOfficePDF()
		return
	}
	path, err := s.diagramPath(tab, i18n.T("shell.filemenu.export"), ext)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if s.ws.FindPath(path) != nil {
		widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
		return
	}
	err = atomicfile.Write(context.Background(), path, func(w io.Writer) error {
		if ext == ".svg" {
			return v.layout().WriteSVG(w)
		}
		return writeFramePNG(w, diagramFrame(v))
	})
	if err != nil {
		widget.Toast(i18n.T("shell.ofd.couldnTExport") + err.Error())
		return
	}
	widget.Toast(i18n.T("addons.exported"))
}

func writeFramePNG(w io.Writer, frame wordPrintFrame) error {
	img, err := renderWordPrintPage(frame, 2, false)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

func (s *Shell) diagramInsertTargets(v *diagramDocument) []widget.MenuItem {
	var items []widget.MenuItem
	for _, tab := range s.ws.Docs() {
		switch target := tab.Payload.(type) {
		case *wordDocument:
			if target.editor == nil || target.editor.Document.Settings.ReadOnly {
				continue
			}
		case *pptDocument:
			if target.current() == nil {
				continue
			}
		default:
			continue
		}
		items = append(items, widget.MenuItem{Label: tab.DisplayTitle(), Run: func() {
			if s.insertDiagram(v, tab) {
				s.ws.Activate(tab.ID)
			}
		}})
	}
	return items
}

func (s *Shell) insertDiagram(v *diagramDocument, dest *workspace.Doc) bool {
	var out bytes.Buffer
	if err := writeFramePNG(&out, diagramFrame(v)); err != nil {
		widget.Toast(i18n.T("shell.ofd.couldnTExport") + err.Error())
		return false
	}
	data := out.Bytes()
	switch target := dest.Payload.(type) {
	case *wordDocument:
		if s.insertWordImageData(target, data, false) {
			dest.Dirty = target.editor.Dirty()
			return true
		}
	case *pptDocument:
		if target.insertImage(data) {
			target.changed(dest)
			return true
		}
	}
	return false
}

var diagramShapes = []struct {
	shape diagram.Shape
	key   string
	icon  string
}{
	{diagram.Process, "addons.process", "shape"},
	{diagram.Decision, "addons.decision", "shape"},
	{diagram.Terminator, "addons.terminator", "check"},
	{diagram.Data, "addons.data", "grid"},
}

func (s *Shell) diagramNewItems() []widget.MenuItem {
	return []widget.MenuItem{
		{Label: kind.Flow.DisplayLabel(), Icon: "shape", Run: func() { s.newDiagram(kind.Flow) }},
		{Label: kind.Mind.DisplayLabel(), Icon: "layout", Run: func() { s.newDiagram(kind.Mind) }},
		{Label: i18n.T("addons.formDesigner"), Icon: "page1", Run: s.openFormDesigner},
		{Label: i18n.T("addons.poster"), Icon: "image", Run: func() { s.posterTemplatesOpen = true }},
	}
}

func (s *Shell) diagramFileMenu(items []widget.MenuItem, v *diagramDocument) {
	for index, action := range map[int]string{4: "save", 5: "saveas", 9: "print"} {
		items[index].Run = func() { _ = s.reg.Run(action) }
	}
	items[8].Run = func() { v.print = true }
	items[6].Sub = func() []widget.MenuItem {
		return []widget.MenuItem{
			{Label: i18n.T("shell.filemenu.exportAsPdf"), Run: s.exportOfficePDF},
			{Label: i18n.T("addons.exportPng"), Run: func() { s.exportDiagram(s.ws.Active(), v, ".png") }},
			{Label: i18n.T("addons.exportSvg"), Run: func() { s.exportDiagram(s.ws.Active(), v, ".svg") }},
		}
	}
	items[12].Disabled = true
	items[14].Disabled = true
}

func diagramTabs(k kind.Kind) []ribbon.Tab {
	var items []ribbon.Item
	if k == kind.Flow {
		for _, shape := range diagramShapes {
			items = append(items, ribbon.B(i18n.T(shape.key), shape.icon, "diagram:"+string(shape.shape)))
		}
		items = append(items, ribbon.B(i18n.T("addons.connect"), "link", "diagram:connect"))
	} else {
		items = append(items, ribbon.B(i18n.T("addons.addChild"), "new", "diagram:child"),
			ribbon.B(i18n.T("addons.addSibling"), "new", "diagram:sibling"),
			ribbon.B(i18n.T("addons.collapseExpand"), "cols", "diagram:fold"))
	}
	items = append(items, ribbon.Sep(), ribbon.B(i18n.T("shell.commands.save"), "save", "save"),
		ribbon.B(i18n.T("shell.filemenu.exportAsPdf"), "page1", "diagram:pdf"),
		ribbon.B(i18n.T("addons.exportPng"), "image", "diagram:png"),
		ribbon.B(i18n.T("addons.exportSvg"), "share", "diagram:svg"))
	return []ribbon.Tab{{Name: "ribbon.tab.home", Items: items}}
}

func (s *Shell) registerDiagramCommands(add func(command.Command)) {
	seen := map[string]bool{}
	for _, k := range []kind.Kind{kind.Flow, kind.Mind} {
		for _, item := range diagramTabs(k)[0].Items {
			if !strings.HasPrefix(item.Action, "diagram:") || seen[item.Action] {
				continue
			}
			seen[item.Action] = true
			action := strings.TrimPrefix(item.Action, "diagram:")
			add(command.Command{ID: item.Action, Label: item.Label, Enabled: func() bool {
				return s.diagramCommandEnabled(action)
			}, Run: func(string) { s.diagramCommand(action) }})
		}
	}
}

func (s *Shell) diagramCommandEnabled(action string) bool {
	v := s.activeDiagram()
	if v == nil {
		return false
	}
	n := v.model.Find(v.selected)
	switch action {
	case "child":
		return v.model.Type == diagram.Mind && (n != nil || len(v.model.Nodes) == 0)
	case "sibling":
		return v.model.Type == diagram.Mind && n != nil && n.Parent != 0
	case "fold":
		for _, n := range v.layout().Nodes {
			if n.ID == v.selected {
				return n.HasChildren
			}
		}
		return false
	case "connect":
		return v.model.Type == diagram.Flow && n != nil && len(v.model.Nodes) > 1
	case "pdf", "png", "svg":
		return true
	default:
		return v.model.Type == diagram.Flow && len(v.model.Nodes) < diagram.MaxNodes
	}
}

func (s *Shell) diagramCommand(action string) {
	v, tab := s.activeDiagram(), s.ws.Active()
	switch action {
	case "child", "sibling":
		v.add(tab, diagram.Process, action == "sibling")
	case "fold":
		if v.model.Toggle(v.selected) {
			v.changed(tab)
		}
	case "connect":
		if v.connecting == v.selected {
			v.connecting = 0
		} else {
			v.connecting = v.selected
		}
	case "pdf", "png", "svg":
		s.exportDiagram(tab, v, "."+action)
	default:
		v.add(tab, diagram.Shape(action), false)
	}
}

func (v *diagramDocument) add(tab *workspace.Doc, shape diagram.Shape, sibling bool) {
	n := len(v.model.Nodes)
	parent := 0
	pos := diagram.Point{X: 40 + n%3*188, Y: 52 + n/3*108}
	label := i18n.T("addons.newTopic")
	if v.model.Type == diagram.Flow {
		for _, entry := range diagramShapes {
			if entry.shape == shape {
				label = i18n.T(entry.key)
				break
			}
		}
	} else if current := v.model.Find(v.selected); current != nil {
		parent = current.ID
		if sibling {
			parent = current.Parent
		}
	} else if n == 0 {
		label = i18n.T("addons.rootTopic")
	}
	if id := v.model.Add(parent, shape, label, pos); id != 0 {
		v.selectNode(id)
		v.changed(tab)
	}
}

func (s *Shell) printDiagram(v *diagramDocument) {
	if s.pdf.print == nil {
		return
	}
	raw, err := diagramPDF(context.Background(), v)
	if err == nil {
		err = s.pdf.print(raw, 1)
	}
	if err != nil && !errors.Is(err, dialog.ErrCanceled) {
		widget.Toast(i18n.T("word.print.couldnTPrint") + err.Error())
	}
}

func (s *Shell) openDiagramTargetMenu(c *ui.Context, at geom.Point, v *diagramDocument) {
	widget.OpenMenu(c, "diagram-insert", s.diagramInsertTargets(v), at)
}
