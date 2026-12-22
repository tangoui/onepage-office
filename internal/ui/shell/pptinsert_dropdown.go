package shell

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pptInsertExtras struct {
	open                     bool
	mode, rows, cols, symbol string
}

func (s *Shell) pptInsertDropdown(c *ui.Context, v *pptDocument, title string) []widget.MenuItem {
	if s.ws.Active().RibbonTab != "ribbon.tab.insert" {
		return nil
	}
	command := func(key, icon, id string) widget.MenuItem { return s.pptMenuCommand(c, key, icon, id) }
	switch title {
	case i18n.T("slides.dropdown.capture.menu"), i18n.T("slides.dropdown.capture.ocr"):
		return s.pptCaptureMenu(title)
	case i18n.T("ribbon.toolbar.chart"):
		return []widget.MenuItem{command("ribbon.toolbar.chart", "chart", "p:ins:chart")}
	case i18n.T("ribbon.toolbar.pictures"):
		return []widget.MenuItem{
			command("word.insert.thisDevice", "image", "p:ins:img"),
			{Label: i18n.T("slides.dropdown.insert.multiPictures"), Icon: "image", Disabled: s.pptSave.media.app == nil, Run: func() { s.insertPicturesOnSlides(v) }},
			s.pptImagePDFMenuItem(),
		}
	case i18n.T("ribbon.toolbar.video"):
		return []widget.MenuItem{
			command("slides.dropdown.insert.localVideo", "video", "p:ins:video"),
			{Label: i18n.T("slides.dropdown.insert.linkVideo"), Icon: "link", Disabled: s.pptSave.media.app == nil, Run: func() { s.insertPPTLinkedMedia(v, pptx.VideoMedia) }},
		}
	case i18n.T("ribbon.toolbar.audio"):
		return []widget.MenuItem{
			command("slides.dropdown.insert.localAudio", "speaker", "p:ins:audio"),
			{Label: i18n.T("slides.dropdown.insert.linkAudio"), Icon: "link", Disabled: s.pptSave.media.app == nil, Run: func() { s.insertPPTLinkedMedia(v, pptx.AudioMedia) }},
			{Label: i18n.T("slides.dropdown.insert.backgroundMusic"), Icon: "speaker", Disabled: s.pptSave.media.app == nil, Run: func() { s.insertPPTBackgroundMusic(v, false) }},
			{Label: i18n.T("slides.dropdown.insert.linkBackgroundMusic"), Icon: "link", Disabled: s.pptSave.media.app == nil, Run: func() { s.insertPPTBackgroundMusic(v, true) }},
		}
	case i18n.T("ribbon.toolbar.equation"):
		return []widget.MenuItem{
			{Label: i18n.T("slides.dropdown.insert.newEquation"), Icon: "eq", Run: func() {
				v.wps.mode, v.wps.open, v.wps.equationID, v.wps.value = "equation", true, 0, ""
			}},
			{Label: i18n.T("slides.dropdown.insert.latex"), Icon: "eq", Run: func() {
				v.wps.mode, v.wps.open, v.wps.equationID, v.wps.value = "latex", true, 0, ""
			}},
		}
	case i18n.T("ribbon.toolbar.headerFooter"):
		return []widget.MenuItem{
			command("slides.parity.slideNumber", "header", "p:wps:number"),
			command("ribbon.toolbar.date", "calendar", "p:date"),
			{Separator: true},
			{Label: i18n.T("slides.dropdown.insert.headerFooter"), Icon: "header", Run: func() { v.dialog.fieldOpen = true }},
		}
	case i18n.T("slides.parity.hyperlink"):
		return []widget.MenuItem{
			command("slides.dropdown.insert.web", "link", "p:wps:link"),
			{Label: i18n.T("slides.dropdown.insert.localFile"), Icon: "open", Disabled: pptSelectedShape(v) == nil || s.pptSave.media.app == nil,
				Run: func() { s.insertPPTLocalLink(v) }},
		}
	case i18n.T("slides.dropdown.insert.moreObjects"):
		return []widget.MenuItem{
			{Label: i18n.T("slides.dropdown.insert.barcode"), Icon: "image", Run: func() { v.insertExtras = pptInsertExtras{mode: "barcode"} }},
			{Label: i18n.T("slides.dropdown.insert.qrcode"), Icon: "image", Run: func() { v.insertExtras = pptInsertExtras{mode: "qrcode"} }},
		}
	case i18n.T("slides.parity.attachment"):
		return []widget.MenuItem{command("slides.dropdown.insert.fileObject", "paper", "p:wps:attachment")}
	}
	return nil
}

func (s *Shell) insertPPTLocalLink(v *pptDocument) {
	w := &s.pptSave.media
	files, err := dialog.Open(w.app, dialog.FileOptions{Parent: w.surface, Title: i18n.T("slides.dropdown.insert.localFile")})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(files) == 0 {
		return
	}
	shape := pptSelectedShape(v)
	if shape == nil {
		return
	}
	v.view().Checkpoint()
	if err := v.current().SetShapeFileLink(shape, files[0]); err != nil {
		widget.Toast(err.Error())
		return
	}
	v.changed(s.ws.Active())
}

func (s *Shell) insertPicturesOnSlides(v *pptDocument) {
	w := &s.pptSave.media
	title := i18n.T("slides.dropdown.insert.multiPictures")
	paths, err := dialog.Open(w.app, dialog.FileOptions{Parent: w.surface, Title: title, Multiple: true,
		Filters: []dialog.FileFilter{{Name: i18n.T("ribbon.toolbar.pictures"), Patterns: []string{"*.png", "*.jpg", "*.jpeg", "*.gif"}}}})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if err := v.insertPictureFilesOnSlides(s.ws.Active(), paths); err != nil {
		widget.Toast(err.Error())
	}
}

func (v *pptDocument) insertPictureFilesOnSlides(tab *workspace.Doc, paths []string) error {
	if len(paths) == 0 || v.poster {
		return nil
	}
	restore := v.deckState()
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			restore()
			return err
		}
		at := v.index + 1
		var blank *pptx.Layout
		for _, template := range v.p.Layouts {
			if template.Kind == "blank" {
				blank = template
				break
			}
		}
		if v.p.AddSlide(blank, at) == nil {
			restore()
			return errors.New(i18n.T("word.insert.couldnTReadThePicture"))
		}
		v.goTo(at, false)
		beforeUndo, beforeRedo := v.undo, v.redo
		ok := v.insertImage(raw)
		v.undo, v.redo = beforeUndo, beforeRedo
		if !ok {
			restore()
			return errors.New(i18n.T("word.insert.couldnTReadThePicture"))
		}
	}
	v.finishPPTDeckEdit(tab, restore)
	return nil
}

func (s *Shell) drawPPTInsertExtras(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.insertExtras
	if d.mode == "" {
		return
	}
	d.open = true
	spec := widget.DialogSpec{Width: 430}
	switch d.mode {
	case "table":
		spec.Title = i18n.T("word.insert.insertTable")
		spec.Body = func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("slides.menus.rows"), func() string { return d.rows }, func(next string) { d.rows = next })
				wordTextValue(c, i18n.T("slides.menus.columns"), func() string { return d.cols }, func(next string) { d.cols = next })
			}, layout.Pad(16), layout.Gap(7))
		}
		spec.OnOK = func() bool {
			rows, errRows := strconv.Atoi(strings.TrimSpace(d.rows))
			cols, errCols := strconv.Atoi(strings.TrimSpace(d.cols))
			if errRows != nil || errCols != nil || rows < 1 || cols < 1 || rows > 100 || cols > 100 {
				return false
			}
			if !v.insertTable(rows, cols) {
				return false
			}
			v.changed(tab)
			return true
		}
	case "barcode", "qrcode":
		spec.Title = i18n.T("slides.dropdown.insert." + d.mode)
		spec.Body = func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("ribbon.toolbar.text"), func() string { return d.symbol }, func(next string) { d.symbol = next })
			}, layout.Pad(16))
		}
		spec.OnOK = func() bool {
			if strings.TrimSpace(d.symbol) == "" {
				return false
			}
			data, err := pptx.CodePNG(d.symbol, d.mode == "qrcode")
			if err != nil {
				widget.Toast(err.Error())
				return false
			}
			if !v.insertImage(data) {
				return false
			}
			v.changed(tab)
			return true
		}
	case "symbols":
		spec.Title = i18n.T("slides.dropdown.insert.moreSymbols")
		spec.Body = func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for _, row := range []string{"αβγδεζηθλμπσφωΩ", "∀∂∃∇∈∉∑∏√∛∫≈≠≤≥", "←↑→↓↔↕⇒⇔✓✕★☆♦♠♣", "±×÷‰§¶∞♪↗↘†‡©®™"} {
					ui.Row(c, func() {
						for _, symbol := range row {
							if ui.Button(c, string(symbol)).Small().Clicked() {
								d.symbol += string(symbol)
							}
						}
					}, layout.Gap(1))
				}
				wordTextValue(c, i18n.T("ribbon.toolbar.symbol"), func() string { return d.symbol }, func(next string) { d.symbol = next })
			}, layout.Pad(12), layout.Gap(4))
		}
		spec.Width = 580
		spec.OnOK = func() bool {
			if strings.TrimSpace(d.symbol) == "" {
				return false
			}
			changed := false
			if v.edit != nil {
				changed = v.writeText(d.symbol)
			} else {
				changed = v.insertText(d.symbol, false)
			}
			if changed {
				v.changed(tab)
			}
			return changed
		}
	}
	widget.Dialog(c, &spec, &d.open)
	if !d.open {
		*d = pptInsertExtras{}
	}
}

func (s *Shell) insertPPTLinkedMedia(v *pptDocument, kind pptx.MediaKind) {
	w := &s.pptSave.media
	title, patterns, extent := "slides.dropdown.insert.linkAudio", pptAudioFiles, v.fraction(.42, .42, .16, .16)
	if kind == pptx.VideoMedia {
		title, patterns, extent = "slides.dropdown.insert.linkVideo", pptVideoFiles, v.fraction(.25, .25, .5, .5)
	}
	files, err := dialog.Open(w.app, dialog.FileOptions{Parent: w.surface, Title: i18n.T(title), Filters: []dialog.FileFilter{{Name: i18n.T(title), Patterns: patterns}}})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(files) == 0 {
		return
	}
	v.view().Checkpoint()
	pic, err := v.current().AddLinkedMedia(kind, files[0], extent)
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	v.view().Selected = []int{pic.ID}
	v.changed(s.ws.Active())
}

func (s *Shell) insertPPTBackgroundMusic(v *pptDocument, linked bool) {
	window := &s.pptSave.media
	title := i18n.T("slides.dropdown.insert.backgroundMusic")
	var name string
	var data []byte
	var err error
	if linked {
		title = i18n.T("slides.dropdown.insert.linkBackgroundMusic")
		var files []string
		files, err = dialog.Open(window.app, dialog.FileOptions{Parent: window.surface, Title: title,
			Filters: []dialog.FileFilter{{Name: title, Patterns: pptAudioFiles}}})
		if len(files) > 0 {
			name = files[0]
		}
	} else {
		name, data, err = window.pick(title, pptAudioFiles)
	}
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if name == "" {
		return
	}
	restore := v.deckState()
	if err := v.p.SetBackgroundMusic(name, data, linked); err != nil {
		widget.Toast(err.Error())
		return
	}
	v.finishPPTDeckEdit(s.ws.Active(), restore)
}
