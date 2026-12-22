package shell

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfform "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/form"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/ops"
)

func TestFormDesignerWritesAcroForm(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.openFormDesigner()
	s.formDesigner.titleSignal().Set("报名表")
	s.formDesigner.fields = []formDesignField{{1, ui.NewSignal("姓名"), ops.FormText}, {2, ui.NewSignal("说明"), ops.FormMultiline}, {3, ui.NewSignal("同意"), ops.FormCheckbox}}
	var out bytes.Buffer
	if err := writeDesignedForm(t.Context(), &out, s.formDesigner); err != nil {
		t.Fatal(err)
	}
	reader := bytes.NewReader(out.Bytes())
	conf := model.NewStatelessConfiguration()
	doc, err := api.ReadValidateAndOptimize(t.Context(), reader, conf, nil)
	if err != nil {
		t.Fatal(err)
	}
	page, _, _, err := doc.PageDict(t.Context(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if page.ArrayEntry("Annots") == nil || len(page.ArrayEntry("Annots")) != 3 {
		t.Fatalf("want three page widgets: %v", page["Annots"])
	}
	_, _ = reader.Seek(0, io.SeekStart)
	group, err := api.ExportForm(t.Context(), reader, "", conf)
	if err != nil {
		t.Fatal(err)
	}
	form := group.Forms[0]
	if len(form.TextFields) != 2 || len(form.CheckBoxes) != 1 {
		t.Fatalf("unexpected fields: %+v", form)
	}
	_, _ = reader.Seek(0, io.SeekStart)
	fields, err := api.FormFields(t.Context(), reader, conf)
	if err != nil || len(fields) != 3 || !slices.ContainsFunc(fields, func(f pdfform.Field) bool { return f.AltName == "姓名" }) {
		t.Fatalf("form labels = %+v (%v)", fields, err)
	}
	for _, field := range form.TextFields {
		if field.AltName == "姓名" {
			field.Value = "Ada"
		}
	}
	form.CheckBoxes[0].Value = true
	group.Forms[0] = form
	values, err := json.Marshal(group)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = reader.Seek(0, io.SeekStart)
	var filled bytes.Buffer
	if err := api.FillForm(t.Context(), reader, bytes.NewReader(values), &filled, conf); err != nil {
		t.Fatal(err)
	}
	reopened, err := api.ExportForm(t.Context(), bytes.NewReader(filled.Bytes()), "", conf)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(reopened.Forms[0].TextFields, func(f *pdfform.TextField) bool {
		return f.AltName == "姓名" && f.Value == "Ada"
	}) || !reopened.Forms[0].CheckBoxes[0].Value {
		t.Fatal("the edited text or checkbox state was lost")
	}
}

func TestPosterExport(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.newPoster(posterTemplates[0])
	tab, v := s.ws.Active(), s.activePPT()
	if v == nil || len(v.p.Slides) != 1 || len(v.current().Shapes) < 4 || v.addSlide(nil) {
		t.Fatal("poster did not open as an editable single page")
	}
	path := filepath.Join(t.TempDir(), "poster.png")
	s.diagramOutput = func(_, _, _ string) (string, error) { return path, nil }
	s.exportPosterPNG(tab, v)
	im, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer im.Close()
	bitmap, err := png.Decode(im)
	if err != nil || bitmap.Bounds().Dx() < 1000 || bitmap.Bounds().Dy() <= bitmap.Bounds().Dx() {
		t.Fatalf("unexpected portrait PNG size: %v", err)
	}
	pdf := path + ".pdf"
	if count, err := s.writeOfficePDFDocument(t.Context(), tab, pdf); err != nil || count != 1 {
		t.Fatalf("exported pages=%d, error=%v", count, err)
	}
	conf := model.NewStatelessConfiguration()
	f, err := os.Open(pdf)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	count, err := api.PageCount(t.Context(), f, conf)
	if err != nil || count != 1 {
		t.Fatalf("poster PDF pages=%d, error=%v", count, err)
	}
}

func TestAddonsHomeAccessible(t *testing.T) {
	s := newTestShell(t, kind.Home)
	d := driverFor(s)
	click(t, d, a11y.RoleButton, i18n.T("addons.formDesigner"))
	if _, ok := d.A11yFind(a11y.RoleDialog, i18n.T("addons.formDesigner")); !ok {
		t.Fatal("home did not open the PDF form designer")
	}
	for _, n := range d.AccessibilityTree().Nodes() {
		if n.Role.Interactive() && n.Name == "" {
			t.Errorf("unnamed %s at %v", n.Role, n.Bounds)
		}
	}
}
