package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/chinesetype"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type wordChineseState struct {
	open                        bool
	action, text, value, choice string
	rows, columns               string
}

var wordChineseActions = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"convert": i18n.T("m6d.hanConvert"), "ruby": i18n.T("m6d.pinyin"),
		"enclose": i18n.T("m6d.enclose"), "combine": i18n.T("m6d.combine"),
		"grid": i18n.T("m6d.manuscript"),
	}
})

func (s *Shell) registerWordChinese(add func(command.Command)) {
	for action, label := range wordChineseActions() {
		add(command.Command{ID: "d:chinese:" + action, Label: label, Enabled: func() bool {
			return s.wordReady() && !s.activeDocument().editor.Document.Settings.ReadOnly
		},
			Run: func(string) { s.openWordChinese(s.activeDocument(), action) }})
	}
}

func (s *Shell) openWordChinese(v *wordDocument, action string) {
	editor := v.editor
	text := editor.SelectedText()
	state := wordChineseState{open: true, action: action, text: text}
	if action == "grid" {
		section := editor.Document.Sections[editor.SectionIndex()]
		state.rows, state.columns = "20", "20"
		state.choice = section.Grid.Type
		if section.Grid.LinePitch > 0 {
			h := section.PageHTwips - section.Margins[0] - section.Margins[2]
			state.rows = strconv.Itoa(h / section.Grid.LinePitch)
		}
		if pitch := section.Grid.CharacterPitch(11); pitch > 0 {
			w := section.PageWTwips - section.Margins[1] - section.Margins[3]
			state.columns = strconv.Itoa(int(float64(w)/20/pitch + .5))
		}
	} else {
		if action != "enclose" && text == "" || action != "convert" && strings.ContainsAny(text, "\n\t") {
			widget.Toast(i18n.T("m6d.selectText"))
			return
		}
		switch action {
		case "convert":
			state.choice = "s2t"
		case "ruby":
			state.value = chinesetype.Pinyin(text)
		case "enclose":
			state.choice = "\u25cb"
		case "combine":
			state.choice = "none"
		}
	}
	v.chinese = state
}

func (s *Shell) drawWordChinese(c *ui.Context, v *wordDocument) {
	d := &v.chinese
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: wordChineseActions()[d.action], Width: 455, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch d.action {
				case "convert":
					wordSelectValue(c, i18n.T("m6d.convertTo"), func() string { return d.choice }, func(next string) { d.choice = next }, wordOptions(
						[]string{"s2t", "s2tw", "s2hk", "t2s", "tw2s", "hk2s"},
						[]string{i18n.T("m6d.traditional"), i18n.T("m6d.taiwanTerms"), i18n.T("m6d.hongKongTerms"),
							i18n.T("m6d.simplified"), i18n.T("m6d.fromTaiwan"), i18n.T("m6d.fromHongKong")}))
				case "ruby":
					wordTextValue(c, i18n.T("m6d.baseText"), func() string { return d.text }, func(next string) { d.text = next })
					wordTextValue(c, i18n.T("m6d.pinyin"), func() string { return d.value }, func(next string) { d.value = next })
				case "enclose":
					wordTextValue(c, i18n.T("m6d.baseText"), func() string { return d.text }, func(next string) { d.text = next })
					wordSelectValue(c, i18n.T("m6d.enclosureShape"), func() string { return d.choice }, func(next string) { d.choice = next }, wordOptions([]string{"\u25cb", "\u25a1", "\u25b3", "\u25c7"},
						[]string{i18n.T("m6d.circle"), i18n.T("ribbon.toolbar.square"), i18n.T("m6d.triangle"), i18n.T("m6d.diamond")}))
				case "combine":
					wordSelectValue(c, i18n.T("m6d.brackets"), func() string { return d.choice }, func(next string) { d.choice = next }, wordOptions([]string{"none", "round", "square", "angle", "curly"},
						[]string{i18n.T("ribbon.toolbar.none"), i18n.T("m6d.roundBrackets"), i18n.T("m6d.squareBrackets"), i18n.T("m6d.angleBrackets"), i18n.T("m6d.curlyBrackets")}))
				case "grid":
					wordSelectValue(c, i18n.T("m6d.gridStyle"), func() string { return d.choice }, func(next string) { d.choice = next }, wordOptions([]string{"", "linesAndChars", "lines"},
						[]string{i18n.T("ribbon.toolbar.none"), i18n.T("ribbon.toolbar.grid"), i18n.T("m6d.ruled")}))
					if d.choice != "" {
						wordTextValue(c, i18n.T("m6d.rowsPerPage"), func() string { return d.rows }, func(next string) { d.rows = next })
						if d.choice == "linesAndChars" {
							wordTextValue(c, i18n.T("m6d.charactersPerRow"), func() string { return d.columns }, func(next string) { d.columns = next })
						}
					}
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if err := s.applyWordChinese(v); err != nil {
				widget.Toast(err.Error())
				return false
			}
			s.wordChanged(v)
			return true
		},
	}, &d.open)
}

func (s *Shell) applyWordChinese(v *wordDocument) error {
	d, e := &v.chinese, v.editor
	if d.action == "convert" {
		if err := e.ConvertChinese(d.choice); err != nil {
			return i18n.Error("m6d.invalidTypeValue")
		}
		return nil
	}
	if d.action == "grid" {
		section := e.SectionIndex()
		rows, _ := strconv.Atoi(d.rows)
		cols, _ := strconv.Atoi(d.columns)
		grid, err := docx.NewManuscriptGrid(e.Document.Sections[section], d.choice, rows, cols)
		if err != nil {
			return i18n.Error("m6d.invalidTypeValue")
		}
		e.EditSections(func(sections []docx.Section) []docx.Section {
			sections[section].Grid = grid
			return sections
		})
		return nil
	}
	if strings.TrimSpace(d.text) == "" || strings.ContainsAny(d.text, "\n\r\t") {
		return i18n.Error("m6d.invalidTypeValue")
	}
	run := &docx.Run{Text: d.text, Props: e.CurrentFont()}
	switch d.action {
	case "ruby":
		if strings.TrimSpace(d.value) == "" {
			return i18n.Error("m6d.invalidTypeValue")
		}
		run.Ruby = d.value
	case "enclose":
		if len([]rune(d.text)) > 3 || strings.ContainsAny(d.text, ",()\\") {
			return i18n.Error("m6d.invalidTypeValue")
		}
		run.Enclosure = d.choice
	case "combine":
		if len([]rune(d.text)) < 2 || len([]rune(d.text)) > 12 {
			return i18n.Error("m6d.invalidTypeValue")
		}
		run.Props.Combine, run.Props.CombineBrackets = true, d.choice
	}
	e.InsertInline(run)
	return nil
}
