package shell

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/sys/permission"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/sys/screencap"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestCaptureRegionInsert(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	s.ws.Active().Payload = newWordDocument()
	s.capture.source = func(context.Context, string) (image.Image, error) {
		img := image.NewRGBA(image.Rect(-5, -2, 35, 28))
		img.SetRGBA(3, 4, color.RGBA{B: 255, A: 255})
		return img, nil
	}
	s.openCapture()
	s.capture.region = image.Rect(3, 4, 20, 15)
	if err := s.insertCapture(); err != nil {
		t.Fatal(err)
	}
	v := s.activeDocument()
	var picture *docx.Image
	for _, block := range v.editor.Document.Body {
		if p, ok := block.(*docx.Paragraph); ok {
			for _, inline := range p.Inlines {
				if im, ok := inline.(*docx.Image); ok {
					picture = im
				}
			}
		}
	}
	if picture == nil || picture.HeightEMU != picture.WidthEMU*11/17 {
		t.Fatalf("inserted picture = %+v", picture)
	}
}

func TestCaptureSelectsDisplay(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.desktop.displays = func() ([]screen.Display, error) {
		return []screen.Display{
			{ID: "left", Primary: true, Bounds: screen.Rect{Width: 1920, Height: 1080}},
			{ID: "right", Bounds: screen.Rect{Width: 1280, Height: 800}},
		}, nil
	}
	var captured []string
	s.capture.source = func(_ context.Context, display string) (image.Image, error) {
		captured = append(captured, display)
		img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 229, G: 235, B: 243, A: 255}), image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(90, 90, 1190, 710), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(90, 90, 1190, 155), image.NewUniform(color.RGBA{R: 48, G: 100, B: 162, A: 255}), image.Point{}, draw.Src)
		return img, nil
	}
	s.openCapture()
	if len(captured) != 0 || len(s.capture.displays) != 2 || s.capture.displaySignal().Peek() != "left" {
		t.Fatalf("initial selection %q, displays %v, captures %v", s.capture.displaySignal().Peek(), s.capture.displays, captured)
	}
	uiDriver := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	clickCaptureControl(t, uiDriver, a11y.RoleCombobox, i18n.T("capture.display"))
	clickCaptureControl(t, uiDriver, a11y.RoleOption, displayOptions(s.capture.displays)[1].Label)
	clickCaptureControl(t, uiDriver, a11y.RoleButton, i18n.T("capture.takeScreenshot"))
	if len(captured) != 1 || captured[0] != "right" || s.capture.region != image.Rect(0, 0, 1280, 800) {
		t.Fatalf("captured %v, region %v", captured, s.capture.region)
	}
	saveCaptureFixture(t, uiDriver, "multi-display-fixture.png")
}

func TestScreenCapturePermissionDenied(t *testing.T) {
	s := newTestShell(t, kind.Home)
	requested := false
	s.desktop.check = func() (permission.Status, error) { return permission.NotDetermined, nil }
	s.desktop.request = func() (permission.Status, error) {
		requested = true
		return permission.Denied, nil
	}
	opened := false
	s.desktop.openSettings = func() error { opened = true; return nil }
	s.capture.source = func(context.Context, string) (image.Image, error) {
		t.Fatal("captured without permission")
		return nil, screencap.ErrPermissionDenied
	}
	s.openCapture()
	if !requested || !s.capture.denied || s.capture.err != i18n.T("capture.permissionDenied") {
		t.Fatalf("requested %v, denied %v, message %q", requested, s.capture.denied, s.capture.err)
	}
	uiDriver := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	uiDriver.Settle()
	saveCaptureFixture(t, uiDriver, "permission-denied-fixture.png")
	clickCaptureControl(t, uiDriver, a11y.RoleButton, i18n.T("capture.openSettings"))
	if !opened {
		t.Fatal("opening system settings was not requested")
	}
}

func clickCaptureControl(t *testing.T, driver *ui.Driver, role a11y.Role, name string) {
	t.Helper()
	driver.Settle()
	node, ok := driver.A11yFind(role, name)
	if !ok {
		t.Fatalf("could not find %s %q", role, name)
	}
	driver.Click(center(node.Bounds))
	driver.Settle()
}

func saveCaptureFixture(t *testing.T, driver *ui.Driver, name string) {
	t.Helper()
	if dir := os.Getenv("ONEPAGE_M6J_CAPTURE_DIR"); dir != "" {
		if err := driver.SavePNG(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCaptureRegionInsertPDF(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	if !s.pdfEditable() {
		t.Fatal("expected an editable PDF")
	}
	s.capture.snapshot = image.NewRGBA(image.Rect(0, 0, 30, 20))
	s.capture.region = image.Rect(4, 1, 28, 18)
	if err := s.insertCapture(); err != nil {
		t.Fatal(err)
	}
	v := s.activePDF()
	if len(v.annotations) != 1 || v.annotations[0].Type != "image" {
		t.Fatalf("expected one picture annotation, got %v", v.annotations)
	}
}
