package shell

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

type pptHomeState struct {
	open bool

	reuseDeck                    *pptx.Presentation
	reuseSelected                []*ui.Signal[bool]
	mode, align                  string
	from, to                     *ui.Signal[string]
	section                      int
	intersect, sectionsCollapsed bool
	pasteModeState               *ui.Signal[string]
}

func (d *pptHomeState) pasteModeSignal() *ui.Signal[string] {
	return formSignal(&d.pasteModeState)
}

func (s *Shell) pptHomeDropdown(c *ui.Context, anchor geom.Rect, v *pptDocument, title string) []widget.MenuItem {
	tab := s.ws.Active()
	if tab.RibbonTab != "ribbon.tab.home" && tab.RibbonTab != "ribbon.tab.insert" {
		return nil
	}
	d := &v.home
	key := func(name string) string { return i18n.T("slides.dropdown.home." + name) }
	popup := func(mode string) func() { return func() { d.mode = mode } }
	switch title {
	case i18n.T("ribbon.toolbar.paste"):
		haveObjects := len(s.pptClipboard.shapes) > 0
		return []widget.MenuItem{
			{Label: key("source"), Disabled: !haveObjects, Run: func() { s.pastePPTMode(c, v, "source") }},
			{Label: key("destination"), Disabled: !haveObjects, Run: func() { s.pastePPTMode(c, v, "destination") }},
			{Label: key("picture"), Disabled: !haveObjects, Run: func() { s.pastePPTMode(c, v, "picture") }},
			{Label: key("text"), Disabled: !haveObjects && c.Window().ReadClipboard() == "", Run: func() { s.pastePPTMode(c, v, "text") }},
			{Separator: true},
			{Label: i18n.T("sheet.clipboard.pasteSpecial"), Run: func() {
				d.mode = "paste"
				d.pasteModeSignal().Set("text")
				if haveObjects {
					d.pasteModeSignal().Set("source")
				}
			}},
		}
	case i18n.T("ribbon.toolbar.fromCurrentSlide"):
		return []widget.MenuItem{
			s.pptMenuCommand(c, "ribbon.toolbar.fromBeginning", "play", "p:play"),
			s.pptMenuCommand(c, "ribbon.toolbar.fromCurrentSlide", "play", "p:playcur"),
		}
	case i18n.T("ribbon.toolbar.newSlide"):
		return []widget.MenuItem{
			s.pptMenuCommand(c, "ribbon.toolbar.newSlide", "newslide", "p:new"),
			s.pptMenuCommand(c, "slides.thumbs.duplicateSlide", "dup", "p:slide:duplicate"),
			{Label: key("outline"), Run: func() {
				d.mode = "outline"
				formSignal(&d.from).Set("")
			}},
			{Label: key("reuse"), Disabled: s.opener == nil, Run: func() { s.openPPTReuseSlides(v) }},
			{Separator: true},
			{Label: key("layoutNew"), Run: func() { v.dialog.gallery, v.dialog.anchor = title, anchor }},
		}
	case i18n.T("ribbon.toolbar.section"):
		if tab.RibbonTab != "ribbon.tab.home" {
			return nil
		}
		sections := v.p.Sections()
		current := -1
		name := ""
		for _, section := range sections {
			if section.First > v.index {
				break
			}
			current, name = section.First, section.Name
		}
		has := len(sections) > 0
		return []widget.MenuItem{
			{Label: key("addSection"), Disabled: current == v.index, Run: func() {
				d.mode, d.section = "addSection", v.index
				formSignal(&d.from).Set("")
			}},
			{Label: key("renameSection"), Disabled: current < 0, Run: func() {
				d.mode, d.section = "renameSection", current
				formSignal(&d.from).Set(name)
			}},
			{Separator: true},
			{Label: key("removeSection"), Disabled: current < 0, Run: func() {
				if v.p.RemoveSection(current) {
					v.changed(tab)
				}
			}},
			{Label: key("removeSections"), Disabled: !has, Run: func() {
				if v.p.RemoveAllSections() {
					v.changed(tab)
				}
			}},
			{Separator: true},
			{Label: key("collapseSections"), Disabled: !has || d.sectionsCollapsed, Run: func() { d.sectionsCollapsed = true; v.viewMode = 0 }},
			{Label: key("expandSections"), Disabled: !has || !d.sectionsCollapsed, Run: func() { d.sectionsCollapsed = false; v.viewMode = 0 }},
		}
	case i18n.T("ribbon.toolbar.find"):
		return []widget.MenuItem{
			s.pptMenuCommand(c, "ribbon.toolbar.find", "find", "p:find"),
			s.pptMenuCommand(c, "word.review.replace", "rotate", "p:wps:replace"),
			{Label: key("replaceFont"), Run: func() {
				d.mode = "replaceFont"
				formSignal(&d.from).Set("")
				formSignal(&d.to).Set("")
			}},
		}
	case key("selection"):
		return []widget.MenuItem{
			s.pptMenuCommand(c, "slides.ribbon.selectAll", "select", "p:select:all"),
			{Label: key("audio"), Run: func() {
				v.view().Selected = nil
				clips := v.current().Media()
				for _, clip := range clips {
					if clip.Kind == pptx.AudioMedia {
						v.view().Selected = append(v.view().Selected, clip.Picture.ID)
					}
				}
			}},
			{Label: key("selectionPane"), Run: popup("selectionPane")},
			{Label: key("mouseMode"), Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					{Label: key("contains"), Checked: !d.intersect, Run: func() { d.intersect = false }},
					{Label: key("intersects"), Checked: d.intersect, Run: func() { d.intersect = true }},
				}
			}},
		}
	case key("settings"):
		return []widget.MenuItem{{Label: key("settings"), Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("ribbon.toolbar.font"), Run: func() {
					d.mode = "font"
					formSignal(&d.from).Set("")
					formSignal(&d.to).Set("")
				}},
				s.pptMenuCommand(c, "slides.dropdown.home.format", "crop", "p:size2"),
			}
		}}}
	}
	return nil
}

func (s *Shell) drawPPTHomeDialogs(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.home
	if d.mode == "reuse" {
		s.drawPPTReuseSlides(c, tab, v)
		return
	}
	if d.mode == "" {
		return
	}
	d.open = true
	spec := widget.DialogSpec{Title: i18n.T("slides.dropdown.home." + d.mode), Width: 430}
	column := func(body func()) func(*ui.Context, int) {
		return func(c *ui.Context, _ int) { ui.Column(c, body, layout.Pad(16), layout.Gap(7)) }
	}
	switch d.mode {
	case "grid":
		spec.Title = i18n.T("slides.dropdown.home.gridGuides")
		spec.Body = column(func() {
			for _, entry := range []struct{ label, flag string }{{"ribbon.toolbar.gridlines", "pgrid"}, {"slides.parity.referenceGuides", "referenceGuides"}, {"ribbon.toolbar.smartGuides", "pguide"}} {
				active := v.flags[entry.flag]
				activeDraft := controlDraft(c, "ppt-guide:"+entry.flag, active)
				if ui.Checkbox(c, i18n.T(entry.label), activeDraft).Changed() {
					v.flags[entry.flag] = activeDraft.Peek()
					widget.Changed(c)
				}
			}
		})
	case "selectionPane":
		spec.NoCancel = true
		spec.OK = i18n.T("shell.commands.close")
		spec.Body = column(func() {
			ui.Scroll(c, func() {
				for _, shape := range v.view().Shapes() {
					id := slideview.ShapeID(shape)
					selected := slices.Contains(v.view().Selected, id)
					selectedDraft := controlDraft(c, fmt.Sprintf("ppt-selection:%d", id), selected)
					if ui.Checkbox(c, fmt.Sprintf("%d · %s", id, pptShapeName(shape)), selectedDraft).Changed() {
						v.view().Toggle(id)
						widget.Changed(c)
					}
				}
			}, layout.H(220))
		})
	case "replaceFont", "font":
		if d.mode == "font" {
			spec.Title = i18n.T("ribbon.toolbar.font")
		}
		spec.Body = column(func() {
			if d.mode == "replaceFont" {
				wordTextSignal(c, i18n.T("ribbon.toolbar.find"), formSignal(&d.from))
			}
			wordTextSignal(c, i18n.T("ribbon.toolbar.font"), formSignal(&d.to))
		})
		spec.OnOK = func() bool {
			font := strings.TrimSpace(formSignal(&d.to).Peek())
			if font == "" || d.mode == "replaceFont" && strings.TrimSpace(formSignal(&d.from).Peek()) == "" {
				return false
			}
			restore := v.deckState()
			if d.mode == "replaceFont" {
				if v.p.ReplaceSlideFont(formSignal(&d.from).Peek(), font) > 0 {
					v.finishPPTDeckEdit(tab, restore)
				}
			} else if v.format("font", font) {
				v.changed(tab)
			}
			return true
		}
	case "addSection", "renameSection":
		spec.Body = column(func() { wordTextSignal(c, i18n.T("slides.review.sectionName"), formSignal(&d.from)) })
		spec.OnOK = func() bool {
			if err := v.p.SetSection(d.section, formSignal(&d.from).Peek()); err != nil {
				widget.Toast(err.Error())
				return false
			}
			v.changed(tab)
			return true
		}
	case "paste":
		spec.Title = i18n.T("sheet.clipboard.pasteSpecial")
		spec.Body = column(func() {
			var options []ui.Option
			if len(s.pptClipboard.shapes) > 0 {
				for _, mode := range []string{"source", "destination", "picture"} {
					options = append(options, ui.Option{Label: i18n.T("slides.dropdown.home." + mode), Value: mode})
				}
			}
			options = append(options, ui.Option{Label: i18n.T("slides.dropdown.home.text"), Value: "text"})
			ui.RadioGroup(c, d.pasteModeSignal(), options).Changed()
		})
		spec.OnOK = func() bool { s.pastePPTMode(c, v, d.pasteModeSignal().Peek()); return true }
	case "outline":
		spec.Body = column(func() {
			ui.TextArea(c, formSignal(&d.from)).Rows(7).A11yLabel(spec.Title).Changed()
		})
		spec.OnOK = func() bool { return v.pptSlidesFromOutline(tab, formSignal(&d.from).Peek()) }
	default:
		return
	}
	widget.Dialog(c, &spec, &d.open)
	if !d.open {
		d.mode = ""
	}
}
