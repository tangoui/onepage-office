package shell

import (
	"fmt"
	"onepage-office/internal/ui/widget"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	uitheme "github.com/tangoui/tango/ui/theme"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/theme"
)

func (s *Shell) drawStatus(c *ui.Context, d *workspace.Doc) {
	p, accent := s.palette(), s.accent()
	left, indicators, controls := statusItems(d.Kind)
	view := s.activePDF()
	x := s.activeXLS()
	word := s.activeDocument()
	xlsReady := x != nil && x.book != nil
	wordReady := word != nil && word.editor != nil
	ppt := s.activePPT()
	if view != nil {
		formSignal(&view.pageRevision).Get(c)
		left, indicators = pdfStatus(d, view)
	}
	if word != nil {
		formSignal(&word.pageRevision).Get(c)
		left, indicators = wordStatus(d, word)
	}
	if x != nil {
		formSignal(&x.editRevision).Get(c)
		formSignal(&x.selectionRevision).Get(c)
		if x.aggregate != "" {
			indicators = []string{x.aggregate}
		}
		left = []string{x.inputStatus()}
	}
	if ppt != nil {
		left, indicators = ppt.status(), nil
	}
	ui.Column(c, func() {
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Row(c, func() {
			for _, title := range left {
				label(c, title, 11.8, p.Ink3)
			}
			if chat := s.aiChats[d]; chat != nil && chat.host != "" && s.aiEnabled() {
				label(c, i18n.T("ai.sentTo", "host", chat.host), 11.8, p.Ink3)
			}
			if d.PartialContent {
				label(c, i18n.T("legacy.document.partialDisplay"), 11.8, p.Warn)
			}
			if wordReady {
				ui.Scope(c, "word-count", func() {
					formSignal(&word.wordCountRevision).Get(c)
					words := fmt.Sprintf(i18n.T("statusbar.words"), word.editor.StatusWords())
					box := ui.Row(c, func() { label(c, words, 11.8, p.Ink3) }, layout.H(24), layout.Middle())
					if buttonHit(c, box, words, false, p.Hover).Clicked {
						s.wordFormatCommand("d:count", "")
						widget.Changed(c)
					}
				})
				check := ui.Row(c, func() { label(c, i18n.T("ribbon.toolbar.spelling"), 11.8, p.Ink3) }, layout.H(24), layout.Middle())
				if buttonHit(c, check, i18n.T("ribbon.toolbar.spelling"), false, p.Hover).Clicked {
					s.openWordSpelling(word)
					widget.Changed(c)
				}
			}
			ui.Div(c, layout.Grow(1))
			if ppt != nil {
				s.drawPPTStatus(c, ppt)
			}
			if fontStatus := documentFontStatus(d); fontStatus != "" {
				label(c, fontStatus, 11.8, p.Ink3)
			}
			for _, title := range indicators {
				label(c, title, 11.8, p.Ink3)
			}
			ui.Row(c, func() {
				for i, control := range controls {
					ink := p.Ink3
					selected := i == 0
					if view != nil {
						selected = i == 0 && !view.Dual || i == 1 && view.Dual
					}
					if wordReady {
						selected = word.mode == wordViewTitle(i)
					}
					if xlsReady {
						_, current := x.current()
						selected = i == 0 && !current.eye || i == 2 && current.eye
					}
					if ppt != nil {
						selected = i == ppt.viewMode
					}
					if selected {
						ink = accent
					}
					box := ui.Row(c, func() { s.symbol(c, control.icon, 16, ink) },
						layout.Size(24, 22), layout.Center(), layout.Middle()).Radius(4)
					if selected {
						box.Bg(p.KindSoft(d.Kind))
					}
					hit := buttonHit(c, box, control.label, view == nil && !wordReady && !xlsReady && ppt == nil, p.Hover)
					s.controlTip(c, box, hit, control.label, "", "")
					if ppt != nil && hit.Clicked {
						if i == 3 {
							s.startPPTShow(ppt, ppt.index, false)
						} else {
							ppt.viewMode = i
						}
						widget.Changed(c)
					}
					if view != nil && hit.Clicked {
						if i == 2 {
							view.Reading = true
						} else {
							view.Dual = i == 1
						}
						widget.Changed(c)
					}
					if wordReady && hit.Clicked {
						s.setWordView(word, wordViewTitle(i))
						widget.Changed(c)
					}
					if xlsReady && hit.Clicked {
						s.runXLSRibbon(c, control.label)
					}
				}
			}, layout.Gap(1))
			ui.Row(c, func() {
				d.ObserveZoom(c)
				s.zoomButton(c, d, i18n.T("statusbar.zoomOut"), "minus2", -workspace.ZoomStep)
				ui.ConfigProvider(c).Components(uitheme.Components{Slider: uitheme.SliderToken{
					RailSize: 3, RailBg: p.Line2, RailHoverBg: p.Line2, TrackBg: accent, TrackHoverBg: accent,
					HandleSize: 12, HandleSizeHover: 12, HandleLineWidth: 1.5, HandleLineWidthHover: 1.5,
					HandleColor: accent, HandleActiveColor: accent, HandleBg: p.Panel,
				}}).Body(func() {
					zoom := ui.UseSignal(c, float64(d.Zoom))
					zoom.Set(float64(d.Zoom))
					if ui.Slider(c, zoom, float64(d.MinZoom()), workspace.MaxZoom).Step(workspace.ZoomStep).
						A11yLabel(i18n.T("ribbon.toolbar.zoom2")).Layout(layout.Size(100, 20), layout.Margin(geom.VH(0, 4))).Changed() {
						s.ws.SetZoom(d.ID, int(zoom.Peek()))
					}
				})
				s.zoomButton(c, d, i18n.T("statusbar.zoomIn"), "plus2", workspace.ZoomStep)
				percent := fmt.Sprintf("%d%%", d.Zoom)
				box := ui.Row(c, func() { label(c, percent, 11.8, p.Ink2) },
					layout.H(20), layout.MinW(38), layout.End(), layout.Middle()).Radius(4)
				if buttonHit(c, box, percent, false, p.Hover).Clicked {
					s.ws.SetZoom(d.ID, workspace.DefaultZoom)
				}
			}, layout.Gap(3), layout.Middle())
		}, layout.H(theme.StatusBarHeight-1), layout.Gap(16), layout.Middle(), layout.PadSE(0, 12, 10))
	}, layout.H(theme.StatusBarHeight), layout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) zoomButton(c *ui.Context, d *workspace.Doc, title, icon string, delta int) {
	p := s.palette()
	box := ui.Row(c, func() { s.symbol(c, icon, 14, p.Ink2) },
		layout.Size(20, 20), layout.Center(), layout.Middle()).Radius(4)
	if buttonHit(c, box, title, false, p.Hover).Clicked {
		s.ws.SetZoom(d.ID, d.Zoom+delta)
	}
}

type statusControl struct{ label, icon string }

func statusItems(k kind.Kind) (left, indicators []string, controls []statusControl) {
	switch k {
	case kind.PDF:
		return []string{i18n.T("statusbar.page11"), i18n.T("pdf.nothingSelected")}, nil,
			[]statusControl{{i18n.T("statusbar.singlePageContinuous"), "page1"}, {i18n.T("ribbon.toolbar.twoPages"), "cols"}, {i18n.T("ribbon.toolbar.readMode"), "read"}}
	case kind.XLS:
		return []string{i18n.T("statusbar.ready")}, nil, []statusControl{{i18n.T("ribbon.toolbar.normal"), "grid"}, {i18n.T("ribbon.toolbar.pageBreakPreview"), "page1"}, {i18n.T("ribbon.toolbar.eyeComfortMode"), "eye"}}
	case kind.DOC:
		return []string{i18n.T("statusbar.page112")}, nil,
			[]statusControl{{i18n.T("ribbon.toolbar.printLayout"), "page1"}, {i18n.T("ribbon.toolbar.outline"), "olist"}, {i18n.T("ribbon.toolbar.readMode"), "read"}, {i18n.T("ribbon.toolbar.webLayout"), "layout"}}
	case kind.PPT:
		return []string{i18n.T("statusbar.slide11")}, []string{i18n.T("slides.notes")},
			[]statusControl{{i18n.T("statusbar.normalView"), "layout"}, {i18n.T("ribbon.toolbar.slideSorter"), "grid"}, {i18n.T("ribbon.toolbar.readingView"), "read"}, {i18n.T("statusbar.fromCurrentSlide"), "play"}}
	}
	return nil, nil, nil
}
