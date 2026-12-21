package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pdfImportSource struct {
	label    string
	patterns []string
}

var pdfImportSources = []pdfImportSource{
	{"pdf.dropdown.importDocument", []string{"*.pdf", "*.docx", "*.docm", "*.odt", "*.xlsx", "*.xlsm", "*.xls", "*.ods", "*.pptx", "*.odp", "*.png", "*.jpg", "*.jpeg", "*.tif", "*.tiff", "*.gif", "*.txt"}},
	{"pdf.dropdown.importPDF", []string{"*.pdf"}},
	{"pdf.dropdown.importWord", []string{"*.docx", "*.docm", "*.odt"}},
	{"pdf.dropdown.importExcel", []string{"*.xlsx", "*.xlsm", "*.xls", "*.ods"}},
	{"pdf.dropdown.importPPT", []string{"*.pptx", "*.odp"}},
	{"pdf.dropdown.importImage", []string{"*.png", "*.jpg", "*.jpeg", "*.tif", "*.tiff", "*.gif"}},
	{"pdf.dropdown.importTXT", []string{"*.txt"}},
}

func (s *Shell) bindPDFPageImport(app *tango.App, surface *tango.Surface) {
	s.pdf.pickPageImport = func(src pdfImportSource) ([]string, error) {
		title := i18n.T(src.label)
		return dialog.Open(app, dialog.FileOptions{
			Parent: surface, Title: title, Multiple: true,
			Filters: []dialog.FileFilter{{Name: title, Patterns: src.patterns}},
		})
	}
}

func (s *Shell) pdfPageImportMenu(v *pdfDocument) []widget.MenuItem {
	items := make([]widget.MenuItem, 0, len(pdfImportSources))
	for _, src := range pdfImportSources {
		items = append(items, widget.MenuItem{
			Label: i18n.T(src.label), Icon: "open", Disabled: s.pdf.pickPageImport == nil,
			Run: func() { s.pickPDFPages(v, src) },
		})
	}
	return items
}

func (s *Shell) pickPDFPages(v *pdfDocument, source pdfImportSource) {
	paths, err := s.pdf.pickPageImport(source)
	if err == nil && len(paths) != 0 {
		err = s.insertPDFDocuments(v, paths)
	}
	s.pdfDialogError(err)
}

func (s *Shell) insertPDFDocuments(v *pdfDocument, paths []string) error {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "onepage-pdf-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	pdfs := make([]string, 0, len(paths))
	for i, path := range paths {
		out := filepath.Join(dir, fmt.Sprintf("%d.pdf", i))
		if strings.EqualFold(filepath.Ext(path), ".pdf") {
			out = path
		} else if err := s.convertPDFPageSource(ctx, path, out); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		pdfs = append(pdfs, out)
	}
	pages := v.SelectedPages()
	if err := v.Session.InsertFiles(pages[len(pages)-1], pdfs); err != nil {
		return err
	}
	s.applyPDFPageOp(v, nil)
	return nil
}

func (s *Shell) convertPDFPageSource(ctx context.Context, path, out string) error {
	k, ok := kind.FromPath(path)
	if !ok {
		return ops.ImportPageImage(ctx, path, out)
	}
	doc := &workspace.Doc{Path: path, Kind: k, Title: filepath.Base(path)}
	switch k {
	case kind.DOC:
		text, _, _, err := loadWordFile(ctx, path)
		if err != nil {
			return err
		}
		doc.Payload = newWordDocumentFor(text)
	case kind.XLS:
		book, err := loadSheetFile(ctx, path)
		if err != nil {
			return err
		}
		doc.Payload = newXLSDocument(doc, book)
	case kind.PPT:
		presentation, err := loadPresentationFile(ctx, path)
		if err != nil {
			return err
		}
		doc.Payload = newPPTDocument(presentation)
	default:
		return i18n.Error("shell.openformat.thisDocumentFormatIsnTSupportedYet")
	}
	_, err := s.writeOfficePDFDocument(ctx, doc, out)
	return err
}

func (s *Shell) confirmPDFDeleteBlank(v *pdfDocument) {
	var pages []int
	err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		pages, err = engine.BlankPDFPages(context.Background(), doc)
		return err
	})
	switch {
	case err != nil:
		widget.Toast(err.Error())
	case len(pages) == 0:
		widget.Toast(i18n.T("pdf.dropdown.noBlank"))
	case len(pages) == len(v.Sizes):
		widget.Toast(i18n.T("pdfview.youCanTDeleteAllPages"))
	default:
		v.pagesDialog.pages, v.pagesDialog.deleteOpen = pages, true
	}
}

func (s *Shell) pdfSmartLayoutMenu(c *ui.Context) []widget.MenuItem {
	return []widget.MenuItem{
		s.pdfRibbonMenuAction(c, "pdf.dropdown.layoutTwo", "cols", "pd:layout:2"),
		s.pdfRibbonMenuAction(c, "pdf.dropdown.layoutFour", "cols", "pd:layout:4"),
	}
}

type pdfCatalogDialog struct {
	open           bool
	operation, key string
	titleState     *ui.Signal[string]
}

func (d *pdfCatalogDialog) titleSignal() *ui.Signal[string] {
	return formSignal(&d.titleState)
}

func (s *Shell) pdfCatalogMenu(v *pdfDocument) []widget.MenuItem {
	items := make([]widget.MenuItem, 0, 3)
	for _, entry := range []struct{ op, key, icon string }{
		{"generate", "pdf.dropdown.generateCatalog", "list"},
		{"update", "pdf.dropdown.updateCatalog", "text"},
		{"delete", "pdf.dropdown.deleteCatalog", "trash"},
	} {
		items = append(items, widget.MenuItem{Label: i18n.T(entry.key), Icon: entry.icon, Run: func() {
			v.catalog = pdfCatalogDialog{open: true, operation: entry.op, key: entry.key, titleState: ui.NewSignal[string](i18n.T("ribbon.toolbar.tableOfContents"))}
		}})
	}
	return items
}

func (s *Shell) drawPDFCatalogDialog(c *ui.Context, v *pdfDocument) {
	d := &v.catalog
	if !d.open {
		return
	}
	title := i18n.T(d.key)
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.operation == "delete" {
					ui.Paragraph(c, i18n.T("pdf.dropdown.deleteCatalogQuestion"))
				} else {
					key := i18n.T("ribbon.toolbar.tableOfContents")
					ui.Input(c, d.titleSignal()).A11yLabel(key).Placeholder(key).Layout(layout.Self(layout.AlignStretch)).Changed()
				}
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			ok := s.runPDFRewrite(v, title, false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.WritePDFCatalog(ctx, doc, d.operation, d.titleSignal().Peek(), i18n.T("pdf.pages.page"))
			})
			if ok && d.operation != "delete" {
				v.Jump(0, 0, false)
			}
			return ok
		},
	}, &d.open)
}
