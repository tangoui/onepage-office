package shell

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

type pptDocument struct {
	textboxPreset     pptTextBoxDialog
	recordedSlide     *pptx.Slide
	recordedVideo     int
	insertExtras      pptInsertExtras
	poster            bool
	fontsReplaced     bool
	undo, redo        []pptHistoryEntry
	print             pptPrintState
	anim              pptAnimationState
	show              *pptShowState
	brush             *pptx.SpShape
	dialog            pptDialogState
	chartEdit         chartEditor
	smartArt          pptSmartArtEditor
	review            pptReviewState
	home              pptHomeState
	search            pptSearchState
	wps               pptWPSState
	master            pptMasterEditor
	paperMaster       pptPaperEditor
	ink               pptInkReview
	screenCapture     pptScreenCapture
	chartEditID       int
	flags             map[string]bool
	p                 *pptx.Presentation
	index             int
	views             map[*pptx.Slide]*slideview.View
	images            map[string]image.Image
	raster            pptImageRaster
	thumbRasters      pptThumbRasters
	thumbFirst        int
	thumbEnd          int
	thumbs            map[*pptx.Slide]image.Image
	versions          map[*pptx.Slide]int
	pending           map[*pptx.Slide]bool
	thumbResults      chan pptThumbResult
	selected          []int
	focus, thumbFocus ui.ID
	notesHeight       float32
	notesSizeRevision *ui.Signal[struct{}]
	hideNotes         bool
	fitWidth          bool    // the slide spans the stage width and scrolls
	stageScroll       float32 // vertical scroll of a slide taller than the stage
	stageScrollX      float32 // horizontal scroll of a slide wider than the stage
	stageRevision     *ui.Signal[struct{}]
	thumbRevision     *ui.Signal[struct{}]
	tabRevision       *ui.Signal[struct{}]
	selectionRevision *ui.Signal[struct{}]
	viewMode          int
	origin            os.FileInfo
	edit              *pptTextEdit
	drag              pptDrag
	thumbDrag         pptThumbDrag
	resizeNotes       bool
	notesStart        float32
	notesY            float32
}

func newPPTDocument(p *pptx.Presentation) *pptDocument {
	return &pptDocument{p: p, flags: map[string]bool{"pguide": true}, views: map[*pptx.Slide]*slideview.View{}, images: map[string]image.Image{},
		thumbs: map[*pptx.Slide]image.Image{}, versions: map[*pptx.Slide]int{}, pending: map[*pptx.Slide]bool{},
		notesHeight: 84, selected: []int{0}}
}

func (s *Shell) activePPT() *pptDocument {
	if tab := s.ws.Active(); tab != nil {
		v, _ := tab.Payload.(*pptDocument)
		return v
	}
	return nil
}

func (s *Shell) openPPT(path string) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	if tab := s.ws.FindPath(absolute); tab != nil && tab.Payload != nil {
		s.ws.Activate(tab.ID)
		s.addRecent(absolute)
		return
	}
	p, err := loadPresentationFile(context.Background(), absolute)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	tab, err := s.ws.Open(absolute)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	v := newPPTDocument(p)
	v.origin, _ = os.Stat(absolute)
	tab.Payload = v
	s.addRecent(absolute)
}

func (v *pptDocument) current() *pptx.Slide {
	if len(v.p.Slides) == 0 {
		return nil
	}
	return v.p.Slides[min(max(0, v.index), len(v.p.Slides)-1)]
}

func (v *pptDocument) view() *slideview.View {
	slide := v.current()
	if slide == nil {
		return nil
	}
	return v.viewFor(slide)
}

func (v *pptDocument) viewFor(slide *pptx.Slide) *slideview.View {
	out := v.views[slide]
	if out == nil {
		out = slideview.New(slide, float64(v.p.SlideWEMU), float64(v.p.SlideHEMU))
		out.FrameFor = func(shape pptx.Shape) dml.Xfrm {
			if x, ok := shape.(*pptx.SpShape); ok {
				return slidepaint.ShapeTransform(slide, v.p, x)
			}
			if x := slideview.Xfrm(shape); x != nil {
				return *x
			}
			return dml.Xfrm{}
		}
		out.OnCheckpoint = func() { v.record(pptHistoryEntry{slide: slide, local: out}) }
		v.views[slide] = out
	}
	out.Width, out.Height = float64(v.p.SlideWEMU), float64(v.p.SlideHEMU)
	return out
}

func (v *pptDocument) goTo(index int, extend bool) {
	if index < 0 || index >= len(v.p.Slides) {
		return
	}
	if index != v.index {
		v.edit = nil
		v.index = index
		v.view().Selected = nil
	}
	if !extend {
		v.selected = []int{index}
	} else if i := slices.Index(v.selected, index); i >= 0 {
		v.selected = slices.Delete(v.selected, i, i+1)
	} else {
		v.selected = append(v.selected, index)
	}
}

func (v *pptDocument) addSlide(template *pptx.Layout) bool {
	if v.poster {
		return false
	}
	if template == nil {
		if len(v.p.Layouts) > 1 {
			template = v.p.Layouts[1]
		} else if len(v.p.Layouts) > 0 {
			template = v.p.Layouts[0]
		}
	}
	at := min(v.index+1, len(v.p.Slides))
	v.recordDeck()
	slide := v.p.AddSlide(template, at)
	if slide == nil {
		return false
	}
	if template != nil {
		for _, shape := range template.Shapes {
			ref, ok := shape.(*pptx.SpShape)
			if !ok || ref.Placeholder == nil {
				continue
			}
			ph := *ref.Placeholder
			slide.AddShape(&pptx.SpShape{Name: ref.Name, Placeholder: &ph, Text: &dml.TextBody{Paras: []dml.Para{{}}}})
		}
	}
	v.goTo(at, false)
	return true
}

func (v *pptDocument) reorder(indices []int, boundary int) bool {
	if len(indices) == 0 || boundary < 0 || boundary > len(v.p.Slides) {
		return false
	}
	current := v.current()
	var moved, remaining []*pptx.Slide
	insertAt := 0
	for index, slide := range v.p.Slides {
		if slices.Contains(indices, index) {
			moved = append(moved, slide)
		} else {
			remaining = append(remaining, slide)
			if index < boundary {
				insertAt++
			}
		}
	}
	order := slices.Insert(remaining, insertAt, moved...)
	if slices.Equal(order, v.p.Slides) {
		return false
	}
	v.recordDeck()
	v.p.SetSlideOrder(order)
	v.index = slices.Index(v.p.Slides, current)
	v.selected = make([]int, len(moved))
	for i := range moved {
		v.selected[i] = insertAt + i
	}
	return true
}

func (v *pptDocument) setNotes(value string) bool {
	slide := v.current()
	if slide == nil || value == slide.Notes {
		return false
	}
	v.view().Checkpoint()
	slide.Notes = value
	slide.Touch()
	return true
}

func (v *pptDocument) changed(tab *workspace.Doc) {
	if !tab.Dirty {
		formSignal(&v.tabRevision).Notify()
	}
	tab.Dirty = true
	if s := v.current(); s != nil {
		delete(v.thumbs, s)
		v.versions[s]++
		formSignal(&v.thumbRevision).Notify()
	}
}

func (v *pptDocument) removeSlides() bool {
	indices := v.selected
	if len(indices) == 0 {
		indices = []int{v.index}
	}
	keep := make([]*pptx.Slide, 0, len(v.p.Slides))
	for i, s := range v.p.Slides {
		if !slices.Contains(indices, i) || len(v.p.Slides) == 1 {
			keep = append(keep, s)
		}
	}
	if len(keep) == 0 {
		keep = append(keep, v.current())
	}
	if len(keep) == len(v.p.Slides) {
		return false
	}
	v.recordDeck()
	v.p.SetSlideOrder(keep)
	v.goTo(min(v.index, len(keep)-1), false)
	return true
}

func (s *Shell) drawSlide(c *ui.Context, tab *workspace.Doc) {
	v := s.activePPT()
	if v == nil && tab.Path == "" {
		v = newPPTDocument(pptx.New())
		tab.Payload = v
		widget.Changed(c)
	}
	if v == nil {
		return
	}
	if tab.ViewCount() > 1 {
		c.WakeAt(c.Now().Add(250 * time.Millisecond))
	}
	defer s.drawPPTWPSDialog(c, tab, v)
	defer s.drawPPTReviewDropdownDialogs(c, tab, v)
	defer s.drawPPTHomeDialogs(c, tab, v)
	defer s.drawPPTInsertExtras(c, tab, v)
	defer s.drawPPTTextBoxPreset(c, v)
	defer s.drawPPTPrint(c, v)
	defer s.drawPPTInkReview(c, tab, v)
	defer s.drawPPTScreenCapture(c, tab, v)
	if v.viewMode == pptMasterMode {
		s.drawPPTMaster(c, tab, v)
		return
	}
	if v.viewMode == pptPaperMasterMode {
		s.drawPPTPaperMaster(c, tab, v)
		return
	}
	if v.viewMode == 1 {
		s.drawPPTSorter(c, tab, v)
		return
	}
	if v.viewMode == 2 || v.viewMode == 3 {
		s.drawPPTReading(c, v)
		return
	}
	p := s.palette()
	left := float32(196)
	if c.Size().W <= 760 {
		left = 0
	}
	ui.Row(c, func() {
		if left > 0 {
			ui.Scope(c, "slide-thumbnails", func() {
				s.drawPPTThumbnails(c, tab, v, left)
			})
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
		}
		ui.Column(c, func() {
			formSignal(&v.notesSizeRevision).Get(c)
			ui.Scope(c, "slide-stage", func() {
				s.drawPPTStage(c, tab, v, left)
			})
			if !v.hideNotes {
				ui.Column(c, func() {
					s.measureDraw("ppt_notes", func() { s.drawPPTNotes(c, tab, v) })
				}, layout.H(v.notesHeight), layout.Shrink(0)).Bg(p.Panel)
			}
		}, layout.Grow(1), layout.MinW(0), layout.MinH(0)).Bg(p.Desk)
		if v.anim.pane {
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			s.drawPPTAnimation(c, tab, v)
		} else if v.flags["taskPane"] && c.Size().W >= 720 {
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			s.drawPPTTaskPane(c, v)
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
	s.drawPPTDialogs(c, v, tab)
	s.drawPPTShowSettings(c, v)
	s.drawPPTAnimationOptions(c, tab, v)
}

func (v *pptDocument) status() []string {
	name := "Office"
	if v.p.Theme != nil && v.p.Theme.Name != "" {
		name = v.p.Theme.Name
	}
	return []string{fmt.Sprintf(i18n.T("slides.slide"), v.index+1, len(v.p.Slides)), i18n.T("slides.theme") + name}
}

func (s *Shell) drawPPTStatus(c *ui.Context, v *pptDocument) {
	p := s.palette()
	b := ui.Row(c, func() { label(c, i18n.T("slides.notes"), 11.8, p.Ink3) }, layout.H(24), layout.Middle(), layout.PadVH(0, 4))
	if buttonHit(c, b, i18n.T("slides.notes"), false, p.Hover).Clicked {
		v.hideNotes = !v.hideNotes
		widget.Changed(c)
	}
	ink := p.Ink3
	if v.fitWidth {
		ink = p.PPT
	}
	fit := ui.Row(c, func() { label(c, i18n.T("slides.fitWidth"), 11.8, ink) }, layout.H(24), layout.Middle(), layout.PadVH(0, 4))
	if v.fitWidth {
		fit.Bg(p.KindSoft(kind.PPT)).Radius(4).A11yState(a11y.Selected)
	}
	if buttonHit(c, fit, i18n.T("slides.fitWidth"), false, p.Hover).Clicked {
		v.fitWidth, v.stageScroll, v.stageScrollX = !v.fitWidth, 0, 0
		widget.Changed(c)
	}
}
