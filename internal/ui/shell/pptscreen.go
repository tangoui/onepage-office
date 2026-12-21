package shell

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/hotkey"
	"github.com/tangoui/tango/sys/menu"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/sys/screencap"
	"github.com/tangoui/tango/sys/tray"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/capture"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pptmedia"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type recordDesktop func(context.Context, screencap.Options, func(screencap.Frame) error) error

type pptScreenCapture struct {
	denied             bool
	discarded          bool
	displays           []screen.Display
	err                string
	target             *pptx.Slide
	cancel, stop       context.CancelFunc
	closeControls      func()
	countdown          time.Time
	minimizing         chan struct{}
	away, wasMinimized bool
	recording, saving  bool
	form               *ui.Signal[pptScreenCaptureFormValues]
}

type pptScreenCaptureFormValues struct {
	open    bool
	display string
	cursor  bool
	exclude bool
}

func (d *pptScreenCapture) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pptScreenCaptureFormValues) *bool { return &v.open })
}

func (d *pptScreenCapture) displaySignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pptScreenCaptureFormValues) *string { return &v.display })
}

func (d *pptScreenCapture) cursorSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pptScreenCaptureFormValues) *bool { return &v.cursor })
}

func (d *pptScreenCapture) excludeSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pptScreenCaptureFormValues) *bool { return &v.exclude })
}

func (s *Shell) bindPPTScreen(app *tango.App, surface *tango.Surface) {
	s.bindPPTCapture(app, surface)
	w := &s.pptSave.media
	w.recordDesktop = func(ctx context.Context, opts screencap.Options, emit func(screencap.Frame) error) error {
		return screencap.Record(ctx, app, opts, emit)
	}
	// Window events are sent even when the minimized window has no UI frames.
	handle := func(fn func(*pptScreenCapture)) {
		s.pdf.post(func() {
			if d := w.activeCapture; d != nil {
				fn(d)
			}
		})
	}
	surface.OnBlurred(func() { handle((*pptScreenCapture).windowBlurred) })
	surface.OnFocused(func() { handle((*pptScreenCapture).windowFocused) })
	surface.OnStateChanged(func(state tango.WindowState) {
		handle(func(d *pptScreenCapture) { d.windowState(state) })
	})
}

func (s *Shell) registerPPTScreenCapture(add func(command.Command)) {
	add(command.Command{ID: "p:record:screen", Label: i18n.T("m6d.screenRecord"),
		Enabled: func() bool {
			v := s.activePPT()
			w := &s.pptSave.media
			return w.recordDesktop != nil && w.activeCapture == nil && v != nil && v.current() != nil
		},
		Run: func(string) {
			v := s.activePPT()
			d := &v.screenCapture
			*d = pptScreenCapture{form: ui.NewSignal(pptScreenCaptureFormValues{open: true, exclude: true})}
			if displays, err := s.desktop.displays(); err == nil && len(displays) > 0 {
				{
					var nextDisplays []screen.Display
					var nextDisplay string
					nextDisplays, nextDisplay = displays, displays[0].ID
					d.displays = nextDisplays
					d.displaySignal().Set(nextDisplay)
				}
			} else {
				d.err = i18n.T("capture.sourceError")
			}
		}})
}

func (s *Shell) drawPPTScreenCapture(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.screenCapture
	if !d.openSignal().Get(c) {
		return
	}
	busy := d.cancel != nil
	modalControl := widget.Modal(c, d.openSignal(), i18n.T("m6d.screenRecord"))
	modalControl.Centered().Width(465).NoFooter().
		MaskClosable(false).Keyboard(!busy).Closable(!busy).Body(func() {
		ui.Column(c, func() {
			switch {
			case d.saving:
				label(c, i18n.T("m6d.screenRecordSaving"), 13, s.palette().Ink)
			case !d.countdown.IsZero() && c.Now().Before(d.countdown):
				left := d.countdown.Sub(c.Now())
				seconds := int((left + time.Second - 1) / time.Second)
				label(c, i18n.T("capture.recordCountdown", "seconds", seconds), 13, s.palette().Ink)
				ui.Paragraph(c, i18n.T("capture.restoreToStop")).Size(13)
				c.WakeAt(d.countdown.Add(-time.Duration(seconds-1) * time.Second))
			case d.recording:
				label(c, i18n.T("m6d.screenRecording"), 13, s.palette().Ink)
			case busy:
				label(c, i18n.T("m6d.screenRecordStarting"), 13, s.palette().Ink)
			default:
				if len(d.displays) > 0 {
					ui.Select(c, d.displaySignal(), displayOptions(d.displays)).Width(365).A11yLabel(i18n.T("capture.display")).Changed()
				}
				ui.Checkbox(c, i18n.T("capture.includeCursor"), d.cursorSignal()).Changed()
				ui.Checkbox(c, i18n.T("capture.excludeOffice"), d.excludeSignal()).Disabled(runtime.GOOS == "linux").Changed()
				if runtime.GOOS == "linux" {
					ui.Paragraph(c, i18n.T("capture.minimizeRecording")).Size(13)
				}
				if d.err != "" {
					ui.Paragraph(c, d.err).Size(13).Color(s.palette().Err)
				}
				if d.denied {
					s.drawScreenPermissionSettings(c)
				}
				if ui.Button(c, i18n.T("m6d.screenRecordStart")).Primary().Disabled(len(d.displays) == 0).Clicked() {
					s.startPPTScreen(tab, v)
				}
			}
			if busy && !d.saving {
				if ui.Button(c, i18n.T("m6d.screenRecordStop")).Clicked() {
					d.finish()
				}
				if ui.Button(c, i18n.T("pdf.print.cancel")).Clicked() {
					d.discarded = true
					d.finish()
				}
			}
		}, layout.Gap(10))
	})
}

func recordWithWindowExclusion(ctx context.Context, record recordDesktop, opts screencap.Options,
	minimize func(context.Context) error, emit func(screencap.Frame) error) error {
	emitted := false
	err := record(ctx, opts, func(frame screencap.Frame) error {
		emitted = true
		return emit(frame)
	})
	if emitted || minimize == nil || !opts.ExcludeOwnWindows || !errors.Is(err, screencap.ErrUnsupported) {
		return err
	}
	if err := minimize(ctx); err != nil {
		return err
	}
	opts.ExcludeOwnWindows = false
	return record(ctx, opts, emit)
}

func (s *Shell) startPPTScreen(tab *workspace.Doc, v *pptDocument) {
	d, w := &v.screenCapture, &s.pptSave.media
	ctx, abort := context.WithCancel(context.Background())
	captureCtx, stop := context.WithCancel(ctx)
	d.cancel, d.stop, d.target = abort, stop, v.current()
	d.err, d.denied = "", false
	w.activeCapture = d
	d.closeControls = func() { w.activeCapture = nil }
	opts := screencap.Options{DisplayID: d.displaySignal().Peek(), IncludeCursor: d.cursorSignal().Peek(),
		ExcludeOwnWindows: d.excludeSignal().Peek(), MaxFPS: pptmedia.ScreenFPS}
	post, authorize, record := s.pdf.post, s.desktop.authorize, w.recordDesktop
	settings := s.st.Settings()
	shortcut, limit := settings.ScreenStopShortcut(), settings.ScreenRecordingLimit()
	var minimize func(context.Context) error
	if runtime.GOOS == "linux" {
		minimize = func(ctx context.Context) error { return s.minimizeForRecording(ctx, d, shortcut) }
	}
	go func() {
		video, err := runPPTScreen(ctx, captureCtx, limit, authorize, record, opts, minimize, func() {
			post(func() {
				if ctx.Err() == nil {
					d.recording = true
				}
			})
		})
		post(func() {
			if ctx.Err() == nil {
				s.finishPPTScreen(tab, v, video, err)
			}
		})
	}()
}

func runPPTScreen(ctx, captureCtx context.Context, limit time.Duration, authorize func() error, record recordDesktop,
	opts screencap.Options, minimize func(context.Context) error, started func()) ([]byte, error) {
	if err := authorize(); err != nil {
		return nil, err
	}
	if err := captureCtx.Err(); err != nil {
		return nil, err
	}
	bundle, err := pptMediaBundle()
	if err != nil && bundle.FFmpeg == "" {
		return nil, err
	}
	source := capture.NewStream(captureCtx, func(ctx context.Context, emit func(screencap.Frame) error) error {
		return recordWithWindowExclusion(ctx, record, opts, minimize, emit)
	})
	rec, err := bundle.RecordScreenFor(ctx, source, limit)
	if err != nil {
		return nil, err
	}
	started()
	select {
	case <-rec.Done():
	case <-captureCtx.Done():
	}
	return rec.Finish()
}

func (s *Shell) minimizeForRecording(ctx context.Context, d *pptScreenCapture, shortcut string) error {
	post := s.pdf.post
	ready := make(chan struct{})
	start := make(chan error, 1)
	deadline := time.Now().Add(3 * time.Second)
	post(func() {
		if ctx.Err() == nil {
			d.countdown = deadline
		}
	})
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	post(func() {
		if ctx.Err() != nil {
			return
		}
		d.countdown = time.Time{}
		d.minimizing = ready
		start <- s.installRecordingControls(d, shortcut)
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-start:
		if err != nil {
			return err
		}
	}
	confirmed := time.NewTimer(3 * time.Second)
	defer confirmed.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ready:
		return ctx.Err()
	case <-confirmed.C:
		return errMinimizeRecording
	}
}

var errMinimizeRecording = errors.New("could not confirm OnePage Office was minimized")

func (s *Shell) installRecordingControls(d *pptScreenCapture, shortcut string) error {
	w := &s.pptSave.media
	state := w.surface.State()
	stop := func() {
		s.pdf.post(func() {
			if w.activeCapture == d && d.away {
				d.finish()
			}
		})
	}
	hk, _ := hotkey.Register(w.app, shortcut, stop)
	caption := i18n.T("m6d.screenRecordStop")
	icon, _ := tray.New(w.app, tray.Options{Tooltip: caption})
	if icon != nil {
		m := menu.New()
		m.Add(caption, stop)
		if err := icon.SetMenu(m); err != nil {
			icon.Remove()
			icon = nil
		}
	}
	closeActive := d.closeControls
	d.closeControls = func() {
		closeActive()
		if hk != nil {
			_ = hk.Unregister()
		}
		if icon != nil {
			icon.Remove()
		}
		_ = w.surface.SetState(state)
		w.surface.Focus()
	}
	if err := w.surface.Minimize(); err != nil {
		return errMinimizeRecording
	}
	return nil
}

func (d *pptScreenCapture) windowBlurred() {
	if d.minimizing != nil && !d.away {
		d.away = true
		close(d.minimizing)
	}
}

func (d *pptScreenCapture) windowFocused() {
	if d.away {
		d.finish()
	}
}

func (d *pptScreenCapture) windowState(state tango.WindowState) {
	if d.minimizing == nil {
		return
	}
	if state == tango.StateMinimized {
		d.wasMinimized = true
		d.windowBlurred()
	} else if d.wasMinimized {
		d.finish()
	}
}

func (d *pptScreenCapture) finish() {
	if d.stop != nil && !d.saving {
		d.saving = true
		d.stop()
	}
}

func (s *Shell) finishPPTScreen(tab *workspace.Doc, v *pptDocument, video []byte, err error) {
	d := &v.screenCapture
	slide := d.target
	discarded := d.discarded
	options := pptScreenCapture{displays: d.displays, form: ui.NewSignal(pptScreenCaptureFormValues{open: true, display: d.displaySignal().Peek(), exclude: d.excludeSignal().Peek(), cursor: d.cursorSignal().Peek()})}
	d.close()
	switch {
	case discarded, errors.Is(err, context.Canceled):
		return
	case errors.Is(err, screencap.ErrPermissionDenied), errors.Is(err, errMinimizeRecording):
		*d = options
		if errors.Is(err, screencap.ErrPermissionDenied) {
			d.denied, d.err = true, i18n.T("capture.permissionDenied")
		} else {
			d.err = i18n.T("capture.minimizeFailed")
		}
		return
	case len(video) == 0 || !slices.Contains(v.p.Slides, slide):
		widget.Toast(i18n.T("m6d.screenRecordFailed"))
		return
	}
	width, height := v.p.SlideWEMU/2, v.p.SlideHEMU/2
	frame := dml.Xfrm{OffX: width / 2, OffY: height / 2, ExtCX: width, ExtCY: height}
	view := v.viewFor(slide)
	view.Checkpoint()
	pic, errAdd := slide.AddMedia(pptx.VideoMedia, i18n.T("m6d.screenRecordFilename")+".mp4", video, nil, frame)
	if errAdd != nil {
		widget.Toast(i18n.T("m6d.screenRecordFailed"))
		return
	}
	view.Selected = []int{pic.ID}
	v.recordedSlide, v.recordedVideo = slide, pic.ID
	tab.Dirty = true
	delete(v.thumbs, slide)
	v.versions[slide]++
	if errors.Is(err, screencap.ErrDisplayChanged) {
		widget.Toast(i18n.T("capture.displayDisconnected"))
	}
}

func (d *pptScreenCapture) close() {
	if d.cancel != nil {
		d.cancel()
	}
	if d.closeControls != nil {
		d.closeControls()
	}
	*d = pptScreenCapture{}
}

func (v *pptDocument) pptLastRecording() (pptx.MediaAsset, bool) {
	if v.recordedSlide != nil && slices.Contains(v.p.Slides, v.recordedSlide) {
		for _, clip := range v.recordedSlide.Media() {
			if clip.Kind == pptx.VideoMedia && clip.Picture.ID == v.recordedVideo {
				return clip.Asset, true
			}
		}
	}
	for _, clip := range v.current().Media() {
		if clip.Kind == pptx.VideoMedia && clip.Picture.Name == i18n.T("m6d.screenRecordFilename")+".mp4" {
			return clip.Asset, true
		}
	}
	return pptx.MediaAsset{}, false
}
