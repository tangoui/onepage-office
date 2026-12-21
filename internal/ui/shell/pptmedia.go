package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pptmedia"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

type pptMediaWindow struct {
	app           *tango.App
	surface       *tango.Surface
	exportCancel  context.CancelFunc
	recordDesktop recordDesktop
	activeCapture *pptScreenCapture
	openFile      func(dialog.FileOptions) ([]string, error)
	saveFile      func(dialog.FileOptions) (string, error)
	message       func(dialog.MessageOptions) (int, error)
}

func (s *Shell) pptVideoMenu() widget.MenuItem {
	id, caption := "p:export:video", i18n.T("slides.media.exportAsVideo")
	if s.pptSave.media.exportCancel != nil {
		id, caption = "p:export:video:cancel", i18n.T("slides.media.cancelVideoExport")
	}
	return widget.MenuItem{Label: caption, Run: func() { _ = s.reg.Run(id) }}
}

func (s *Shell) registerPPTMedia(register func(string, string, func(*pptDocument))) {
	register("ins:audio", i18n.T("ribbon.toolbar.audio"), func(v *pptDocument) { s.insertPPTMedia(v, pptx.AudioMedia) })
	register("ins:video", i18n.T("ribbon.toolbar.video"), func(v *pptDocument) { s.insertPPTMedia(v, pptx.VideoMedia) })
	register("transsound", i18n.T("ribbon.toolbar.sound"), s.pptTransitionSound)
	register("record", i18n.T("ribbon.toolbar.recordNarration"), func(v *pptDocument) { s.startPPTShowMode(v, v.index, true, pptShowNarration) })
	register("rehearse:start", i18n.T("ribbon.toolbar.rehearseTimings"), func(v *pptDocument) { s.startPPTShowMode(v, 0, true, pptShowRehearsal) })
	register("export:video", i18n.T("slides.media.exportAsVideo"), s.exportPPTVideo)
	register("export:video:cancel", i18n.T("slides.media.cancelVideoExport"), func(*pptDocument) {
		if cancel := s.pptSave.media.exportCancel; cancel != nil {
			cancel()
		}
	})
}

var pptAudioFiles = []string{"*.wav", "*.mp3", "*.m4a", "*.aac", "*.aiff", "*.aif", "*.flac", "*.ogg", "*.opus", "*.wma"}
var pptVideoFiles = []string{"*.mp4", "*.mov", "*.m4v", "*.avi", "*.mkv", "*.webm", "*.mpg", "*.mpeg", "*.wmv"}

func (w *pptMediaWindow) pick(title string, patterns []string) (string, []byte, error) {
	if w.openFile == nil {
		return "", nil, dialog.ErrCanceled
	}
	paths, err := w.openFile(dialog.FileOptions{Parent: w.surface, Title: title,
		Filters: []dialog.FileFilter{{Name: title, Patterns: patterns}}})
	if err != nil {
		return "", nil, err
	}
	if len(paths) != 1 {
		return "", nil, dialog.ErrCanceled
	}
	info, err := os.Stat(paths[0])
	if err != nil {
		return "", nil, err
	}
	if info.Size() > 240<<20 {
		return "", nil, errors.New(i18n.T("slides.media.mediaFilesMustBe240MbOrSmaller"))
	}
	data, err := os.ReadFile(paths[0])
	return filepath.Base(paths[0]), data, err
}

func (s *Shell) insertPPTMedia(v *pptDocument, kind pptx.MediaKind) {
	title, patterns := i18n.T("slides.media.insertAudio"), pptAudioFiles
	if kind == pptx.VideoMedia {
		title, patterns = i18n.T("slides.media.insertVideo"), pptVideoFiles
	}
	name, data, err := s.pptSave.media.pick(title, patterns)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	w, h := v.p.SlideWEMU/2, v.p.SlideHEMU/2
	if kind == pptx.AudioMedia {
		w, h = v.p.SlideWEMU/7, v.p.SlideHEMU/7
	}
	x := dml.Xfrm{OffX: (v.p.SlideWEMU - w) / 2, OffY: (v.p.SlideHEMU - h) / 2, ExtCX: w, ExtCY: h}
	v.view().Checkpoint()
	pic, err := v.current().AddMedia(kind, name, data, nil, x)
	if err != nil {
		widget.Toast(title + i18n.T("slides.media.failed") + err.Error())
		return
	}
	v.view().Selected = []int{pic.ID}
	v.changed(s.ws.Active())
}

func (s *Shell) pptTransitionSound(v *pptDocument) {
	w := &s.pptSave.media
	if w.message == nil {
		return
	}
	button, err := w.message(dialog.MessageOptions{Parent: w.surface, Title: i18n.T("slides.media.transitionSound"),
		Message: i18n.T("slides.media.chooseASoundToPlayWhenThisSlide"), Buttons: []string{i18n.T("slides.media.chooseAudio"), i18n.T("slides.media.removeSound"), i18n.T("pdf.print.cancel")}})
	if err != nil || button < 0 || button > 1 {
		s.pdfDialogError(err)
		return
	}
	var name string
	var data []byte
	if button == 0 {
		name, data, err = w.pick(i18n.T("slides.media.chooseTransitionSound"), []string{"*.wav"})
		if err != nil {
			s.pdfDialogError(err)
			return
		}
	}
	v.view().Checkpoint()
	if err := v.current().SetTransitionSound(name, data); err != nil {
		widget.Toast(i18n.T("slides.media.couldnTSetTheTransitionSound") + err.Error())
		return
	}
	v.changed(s.ws.Active())
}

func (s *Shell) exportPPTVideo(v *pptDocument) {
	w := &s.pptSave.media
	if w.saveFile == nil || w.exportCancel != nil {
		return
	}
	tab := s.ws.Active()
	name := strings.TrimSuffix(tab.Title, filepath.Ext(tab.Title)) + ".mp4"
	path, err := w.saveFile(dialog.FileOptions{Parent: w.surface, Title: i18n.T("slides.media.exportAsVideo"),
		Filename: name, CanCreateDirs: true, Filters: []dialog.FileFilter{{Name: "MP4", Patterns: []string{"*.mp4"}}}})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if w.app == nil {
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".mp4") {
		path += ".mp4"
	}
	dir, err := os.MkdirTemp("", "onepage-office-ppt-export-")
	if err != nil {
		widget.Toast(i18n.T("slides.media.couldnTExportTheVideo") + err.Error())
		return
	}
	snapshot := filepath.Join(dir, "snapshot.pptx")
	if err := v.p.Save(context.Background(), snapshot); err != nil {
		os.RemoveAll(dir)
		widget.Toast(i18n.T("slides.media.couldnTExportTheVideo") + err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.exportCancel = cancel
	widget.Toast(i18n.T("slides.media.exportingMp4SelectCancelVideoExportToStop"))
	go func() {
		defer os.RemoveAll(dir)
		bundle, err := pptMediaBundle()
		if err == nil {
			err = exportPPTSnapshot(ctx, bundle, snapshot, path, dir, func(done int) {
				w.app.Post(func() {
					widget.Toast(fmt.Sprintf(i18n.T("slides.media.exportingVideoSlidesComplete"), done))
					s.changed()
				})
			})
		}
		w.app.Post(func() {
			defer s.changed()
			cancel()
			w.exportCancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				widget.Toast(i18n.T("slides.media.videoExportCanceled"))
			case err != nil:
				widget.Toast(i18n.T("slides.media.couldnTExportTheVideo") + err.Error())
			default:
				widget.Toast(i18n.T("slides.media.mp4Exported"))
			}
		})
	}()
}

func exportPPTSnapshot(ctx context.Context, bundle pptmedia.Bundle, snapshot, target, dir string, progress func(int)) error {
	p, err := pptx.Open(ctx, snapshot)
	if err != nil {
		return err
	}
	v := newPPTDocument(p)
	const width, height, fps = 1280, 720, 24
	area := geom.R(0, 0, width, height)
	bounds, scale := fitShow(area, p)
	var pages []pptmedia.VideoSlide
	var slides []*pptx.Slide
	var transitionLoop string
	for i, page := range p.Slides {
		if page.Hidden {
			continue
		}
		d, stored := page.AdvanceTime()
		if !stored {
			d = 5 * time.Second
		}
		part := pptmedia.VideoSlide{Duration: d}
		perSlide := func(id int, asset pptx.MediaAsset) (string, error) {
			return stagePPTMedia(dir, fmt.Sprintf("page-%d-media-%d", i, id), asset)
		}
		if t := page.Transition; t != nil && t.Sound != nil {
			transitionLoop = ""
			if asset := page.TransitionAudio(); len(asset.Data()) > 0 {
				path, err := perSlide(0, asset)
				if err != nil {
					return err
				}
				if t.Sound.Loop {
					transitionLoop = path
				} else {
					part.Tracks = append(part.Tracks, pptmedia.VideoTrack{Path: path})
				}
			}
		}
		if transitionLoop != "" {
			part.Tracks = append(part.Tracks, pptmedia.VideoTrack{Path: transitionLoop, Loop: true})
		}
		for _, media := range page.Media() {
			path, err := perSlide(media.Picture.ID, media.Asset)
			if err != nil {
				return err
			}
			track := pptmedia.VideoTrack{Path: path}
			if media.Kind == pptx.VideoMedia {
				rect := objectBounds(page.Shapes, media.Picture.ID, scale, p, page)
				track.Rect = image.Rect(int(bounds.X+rect.X), int(bounds.Y+rect.Y), int(bounds.X+rect.X+rect.W), int(bounds.Y+rect.Y+rect.H))
				if track.Rect.Empty() {
					continue
				}
			}
			part.Tracks = append(part.Tracks, track)
		}
		pages = append(pages, part)
		slides = append(slides, page)
	}
	v.p.Slides = slides
	cpu := &paint.CPU{}
	var list paint.List
	var now time.Time
	render := func(_ context.Context, index int, at time.Duration) (image.Image, error) {
		now = time.Unix(1, 0)
		show := slideview.NewShow(slides, index, func() time.Time { return now })
		show.SetExportTime(at, pages[index].Duration)
		list.Reset()
		paintShowFrame(&list, v, show, area)
		err := cpu.Render(&list, geom.Size{W: width, H: height}, 1)
		return cpu.Image(), err
	}
	return bundle.Export(ctx, target, width, height, fps, pages, render, progress)
}

func stagePPTMedia(dir, file string, asset pptx.MediaAsset) (string, error) {
	ext := asset.Extension
	if len(ext) > 8 || len(ext) < 2 || ext[0] != '.' || strings.ContainsAny(ext, "/\\:") {
		return "", errors.New(i18n.T("slides.media.unrecognizedMediaFileType"))
	}
	path := filepath.Join(dir, file+ext)
	return path, os.WriteFile(path, asset.Data(), 0600)
}
