package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/clipboard"
	"github.com/tangoui/tango/sys/permission"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/sys/screencap"
	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/capture"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type captureView struct {
	pptPreset     string
	pptVertices   []image.Point
	pptExclude    bool
	pptSource     func(context.Context, string, bool, bool) (image.Image, error)
	source        func(context.Context, string) (image.Image, error)
	excludeSource func(context.Context, string) (image.Image, error)
	excludeOwn    bool
	textOnly      bool
	displays      []screen.Display
	denied        bool
	copyPNG       func([]byte) error
	copyText      func(string) error
	open          bool
	busy          bool
	snapshot      image.Image
	region        image.Rectangle
	marks         []image.Rectangle
	dragging      bool
	start         image.Point
	end           image.Point
	fields        [4]string
	ocrActive     bool
	err           string
	cancel        context.CancelFunc
	ocr           *ui.Signal[captureViewOcrValues]
	markingState  *ui.Signal[bool]
	displayState  *ui.Signal[string]
}

type captureViewOcrValues struct {
	language string
	ocrText  string
}

func (d *captureView) displaySignal() *ui.Signal[string] {
	return formSignal(&d.displayState)
}

func (d *captureView) markingSignal() *ui.Signal[bool] {
	return formSignal(&d.markingState)
}

func (d *captureView) languageSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.ocr), func(v *captureViewOcrValues) *string { return &v.language })
}

func (d *captureView) ocrTextSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.ocr), func(v *captureViewOcrValues) *string { return &v.ocrText })
}

func (s *Shell) bindCapture(app *tango.App) {
	s.desktop.displays = func() ([]screen.Display, error) { return screen.All(app) }
	s.desktop.check = func() (permission.Status, error) { return permission.Check(app, permission.ScreenRecording) }
	s.desktop.request = func() (permission.Status, error) { return permission.Request(app, permission.ScreenRecording) }
	if runtime.GOOS == "darwin" {
		s.desktop.openSettings = func() error {
			return systemshell.OpenURL(app, "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture")
		}
	} else if runtime.GOOS == "windows" {
		s.desktop.openSettings = func() error { return systemshell.OpenURL(app, "ms-settings:privacy") }
	}
	snapshot := func(ctx context.Context, display string, exclude bool) (image.Image, error) {
		frame, err := screencap.Snapshot(ctx, app, screencap.Options{DisplayID: display, ExcludeOwnWindows: exclude})
		if err != nil {
			return nil, err
		}
		return capture.Bitmap(frame), nil
	}
	s.capture.source = func(ctx context.Context, display string) (image.Image, error) {
		return snapshot(ctx, display, false)
	}
	if runtime.GOOS != "linux" {
		s.capture.excludeSource = func(ctx context.Context, display string) (image.Image, error) {
			return snapshot(ctx, display, true)
		}
	}
	s.capture.copyPNG = func(data []byte) error { return clipboard.WriteImage(app, data) }
	s.capture.copyText = func(text string) error { return clipboard.WriteText(app, text) }
}

func (s *Shell) registerCapture(add func(command.Command)) {
	add(command.Command{ID: "capture", Label: i18n.T("capture.title"),
		Enabled: func() bool { return s.capture.source != nil && !s.capture.busy },
		Run:     func(string) { s.openCapture() },
	})
}

func (s *Shell) openCapture() {
	s.openCapturePreset("")
}

// openCaptureMode 供文字截图下拉使用：可隐藏本应用窗口、截图后只取文字。
func (s *Shell) openCaptureMode(excludeOwn, textOnly bool) {
	s.openCaptureWith("", excludeOwn, textOnly)
}

func (s *Shell) openCapturePreset(preset string) {
	s.openCaptureWith(preset, false, false)
}

func (s *Shell) openCaptureWith(preset string, excludeOwn, textOnly bool) {
	d := &s.capture
	if d.source == nil || d.busy || d.ocrActive {
		return
	}
	d.open, d.pptPreset, d.excludeOwn, d.textOnly = true, preset, excludeOwn, textOnly
	d.displaySignal().Set("")
	d.displays = nil
	s.resetScreenshot()
	if s.desktop.displays != nil {
		displays, err := s.desktop.displays()
		if err != nil || len(displays) == 0 {
			d.err = i18n.T("capture.sourceError")
			return
		}
		{
			var nextDisplays []screen.Display
			var nextDisplay string
			nextDisplays, nextDisplay = displays, displays[0].ID
			d.displays = nextDisplays
			d.displaySignal().Set(nextDisplay)
		}
	}
	if len(d.displays) <= 1 {
		s.takeScreenshot()
	}
}

func (s *Shell) resetScreenshot() {
	d := &s.capture
	d.snapshot, d.marks, d.region, d.pptVertices = nil, nil, image.Rectangle{}, nil
	d.err = ""
	d.ocrTextSignal().Set("")
	d.languageSignal().Set("eng")
	d.markingSignal().Set(false)
	d.dragging = false
	d.denied = false
}

func (s *Shell) takeScreenshot() {
	d := &s.capture
	if d.source == nil || d.busy || d.ocrActive {
		return
	}
	s.resetScreenshot()
	d.busy = true
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	d.cancel = cancel
	source, display := d.source, d.displaySignal().Peek()
	if d.pptPreset != "" && d.pptSource != nil {
		custom, window, exclude := d.pptSource, d.pptPreset == "window", d.pptExclude && d.pptPreset != "window"
		source = func(ctx context.Context, display string) (image.Image, error) {
			return custom(ctx, display, window, exclude)
		}
	} else if d.excludeOwn && d.excludeSource != nil {
		source = d.excludeSource
	}
	post := s.pdf.post
	work := func() {
		defer cancel()
		var snapshot image.Image
		err := s.desktop.authorize()
		if err == nil {
			if source == nil {
				err = screencap.ErrUnsupported
			} else {
				snapshot, err = source(ctx, display)
			}
		}
		apply := func() {
			d.busy, d.cancel = false, nil
			if !d.open {
				return
			}
			if errors.Is(err, screencap.ErrPermissionDenied) {
				d.denied, d.err = true, i18n.T("capture.permissionDenied")
				return
			}
			if err != nil || snapshot == nil {
				d.err = i18n.T("capture.sourceError")
				return
			}
			d.snapshot = snapshot
			d.setRegion(snapshot.Bounds())
		}
		if post != nil {
			post(apply)
		} else {
			apply()
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (d *captureView) setRegion(box image.Rectangle) {
	d.region = box.Intersect(d.snapshot.Bounds())
	origin := d.region.Min.Sub(d.snapshot.Bounds().Min)
	d.fields = [4]string{strconv.Itoa(origin.X), strconv.Itoa(origin.Y), strconv.Itoa(d.region.Dx()), strconv.Itoa(d.region.Dy())}
}

func (s *Shell) drawCapture(c *ui.Context) {
	d := &s.capture
	title := i18n.T("capture.title")
	if d.textOnly {
		title = i18n.T("doc.dropdown.screenOCR")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 850, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if len(d.displays) > 1 {
					ui.Row(c, func() {
						ui.Select(c, d.displaySignal(), displayOptions(d.displays)).A11yLabel(i18n.T("capture.display")).Width(350).
							Disabled(d.busy || d.ocrActive).Changed()
						if ui.Button(c, i18n.T("capture.takeScreenshot")).Disabled(d.busy || d.ocrActive).Clicked() {
							s.takeScreenshot()
						}
					}, layout.Gap(8), layout.Middle())
				}
				if d.busy {
					s.pdfDialogNote(c, i18n.T("capture.loading"))
				} else if d.snapshot != nil {
					if d.pptPreset == "polygon" {
						label(c, i18n.T("slides.dropdown.capture.addPoint"), 12, s.palette().Ink2)
						if ui.Button(c, i18n.T("slides.dropdown.capture.clearPoints")).Clicked() {
							d.pptVertices = nil
						}
					}
					s.drawCapturePreview(c, d)
					s.drawCaptureControls(c, d)
				}
				if d.err != "" {
					ui.Paragraph(c, d.err).Size(12).Color(s.palette().Err)
				}
				if d.denied {
					s.drawScreenPermissionSettings(c)
					if len(d.displays) <= 1 && ui.Button(c, i18n.T("capture.takeScreenshot")).Clicked() {
						s.takeScreenshot()
					}
				}
			}, layout.Pad(16), layout.Gap(9))
		},
	}, &d.open)
	if !d.open && d.cancel != nil {
		d.cancel()
	}
}

func (s *Shell) drawCapturePreview(c *ui.Context, d *captureView) {
	p := s.palette()
	preview := ui.Div(c, layout.H(300)).Bg(p.Desk)
	preview.Semantics(a11y.RoleImage, i18n.T("capture.preview"))
	preview.Paint(func(l *paint.List, area geom.Rect) {
		img := d.snapshot
		if img == nil {
			return
		}
		r := captureImageBox(area, img.Bounds())
		l.DrawImage(img, r, geom.Rad(0))
		outline := func(box image.Rectangle, col color.NRGBA) {
			if !box.Empty() {
				from := captureCanvasPoint(box.Min, r, img.Bounds())
				to := captureCanvasPoint(box.Max, r, img.Bounds())
				l.Stroke(geom.R(from.X, from.Y, to.X-from.X, to.Y-from.Y), geom.Rad(0), 2, col)
			}
		}
		outline(d.region, p.Accent)
		for i, from := range d.pptVertices {
			a := captureCanvasPoint(from, r, img.Bounds())
			b := captureCanvasPoint(d.pptVertices[(i+1)%len(d.pptVertices)], r, img.Bounds())
			l.Line(a, b, 2, p.Accent)
		}
		for _, mark := range d.marks {
			outline(mark.Intersect(d.region), p.Err)
		}
		if d.dragging {
			col := p.Accent
			if d.markingSignal().Peek() {
				col = p.Err
			}
			outline(image.Rectangle{Min: d.start, Max: d.end}.Canon(), col)
		}
	})
	preview.Interact(input.CursorDefault)
	r := captureImageBox(preview.Rect(), d.snapshot.Bounds())
	for _, e := range c.PointerEvents() {
		point := captureImagePoint(e.Pos, r, d.snapshot.Bounds())
		switch {
		case e.Kind == input.Press && e.Button == input.ButtonLeft && r.Contains(e.Pos):
			if d.pptPreset == "polygon" {
				d.pptVertices = append(d.pptVertices, point)
				widget.Changed(c)
				continue
			}
			d.start, d.end, d.dragging = point, point, true
			widget.Changed(c)
		case e.Kind == input.Move && d.dragging:
			d.end = point
			widget.Changed(c)
		case e.Kind == input.Release && d.dragging:
			d.dragging = false
			selection := image.Rectangle{Min: d.start, Max: point}.Canon()
			if !selection.Empty() {
				if d.markingSignal().Peek() {
					if mark := selection.Intersect(d.region); !mark.Empty() {
						d.marks = append(d.marks, mark)
					}
				} else {
					d.setRegion(selection)
				}
			}
			widget.Changed(c)
		}
	}
}

func captureImageBox(area geom.Rect, bounds image.Rectangle) geom.Rect {
	scale := min(area.W/float32(bounds.Dx()), area.H/float32(bounds.Dy()))
	w, h := float32(bounds.Dx())*scale, float32(bounds.Dy())*scale
	return geom.R(area.X+(area.W-w)/2, area.Y+(area.H-h)/2, w, h)
}

func captureCanvasPoint(point image.Point, area geom.Rect, bounds image.Rectangle) geom.Point {
	return geom.Pt(area.X+area.W*float32(point.X-bounds.Min.X)/float32(bounds.Dx()),
		area.Y+area.H*float32(point.Y-bounds.Min.Y)/float32(bounds.Dy()))
}

func captureImagePoint(point geom.Point, area geom.Rect, bounds image.Rectangle) image.Point {
	if area.W <= 0 || area.H <= 0 {
		return bounds.Min
	}
	return image.Pt(bounds.Min.X+int(min(1, max(0, (point.X-area.X)/area.W))*float32(bounds.Dx())),
		bounds.Min.Y+int(min(1, max(0, (point.Y-area.Y)/area.H))*float32(bounds.Dy())))
}

func (s *Shell) drawCaptureControls(c *ui.Context, d *captureView) {
	ui.Row(c, func() {
		for i, title := range []string{i18n.T("capture.left"), i18n.T("capture.top"), i18n.T("capture.width"), i18n.T("capture.height")} {
			label(c, title, 12, s.palette().Ink2)
			bindField(c, &d.fields[i], func(signal *ui.Signal[string]) *ui.InputW {
				// TODO(signals-field)
				return ui.Input(c, signal).A11yLabel(title).Layout(layout.W(56))
			})
		}
		if ui.Button(c, i18n.T("capture.setRegion")).Clicked() {
			d.applyRegionFields()
		}
	}, layout.Gap(6), layout.Middle())
	ui.Row(c, func() {
		ui.Checkbox(c, i18n.T("capture.markMode"), d.markingSignal()).Changed()
		if ui.Button(c, i18n.T("capture.markBorder")).Disabled(d.region.Empty()).Clicked() {
			d.marks = append(d.marks, d.region)
		}
		if ui.Button(c, i18n.T("capture.undoMark")).Disabled(len(d.marks) == 0).Clicked() {
			d.marks = d.marks[:len(d.marks)-1]
		}
	}, layout.Gap(8), layout.Middle())
	ui.Row(c, func() {
		ready := d.pptPreset != "polygon" || len(d.pptVertices) >= 3
		if ui.Button(c, i18n.T("capture.copyImage")).Disabled(d.copyPNG == nil || !ready).Clicked() {
			var data []byte
			data, err := d.png()
			if err == nil {
				err = d.copyPNG(data)
			}
			s.captureFeedback(err, i18n.T("capture.copied"))
		}
		if ui.Button(c, i18n.T("capture.insert")).Primary().Disabled(!s.canInsertCapture() || !ready).Clicked() {
			if err := s.insertCapture(); err == nil {
				d.open = false
				widget.Toast(i18n.T("capture.inserted"))
			} else {
				s.captureFeedback(err, "")
			}
		}
		ui.Select(c, d.languageSignal(), []ui.Option{
			{Value: "eng", Label: i18n.T("pdf.ocr.englishOnly")},
			{Value: "chi_sim+eng", Label: i18n.T("pdf.ocr.simplifiedChineseEnglish")},
			{Value: "chi_tra+eng", Label: i18n.T("pdf.ocr.traditionalChineseEnglish")},
		}).A11yLabel(i18n.T("capture.ocrLanguage")).Layout(layout.W(160)).Changed()
		if ui.Button(c, i18n.T("capture.ocr")).Disabled(d.ocrActive).Clicked() {
			s.recognizeCapture(d)
		}
	}, layout.Gap(8), layout.Middle())
	if d.ocrActive {
		label(c, i18n.T("capture.recognizing"), 12, s.palette().Ink2)
	}
	if d.ocrTextSignal().Peek() != "" {
		ui.TextArea(c, d.ocrTextSignal()).A11yLabel(i18n.T("capture.recognizedText")).ReadOnly().Rows(3).Changed()
		if ui.Button(c, i18n.T("capture.copyText")).Disabled(d.copyText == nil).Clicked() {
			s.captureFeedback(d.copyText(d.ocrTextSignal().Peek()), i18n.T("capture.copied"))
		}
		if v := s.activePPT(); d.pptPreset == "ocr" && v != nil && ui.Button(c, i18n.T("slides.dropdown.capture.insertText")).Clicked() {
			if v.insertText(d.ocrTextSignal().Peek(), false) {
				v.changed(s.ws.Active())
				d.open = false
			}
		}
	}
}

func (d *captureView) applyRegionFields() {
	var values [4]int
	b := d.snapshot.Bounds()
	limit := [4]int{b.Dx(), b.Dy(), b.Dx(), b.Dy()}
	for i, value := range d.fields {
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 || n > limit[i] {
			d.err = i18n.T("capture.invalidRegion")
			return
		}
		values[i] = n
	}
	x, y, w, h := values[0], values[1], values[2], values[3]
	if w == 0 || h == 0 || x+w > b.Dx() || y+h > b.Dy() {
		d.err = i18n.T("capture.invalidRegion")
		return
	}
	d.err = ""
	d.setRegion(image.Rect(x, y, x+w, y+h).Add(b.Min))
}

func (d *captureView) png() ([]byte, error) {
	img, err := capture.ShapedRegion(d.snapshot, d.region, d.marks, d.pptPreset, d.pptVertices)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (s *Shell) canInsertCapture() bool {
	return s.wordReady() || s.xlsReady() || s.activePPT() != nil && s.activePPT().current() != nil || s.pdfEditable()
}

func (s *Shell) insertCapture() error {
	data, err := s.capture.png()
	if err != nil {
		return err
	}
	switch {
	case s.wordReady():
		if s.insertWordImageData(s.activeDocument(), data, false) {
			return nil
		}
	case s.xlsReady():
		x := s.activeXLS()
		ws, view := x.current()
		return x.mutate(sheet.InsertSheetPicture{Sheet: ws.Name(), At: view.Active(), Data: data})
	case s.activePPT() != nil && s.activePPT().current() != nil:
		v := s.activePPT()
		if v.insertImage(data) {
			v.changed(s.ws.Active())
			return nil
		}
	case s.pdfEditable():
		v := s.activePDF()
		page := v.Current
		w, h := v.Sizes[page][0], v.Sizes[page][1]
		region := s.capture.region
		scale := min(w*.65/float64(region.Dx()), h*.65/float64(region.Dy()))
		id, err := v.Session.AddAnnot(context.Background(), page, engine.Annot{
			Type: "image", Image: data, Opacity: 1,
			Rect: pdfRect(engine.Point{X: w * .15, Y: h * .15}, engine.Point{X: w*.15 + float64(region.Dx())*scale, Y: h*.15 + float64(region.Dy())*scale}),
		})
		if err != nil {
			return err
		}
		v.SelectedAnnot = id
		s.refreshPDFAnnots(v)
		return nil
	}
	return errors.New(i18n.T("capture.insertError"))
}

func (s *Shell) recognizeCapture(d *captureView) {
	snapshot, region, language := d.snapshot, d.region, d.languageSignal().Peek()
	ctx, cancel := context.WithCancel(context.Background())
	{
		var nextCancel context.CancelFunc
		var nextOcrActive bool
		var nextErr string
		var nextOcrText string
		nextCancel, nextOcrActive, nextErr, nextOcrText = cancel, true, "", ""
		d.cancel = nextCancel
		d.ocrActive = nextOcrActive
		d.err = nextErr
		d.ocrTextSignal().Set(nextOcrText)
	}
	post := s.pdf.post
	work := func() {
		defer cancel()
		img, err := capture.Region(snapshot, region, nil)
		var lines []engine.TextOverlay
		if err == nil {
			var models ocr.Models
			models, err = pdfOCRModels()
			if err == nil {
				lines, err = (ocr.Tesseract{Models: models}).Recognize(ctx, img, language)
			}
		}
		apply := func() {
			d.ocrActive, d.cancel = false, nil
			if err != nil && !errors.Is(err, context.Canceled) {
				d.err = fmt.Sprintf(i18n.T("capture.ocrError"), err.Error())
			}
			if err == nil {
				var text []string
				for _, line := range lines {
					text = append(text, line.Text)
				}
				d.ocrTextSignal().Set(strings.Join(text, "\n"))
				if d.ocrTextSignal().Peek() == "" {
					d.err = i18n.T("capture.noText")
				}
			}
		}
		if post == nil {
			apply()
		} else {
			post(apply)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) captureFeedback(err error, text string) {
	if err != nil {
		s.capture.err = fmt.Sprintf(i18n.T("capture.actionError"), err.Error())
		return
	}
	s.capture.err = ""
	if text != "" {
		widget.Toast(text)
	}
}
