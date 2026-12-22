package shell

import (
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

func pptSelectedShape(v *pptDocument) *pptx.SpShape {
	if v == nil || v.current() == nil || len(v.view().Selected) != 1 {
		return nil
	}
	shape, _ := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	return shape
}

func (s *Shell) registerPPTWPSInsert(add func(command.Command)) {
	add(command.Command{ID: "p:wps:smartart", Label: i18n.T("slides.parity.smartArt"),
		Enabled: func() bool { v := s.activePPT(); return v != nil && v.current() != nil && !v.poster },
		Run:     func(string) { v := s.activePPT(); v.wps.mode, v.wps.open = "smartart", true }})
	for _, item := range []struct{ id, title string }{
		{"object", "slides.parity.insertObject"},
		{"attachment", "slides.parity.attachment"},
	} {
		add(command.Command{ID: "p:wps:" + item.id, Label: i18n.T(item.title),
			Enabled: func() bool { v := s.activePPT(); return v != nil && v.current() != nil && !v.poster },
			Run:     func(string) { s.insertPPTAttachment(s.activePPT(), i18n.T(item.title)) }})
	}
	add(command.Command{ID: "p:wps:equation", Label: i18n.T("ribbon.toolbar.equation"),
		Enabled: func() bool { v := s.activePPT(); return v != nil && v.current() != nil && !v.poster },
		Run: func(string) {
			v := s.activePPT()
			shape := pptSelectedShape(v)
			if shape == nil || !v.openEquation(shape.ID) {
				v.wps.mode, v.wps.open, v.wps.equationID, v.wps.value = "equation", true, 0, ""
			}
		}})
	for _, item := range []struct{ id, key string }{{"link", "hyperlink"}, {"action", "actionSettings"}} {
		add(command.Command{ID: "p:wps:" + item.id, Label: i18n.T("slides.parity." + item.key),
			Enabled: func() bool { return pptSelectedShape(s.activePPT()) != nil },
			Run: func(string) {
				v := s.activePPT()
				d := &v.wps
				d.linkShape, d.linkSlide = pptSelectedShape(v), v.current()
				d.mode, d.open, d.value = item.id, true, ""
				address, target := d.linkSlide.ShapeLink(d.linkShape)
				if item.id == "link" {
					d.value = address
				} else if index := slices.Index(v.p.Slides, target); index >= 0 {
					d.value = strconv.Itoa(index + 1)
				}
			}})
	}
	add(command.Command{ID: "p:wps:number", Label: i18n.T("slides.parity.slideNumber"),
		Enabled: func() bool { v := s.activePPT(); return v != nil && v.current() != nil && !v.poster },
		Run:     func(string) { v := s.activePPT(); v.wps.mode, v.wps.open = "number", true }})
	add(command.Command{ID: "p:wps:icons", Label: i18n.T("slides.parity.icons"),
		Enabled: func() bool { v := s.activePPT(); return v != nil && v.current() != nil },
		Run:     func(string) { v := s.activePPT(); v.wps.mode, v.wps.open = "icons", true }})
}

func (s *Shell) drawPPTWPSInsert(c *ui.Context, tab *workspace.Doc, v *pptDocument) bool {
	d := &v.wps
	switch d.mode {
	case "smartart":
		s.drawPPTSmartArtGallery(c, tab, v)
	case "icons":
		s.drawPPTIconGallery(c, tab, v)
	case "number":
		title := i18n.T("slides.parity.slideNumber")
		apply := func(onlyCurrent bool) bool {
			restore := v.deckState()
			if v.p.InsertSlideNumbers(title, onlyCurrent, v.index) {
				v.finishPPTDeckEdit(tab, restore)
			}
			return true
		}
		widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 400, OK: i18n.T("ribbon.toolbar.applyToAll"),
			Alternate: i18n.T("slides.parity.applyCurrentSlide"), OnAlternate: func() bool { return apply(true) },
			OnOK: func() bool { return apply(false) }}, &d.open)
	case "link", "action":
		link := d.mode == "link"
		title, field := i18n.T("slides.parity.hyperlink"), i18n.T("word.insert.address")
		if !link {
			title, field = i18n.T("slides.parity.actionSettings"), i18n.T("slides.parity.slideNumber")
		}
		widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 460,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					wordTextValue(c, field, func() string { return d.value }, func(next string) { d.value = next })
				}, layout.Pad(16))
			}, OnOK: func() bool {
				slide, shape := d.linkSlide, d.linkShape
				if v.current() != slide || v.view().Shape(shape.ID) != shape {
					return true
				}
				restore := v.deckState()
				var err error
				if link {
					err = slide.SetShapeHyperlink(shape, d.value)
				} else {
					index, parseErr := strconv.Atoi(strings.TrimSpace(d.value))
					if parseErr != nil || index < 1 || index > len(v.p.Slides) {
						widget.Toast(i18n.T("slides.parity.invalidTarget"))
						return false
					}
					err = slide.SetShapeSlideLink(shape, v.p.Slides[index-1])
				}
				if err != nil {
					widget.Toast(i18n.T("slides.parity.invalidTarget"))
					return false
				}
				v.finishPPTDeckEdit(tab, restore)
				return true
			}}, &d.open)
	default:
		return false
	}
	return true
}

func (s *Shell) followPPTShowLink(v *pptDocument, show *pptShowState, bounds geom.Rect, at geom.Point) bool {
	state := show.state
	if state.Ended || state.Blank != "" || !bounds.Contains(at) {
		return false
	}
	slide := state.Slides[state.Index]
	view := slideview.New(slide, float64(v.p.SlideWEMU), float64(v.p.SlideHEMU))
	point := slideview.Point{X: float64(at.X-bounds.X) / float64(bounds.W) * view.Width,
		Y: float64(at.Y-bounds.Y) / float64(bounds.H) * view.Height}
	id := view.Hit(point)
	shape, ok := view.Shape(id).(*pptx.SpShape)
	if !ok {
		return false
	}
	address, target := slide.ShapeLink(shape)
	if target != nil {
		return state.Jump(slices.Index(state.Slides, target))
	}
	if file, err := url.Parse(address); err == nil && file.Scheme == "file" && file.Host == "" && show.media.app != nil {
		path := file.Path
		if runtime.GOOS == "windows" && len(path) > 2 && path[2] == ':' {
			path = path[1:]
		}
		if err := systemshell.OpenPath(show.media.app, filepath.FromSlash(path)); err != nil {
			widget.Toast(err.Error())
		}
		return true
	}
	if address == "" || s.pdf.openURL == nil {
		return false
	}
	if err := s.pdf.openURL(address); err != nil {
		widget.Toast(err.Error())
	}
	return true
}
