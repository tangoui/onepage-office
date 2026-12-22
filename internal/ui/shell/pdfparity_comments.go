package shell

import (
	"context"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) bindPDFAnnotationTransfer(app *tango.App, surface *tango.Surface) {
	s.pdf.pickAnnotations = func() ([]string, error) {
		return dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("pdf.parity.importAnnotations"),
			Filters: []dialog.FileFilter{{Name: i18n.T("pdf.parity.annotationFiles"), Patterns: []string{"*.json", "*.fdf", "*.xfdf"}}}})
	}
}

func (s *Shell) registerPDFAnnotationManagement(add func(command.Command)) {
	add(command.Command{ID: "pd:annot-manage", Label: i18n.T("pdf.parity.annotations"), Enabled: s.pdfEditable,
		Run: func(string) { s.showPDFAnnotationFilters(s.activePDF()) }})
}

func (s *Shell) showPDFAnnotationFilters(v *pdfDocument) {
	s.flags["pdfSide"] = true
	v.SideTab = 2
	s.loadPDFAnnots(v)
}

func (s *Shell) openPDFAnnotationManagement(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil || v.fixed != nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("pdf.dropdown.annotates"):
		items = []widget.MenuItem{
			s.pdfAnnotationColorMenu(v, "ribbon.toolbar.highlight2", "hl", "hl"),
			s.pdfAnnotationColorMenu(v, "pdf.dropdown.areaHighlight", "hl", "areaHighlight"),
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.pen", "pen", "tool:pen"),
			s.pdfRibbonMenuAction(c, "pdf.parity.typewriter", "text", "pd:typewriter"),
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.textBox", "textbox", "tool:text"),
			{Label: i18n.T("ribbon.toolbar.shapes"), Icon: "shape", Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					s.pdfRibbonMenuAction(c, "pdf.side.line", "line", "tool:line"),
					s.pdfRibbonMenuAction(c, "ribbon.toolbar.arrow", "next", "tool:arrow"),
					s.pdfRibbonMenuAction(c, "ribbon.toolbar.rectangle", "shape", "tool:rect"),
					s.pdfRibbonMenuAction(c, "ribbon.toolbar.oval", "shape", "tool:ellipse"),
				}
			}},
			s.pdfAnnotationColorMenu(v, "ribbon.toolbar.stickyNote", "note", "note"),
			s.pdfAnnotationColorMenu(v, "ribbon.toolbar.underline", "ul", "ul"),
			s.pdfAnnotationColorMenu(v, "ribbon.toolbar.strikethrough", "strike", "st"),
		}
	case i18n.T("pdf.parity.annotations"):
		items = []widget.MenuItem{
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.showComments", "eye", "pd:showann"),
			{Label: i18n.T("pdf.parity.filterAnnotations"), Icon: "filter", Run: func() { s.showPDFAnnotationFilters(v) }},
			{Label: i18n.T("ribbon.toolbar.exportComments"), Icon: "share", Run: func() {
				s.loadPDFAnnots(v)
				v.exportOpen = true
			}},
			{Label: i18n.T("pdf.parity.importAnnotations"), Icon: "open", Disabled: s.pdf.pickAnnotations == nil, Run: func() { s.importPDFAnnotationTransfer(v) }},
			{Separator: true},
			{Label: i18n.T("pdf.parity.exportAnnotationTransfer"), Disabled: s.pdf.exportOutput == nil, Run: func() { s.exportPDFAnnotationTransfer(v) }},
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

type pdfColorDialog struct {
	open  bool
	value *ui.Signal[string]
	apply func(color.NRGBA)
}

func openPDFColorDialog(v *pdfDocument, col color.NRGBA, apply func(color.NRGBA)) {
	v.colorDialog = pdfColorDialog{open: true, value: ui.NewSignal(fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)), apply: apply}
}

func (s *Shell) drawPDFColorDialog(c *ui.Context, v *pdfDocument) {
	d := &v.colorDialog
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdf.dropdown.moreColors"), Width: 390, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() { s.drawPDFFieldColor(c, i18n.T("word.appearance.color"), d.value) }, layout.Pad(16))
		},
		OnOK: func() bool {
			col, valid := pdfHexColor(d.value.Peek())
			if valid {
				d.apply(col)
			}
			return valid
		},
	}, &d.open)
	if !d.open {
		d.apply = nil
	}
}

func (s *Shell) pdfAnnotationColorMenu(v *pdfDocument, key, icon, tool string) widget.MenuItem {
	return widget.MenuItem{
		Label: i18n.T(key), Icon: icon,
		Sub: func() []widget.MenuItem {
			activate := func() {
				v.advanced.editing = false
				s.setPDFTool(v, tool)
			}
			apply := func(col color.NRGBA) {
				if tool == "hl" || tool == "areaHighlight" {
					col.A = 107
				}
				if v.annotationColors == nil {
					v.annotationColors = make(map[string]color.NRGBA)
				}
				v.annotationColors[tool] = col
				activate()
			}
			value := v.annotationColors[tool]
			if value.A == 0 {
				value = defaultPDFInk
				if tool == "hl" || tool == "areaHighlight" {
					value = pdfHighlightColors[0]
				}
			}
			items := []widget.MenuItem{{Label: i18n.T("pdf.dropdown.useAnnotationTool"), Icon: icon, Run: activate}, {Separator: true}}
			for i, col := range pdfInkColors {
				items = append(items, widget.MenuItem{
					Label: pdfInkNames()[i], Swatch: &col, Run: func() { apply(col) },
				})
			}
			return append(items, widget.MenuItem{Separator: true},
				widget.MenuItem{Label: i18n.T("pdf.dropdown.moreColors"), Run: func() { openPDFColorDialog(v, value, apply) }},
				widget.MenuItem{Label: i18n.T("pdf.dropdown.eyedropper"), Run: func() { s.armPDFColorSample(v, apply) }},
			)
		},
	}
}

func (s *Shell) importPDFAnnotationTransfer(v *pdfDocument) {
	paths, err := s.pdf.pickAnnotations()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	f, err := os.Open(paths[0])
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	defer f.Close()
	if s.runPDFRewrite(v, i18n.T("pdf.parity.importAnnotations"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		switch strings.ToLower(filepath.Ext(paths[0])) {
		case ".fdf":
			return engine.ImportFDF(ctx, doc, f)
		case ".xfdf":
			return engine.ImportXFDF(ctx, doc, f)
		default:
			return engine.ImportAnnotationTransfer(ctx, doc, f)
		}
	}) {
		s.showPDFAnnotationFilters(v)
	}
}

func (s *Shell) exportPDFAnnotationTransfer(v *pdfDocument) {
	title := s.ws.Active().Title
	path, err := s.pdf.exportOutput(strings.TrimSuffix(title, filepath.Ext(title))+"-annotations.json", ".json")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		path += ".json"
	}
	ctx := context.Background()
	err = v.Session.WithDoc(func(doc engine.Doc) error {
		return atomicfile.Write(ctx, path, func(w io.Writer) error { return engine.ExportAnnotationTransfer(ctx, doc, w) })
	})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	widget.Toast(i18n.T("shell.ai.savedAs") + filepath.Base(path))
}
