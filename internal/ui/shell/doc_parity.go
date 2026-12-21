package shell

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

type wordViewFlags struct {
	editMarks, eyeProtection, tableGuides, noteSeparator, twoPages, fullScreen bool
	taskPane, taskPaneReview                                                   bool
}

func (v *wordDocument) parityFlag(id string) *bool {
	switch id {
	case "d:edit-marks":
		return &v.wordViewFlags.editMarks
	case "d:eye-protection":
		return &v.wordViewFlags.eyeProtection
	case "d:table-guides":
		return &v.wordViewFlags.tableGuides
	case "d:note:separator":
		return &v.wordViewFlags.noteSeparator
	case "d:two-pages":
		return &v.wordViewFlags.twoPages
	case "d:fullscreen":
		return &v.wordViewFlags.fullScreen
	case "d:task-pane":
		return &v.wordViewFlags.taskPane
	}
	return nil
}

func (s *Shell) registerWordParity(add func(command.Command)) {
	for _, entry := range []struct {
		id, label string
		edit      bool
	}{
		{"d:paragraph-menu", "doc.dropdown.paragraphLayout", true},
		{"d:home-arrange", "doc.dropdown.arrange", false},
		{"d:home-settings", "shell.commands.settings", false},
		{"d:screen-ocr", "doc.dropdown.textIdentification", false},
		{"d:screen-grab", "capture.takeScreenshot", false},
		{"d:code-gallery", "doc.dropdown.chartGallery", true},
		{"d:more-objects", "doc.dropdown.moreObjects", true},
		{"d:home-translate", "m6d.translation", false},
		{"d:efficiency", "doc.dropdown.efficiencyTools", false},
		{"d:blank-page", "doc.parity.blankPage", true},
		{"d:quick-parts", "doc.dropdown.quickParts", true},
		{"d:page-settings-menu", "shell.commands.settings", true},
		{"d:cover-page", "doc.parity.coverPage", true},
		{"d:bookmark", "doc.parity.bookmark", false},
		{"d:icon", "doc.parity.icons", true},
		{"d:attachment", "doc.parity.attachment", false},
		{"d:media-audio", "ribbon.toolbar.audio", true},
		{"d:media-video", "ribbon.toolbar.video", true},
		{"d:office-object", "doc.parity.object", true},
		{"d:word-art", "doc.parity.wordArt", true},
		{"d:drop-cap", "doc.parity.dropCap", true},
		{"d:smart-art", "doc.parity.smartArt", true},
		{"d:date", "ribbon.toolbar.date", true},
		{"d:insert-document", "doc.parity.insertDocument", true},
		{"d:delete-section", "doc.parity.deleteSection", true},
		{"d:line-numbers", "doc.parity.lineNumbers", true},
		{"d:themes", "doc.parity.themes", true},
		{"d:text-direction", "doc.parity.textDirection", true},
		{"d:toc:update", "word.insert.updateTable", false},
		{"d:figure-table", "doc.parity.figureTable", true},
		{"d:index-mark", "doc.parity.markIndex", true},
		{"d:index-insert", "doc.parity.insertIndex", true},
		{"d:index-update", "doc.parity.updateIndex", false},
		{"d:note:prev", "doc.parity.prevFootnote", false},
		{"d:note:next", "doc.parity.nextFootnote", false},
		{"d:note:prev-end", "doc.parity.prevEndnote", false},
		{"d:note:next-end", "doc.parity.nextEndnote", false},
		{"d:review-display", "doc.parity.reviewDisplay", false},
		{"d:edit-marks", "doc.parity.editMarks", false},
		{"d:paragraph-shading", "ribbon.toolbar.shading", true},
		{"d:paragraph-borders", "ribbon.toolbar.border", true},
		{"d:toc:level", "doc.parity.tocLevel", true},
		{"d:note:separator", "doc.parity.noteSeparator", false},
		{"d:table-guides", "doc.parity.tableGridlines", false},
		{"d:eye-protection", "doc.parity.eyeProtection", false},
		{"d:two-pages", "ribbon.toolbar.twoPages", false},
		{"d:fullscreen", "doc.parity.fullScreen", false},
		{"d:task-pane", "doc.parity.taskPane", false},
		{"d:macro-security", "doc.parity.macroSecurity", false},
		{"d:addins", "doc.parity.addins", false},
	} {
		add(command.Command{ID: entry.id, Label: i18n.T(entry.label), Enabled: func() bool {
			if !s.wordReady() {
				return false
			}
			document := s.activeDocument().editor.Document
			return (!entry.edit || !document.Settings.ReadOnly) && (entry.id != "d:delete-section" || len(document.Sections) > 1)
		}, Checked: func() bool {
			if v := s.activeDocument(); v != nil {
				if flag := v.parityFlag(entry.id); flag != nil {
					return *flag
				}
			}
			return false
		}, Run: func(string) { s.runWordParity(entry.id) }})
	}
	s.registerWordWindows(add)
}

func (s *Shell) runWordParity(id string) {
	v := s.activeDocument()
	e := v.editor
	if flag := v.parityFlag(id); flag != nil {
		*flag = !*flag
		if id == "d:two-pages" || id == "d:fullscreen" {
			s.setWordView(v, wordPage)
			v.jump, v.jumpPage = true, v.page
		}
		return
	}
	switch id {
	case "d:blank-page":
		e.InsertInline(&docx.Run{Text: "\n\n", Props: e.CurrentFont(), BreakTypes: map[int]string{0: "page", 1: "page"}})
		s.wordChanged(v)
	case "d:cover-page":
		v.cover = wordCoverDialog{open: true}
	case "d:bookmark":
		v.bookmark = wordBookmarkDialog{open: true}
	case "d:icon":
		v.insert.iconGallery = true
	case "d:attachment":
		v.attachmentOpen = true
	case "d:media-audio", "d:media-video":
		s.insertWordMedia(v, id == "d:media-video")
	case "d:office-object":
		s.insertWordFile(v, s.docSave.objectPick, e.Document.AddOfficeObject, "doc.parity.objectReadError")
	case "d:word-art":
		v.wordArt = wordArtDialog{open: true, color: "2B6CF0", prior: e.CurrentWordArt()}
		if art := v.wordArt.prior; art != nil {
			{
				var nextValue string
				var nextColor string
				var nextShadow bool
				nextValue, nextColor, nextShadow = art.Text, art.Color, art.Shadow
				v.wordArt.value = nextValue
				v.wordArt.color = nextColor
				v.wordArt.shadowSignal().Set(nextShadow)
			}
		}
	case "d:smart-art":
		v.processDiagram = wordProcessDialog{open: true}
	case "d:date":
		e.Paste(time.Now().Format(i18n.T("format.date")))
		s.wordChanged(v)
	case "d:insert-document":
		s.importWordText(v)
	case "d:delete-section":
		e.DeleteSectionBreak()
		s.wordChanged(v)
	case "d:toc:update":
		e.UpdateTOC()
		s.wordChanged(v)
	case "d:index-mark":
		v.indexEntry = wordIndexDialog{open: true, term: strings.Join(strings.Fields(e.SelectedText()), " ")}
	case "d:index-insert":
		e.InsertIndex()
		s.wordChanged(v)
	case "d:index-update":
		e.UpdateIndex()
		s.wordChanged(v)
	case "d:note:prev", "d:note:next", "d:note:prev-end", "d:note:next-end":
		s.travelWordNote(v, strings.HasSuffix(id, "-end"), strings.HasPrefix(id, "d:note:next"))
	case "d:review-display":
		s.flags["docCmt"] = !s.flags["docCmt"]
	case "d:macro-security", "d:addins":
		v.parityDialog = id
	}
}

func (s *Shell) importWordText(v *wordDocument) {
	if s.docSave.importPick == nil {
		return
	}
	name, err := s.docSave.importPick()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	doc, _, _, err := loadWordFile(context.Background(), name)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	if body := doc.BodyText(); body != "" {
		v.editor.Paste(body)
	}
	s.wordChanged(v)
}

func (s *Shell) travelWordNote(v *wordDocument, endnote, next bool) {
	var notes []docview.NoteAnchor
	for _, anchor := range v.editor.NoteAnchors() {
		if anchor.Endnote == endnote {
			notes = append(notes, anchor)
		}
	}
	if len(notes) == 0 {
		return
	}
	// The current note is identified by its reference even while the page is
	// scrolled to the note body.
	caret := v.editor.Selection.Focus
	target := notes[0]
	if next {
		for _, anchor := range notes {
			if docview.Compare(anchor.Pos, caret) > 0 {
				target = anchor
				break
			}
		}
	} else {
		target = notes[len(notes)-1]
		for i := len(notes) - 1; i >= 0; i-- {
			if docview.Compare(notes[i].Pos, caret) < 0 {
				target = notes[i]
				break
			}
		}
	}
	v.editor.SetCaret(target.Pos, false)
	s.wordJumpNote(v, target)
}

func (s *Shell) wordParityMenu(c *ui.Context, bounds geom.Rect, item ribbon.Item) bool {
	switch item.Action {
	case "d:review-display":
		return s.wordReviewMenu(c, bounds, item.Label)
	case "d:chinese:ruby":
		var menu []widget.MenuItem
		for _, action := range []string{"ruby", "enclose", "combine"} {
			menu = append(menu, widget.MenuItem{Label: wordChineseActions()[action], Run: func() {
				s.run(c, "d:chinese:"+action)
			}})
		}
		widget.OpenMenu(c, item.Label, menu, geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:paragraph-shading", "d:paragraph-borders", "d:toc:level":
		widget.OpenMenu(c, item.Label, s.wordParagraphMenu(c, item.Action), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:line-numbers":
		widget.OpenMenu(c, item.Label, s.wordLineNumberMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "flag:docSide":
		widget.OpenMenu(c, item.Label, s.wordNavigationMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:zoom":
		widget.OpenMenu(c, item.Label, s.wordZoomMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:arrange-windows":
		widget.OpenMenu(c, item.Label, s.wordArrangeWindowMenu(), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:note-settings":
		if !item.Dropdown {
			return false
		}
		widget.OpenMenu(c, item.Label, []widget.MenuItem{
			{Label: i18n.T("doc.dropdown.noteSettings"), Run: func() { s.run(c, "d:note-settings") }},
		}, geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:document-view", "d:compare", "d:readAloud", "d:translate", "d:spell", "d:comment":
		if !item.Dropdown {
			return false
		}
		widget.OpenMenu(c, item.Label, s.wordExtraReviewMenu(c, item.Action), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:table":
		widget.OpenMenu(c, item.Label, s.wordTableMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:blank-page", "d:hdr", "d:attachment", "d:quick-parts":
		if !item.Dropdown {
			return false
		}
		widget.OpenMenu(c, item.Label, s.wordExtraInsertMenu(c, item.Action), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:screen-grab", "d:screen-ocr":
		widget.OpenMenu(c, item.Label, s.wordCaptureMenu(c, item.Action == "d:screen-ocr"), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:home-translate":
		if s.TranslationAllowed() {
			widget.OpenMenu(c, item.Label, s.wordExtraReviewMenu(c, "d:translate"), geom.Pt(bounds.X, bounds.Bottom()+3))
		}
		return true
	case "d:code-gallery", "d:more-objects":
		widget.OpenMenu(c, item.Label, s.wordCodeMenu(c, item.Action == "d:code-gallery"), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:paragraph-menu", "d:home-arrange", "d:home-settings":
		widget.OpenMenu(c, item.Label, s.wordHomeMenu(c, item.Action), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:page-settings-menu":
		v := s.activeDocument()
		widget.OpenMenu(c, item.Label, []widget.MenuItem{
			{Label: i18n.T("word.view.pageSetup"), Run: func() { s.openWordPageSettings(v, 0); widget.Changed(c) }},
			{Label: i18n.T("ribbon.toolbar.paragraph"), Run: func() { s.wordFormatCommand("d:para", ""); widget.Changed(c) }},
		}, geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:efficiency":
		widget.OpenMenu(c, item.Label, s.wordEfficiencyMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:themes":
		widget.OpenMenu(c, item.Label, s.wordThemeMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:text-direction":
		widget.OpenMenu(c, item.Label, s.wordDirectionMenu(c), geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:drop-cap":
		v := s.activeDocument()
		var options []widget.MenuItem
		for _, choice := range []struct{ mode, key string }{
			{"", "ribbon.toolbar.none"}, {"drop", "doc.parity.dropCapInText"}, {"margin", "doc.parity.dropCapMargin"},
		} {
			options = append(options, widget.MenuItem{Label: i18n.T(choice.key), Run: func() {
				v.editor.SetDropCap(choice.mode)
				s.wordChanged(v)
				widget.Changed(c)
			}})
		}
		widget.OpenMenu(c, item.Label, options, geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	case "d:figure-table":
		v := s.activeDocument()
		var options []widget.MenuItem
		sequences := []string{i18n.T("word.caption.figure"), i18n.T("word.caption.table"), i18n.T("ribbon.toolbar.equation")}
		for _, sequence := range v.editor.Layout.FigureSequences() {
			if !slices.Contains(sequences, sequence) {
				sequences = append(sequences, sequence)
			}
		}
		for _, sequence := range sequences {
			options = append(options, widget.MenuItem{Label: sequence, Run: func() {
				v.editor.InsertFigureTable(sequence)
				s.wordChanged(v)
				widget.Changed(c)
			}})
		}
		widget.OpenMenu(c, item.Label, options, geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	default:
		return false
	}
}

func (s *Shell) wordParagraphMenu(c *ui.Context, action string) []widget.MenuItem {
	v := s.activeDocument()
	var menu []widget.MenuItem
	add := func(label string, edit func(*docx.ParaProps)) {
		menu = append(menu, widget.MenuItem{Label: label, Run: func() {
			v.editor.FormatParagraphs(edit)
			s.wordChanged(v)
			widget.Changed(c)
		}})
	}
	switch action {
	case "d:paragraph-shading":
		for _, shade := range []struct{ label, color string }{
			{"word.insert.noShading", "auto"}, {"word.appearance.lightBlue", "DBEAFE"},
			{"word.appearance.lightGreen", "DCFCE7"}, {"word.appearance.lightYellow", "FEF3C7"},
			{"word.appearance.lightGray", "F3F4F6"}, {"word.appearance.lightPink", "FCE7F3"},
		} {
			add(i18n.T(shade.label), func(p *docx.ParaProps) { p.Shading = shade.color })
		}
	case "d:paragraph-borders":
		sides := []string{"top", "right", "bottom", "left"}
		line := docx.Border{Style: "single", SizeEighthPt: 8}
		for i, label := range []string{"doc.parity.topBorder", "doc.parity.rightBorder", "doc.parity.bottomBorder", "doc.parity.leftBorder"} {
			side := sides[i]
			add(i18n.T(label), func(p *docx.ParaProps) {
				p.Borders = maps.Clone(p.Borders)
				if p.Borders == nil {
					p.Borders = make(map[string]docx.Border)
				}
				if p.Borders[side].Style == line.Style {
					p.Borders[side] = docx.Border{Style: "nil"}
				} else {
					p.Borders[side] = line
				}
			})
		}
		add(i18n.T("word.insert.allBorders"), func(p *docx.ParaProps) {
			p.Borders = map[string]docx.Border{"top": line, "right": line, "bottom": line, "left": line}
		})
		add(i18n.T("word.insert.noBorder"), func(p *docx.ParaProps) {
			off := docx.Border{Style: "nil"}
			p.Borders = map[string]docx.Border{"top": off, "right": off, "bottom": off, "left": off}
		})
	case "d:toc:level":
		for level := range 9 {
			add(fmt.Sprintf(i18n.T("doc.parity.level"), level+1), func(p *docx.ParaProps) {
				p.OutlineSet, p.OutlineLevel = true, level
			})
		}
		add(i18n.T("word.commands.bodyText"), func(p *docx.ParaProps) { p.OutlineSet, p.OutlineLevel = true, 9 })
	}
	return menu
}

func (s *Shell) drawWordParityDialog(c *ui.Context, v *wordDocument) {
	if v.parityDialog == "" {
		return
	}
	security := v.parityDialog == "d:macro-security"
	title := i18n.T("doc.parity.addins")
	if security {
		title = i18n.T("doc.parity.macroSecurity")
	}
	open := true
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 430, Centered: true, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if security {
					if !s.MacrosAllowed() {
						ui.Text(c, i18n.T("macro.policyBlocked"))
						return
					}
					disabled := s.macros.disabled
					if bindField(c, &disabled, func(signal *ui.Signal[bool]) *ui.CheckboxW {
						// TODO(signals-field)
						return ui.Checkbox(c, i18n.T("doc.parity.disableMacros"), signal)
					}).Changed() {
						s.SetMacrosDisabled(disabled)
					}
					return
				}
				s.drawWordAddins(c)
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &open)
	if !open {
		v.parityDialog = ""
	}
}

func (s *Shell) drawWordAddins(c *ui.Context) {
	if s.st.Policy().DisablePlugins {
		ui.Text(c, i18n.T("policy.locked"))
		return
	}
	empty := true
	for _, addin := range s.plugins.items {
		for _, button := range addin.Buttons {
			if !button.AppliesTo(kind.DOC) {
				continue
			}
			empty = false
			if ui.Button(c, button.Label(i18n.Locale())).Clicked() {
				s.runPlugin(addin.ID + "/" + button.ID)
			}
		}
	}
	if empty {
		ui.Text(c, i18n.T("doc.parity.noAddins"))
	}
}
