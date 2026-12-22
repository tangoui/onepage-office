package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

type wordPageExtras struct {
	action        string
	count, gap    string
	start, mode   string
	value         string
	open          bool
	applyAllState *ui.Signal[bool]
}

func (d *wordPageExtras) applyAllSignal() *ui.Signal[bool] {
	return formSignal(&d.applyAllState)
}

func (s *Shell) openWordPageExtras(v *wordDocument, action string) {
	section := v.editor.Document.Sections[v.editor.SectionIndex()]
	state := wordPageExtras{action: action, open: true}
	switch action {
	case "columns":
		state.count = strconv.Itoa(max(1, section.Cols))
		state.gap = wordCentimeters(section.ColumnGapTwips)
	case "direction":
		state.value = section.TextDirection
		if state.value == "" {
			state.value = "lrTb"
		}
	case "lines":
		n := section.LineNumbering
		state.count, state.start = strconv.Itoa(max(1, n.CountBy)), strconv.Itoa(max(1, n.Start))
		state.gap, state.mode = wordCentimeters(n.DistanceTwips), n.Restart
		if state.mode == "" {
			state.mode = "newPage"
		}
	case "color":
		state.value = v.editor.Document.PageBackground
	}
	v.pageExtras = state
}

func (s *Shell) drawWordPageExtras(c *ui.Context, v *wordDocument) {
	p := &v.pageExtras
	if p.action == "" {
		return
	}
	title := i18n.T(map[string]string{"columns": "doc.dropdown.moreColumns", "direction": "doc.dropdown.directionOptions",
		"lines": "doc.dropdown.lineOptions", "color": "doc.dropdown.moreBackgroundColors"}[p.action])
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 435, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch p.action {
				case "columns":
					wordTextValue(c, i18n.T("word.insert.numberOfColumns"), func() string { return p.count }, func(next string) { p.count = next })
					wordTextValue(c, i18n.T("doc.dropdown.gapCM"), func() string { return p.gap }, func(next string) { p.gap = next })
				case "direction":
					wordSelectValue(c, i18n.T("doc.parity.textDirection"), func() string { return p.value }, func(next string) { p.value = next },
						wordOptions([]string{"lrTb", "tbRl", "btLr"},
							[]string{i18n.T("doc.parity.directionHorizontal"), i18n.T("doc.parity.directionVertical"),
								i18n.T("doc.parity.directionCounterclockwise")}))
					ui.Checkbox(c, i18n.T("doc.dropdown.applyAllSections"), p.applyAllSignal()).Changed()
				case "lines":
					wordTextValue(c, i18n.T("doc.dropdown.startNumber"), func() string { return p.start }, func(next string) { p.start = next })
					wordTextValue(c, i18n.T("doc.dropdown.numberInterval"), func() string { return p.count }, func(next string) { p.count = next })
					wordTextValue(c, i18n.T("doc.dropdown.gapCM"), func() string { return p.gap }, func(next string) { p.gap = next })
					wordSelectValue(c, i18n.T("doc.parity.lineNumbers"), func() string { return p.mode }, func(next string) { p.mode = next },
						wordOptions([]string{"continuous", "newPage", "newSection"}, []string{
							i18n.T("doc.parity.linesContinuous"), i18n.T("doc.parity.linesPerPage"), i18n.T("doc.parity.linesPerSection"),
						}))
				case "color":
					wordTextValue(c, i18n.T("word.appearance.color"), func() string { return p.value }, func(next string) { p.value = next })
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if !s.applyWordPageExtras(v) {
				widget.Toast(i18n.T("m6d.invalidTypeValue"))
				return false
			}
			return true
		}}, &p.open)
	if !p.open {
		p.action = ""
	}
}

func (s *Shell) applyWordPageExtras(v *wordDocument) bool {
	p, e := v.pageExtras, v.editor
	count, countErr := strconv.Atoi(strings.TrimSpace(p.count))
	start, startErr := strconv.Atoi(strings.TrimSpace(p.start))
	gap, gapErr := strconv.ParseFloat(strings.TrimSpace(p.gap), 64)
	switch p.action {
	case "columns":
		if countErr != nil || count < 1 || count > 45 || gapErr != nil || !(gap >= 0 && gap <= 30) {
			return false
		}
		s.changeWordPage(v, func(section *docx.Section) { section.Cols, section.ColumnGapTwips = count, wordTwips(p.gap) })
	case "lines":
		if startErr != nil || start < 1 || start > 32767 || countErr != nil || count < 1 || count > 32767 ||
			gapErr != nil || !(gap >= 0 && gap <= 30) {
			return false
		}
		s.changeWordPage(v, func(section *docx.Section) {
			section.LineNumbering = docx.LineNumbering{CountBy: count, Start: start, DistanceTwips: wordTwips(p.gap), Restart: p.mode}
		})
	case "direction":
		e.EditSections(func(sections []docx.Section) []docx.Section {
			for i := range sections {
				if p.applyAllSignal().Peek() || i == e.SectionIndex() {
					sections[i].TextDirection = p.value
				}
			}
			return sections
		})
		s.wordChanged(v)
	case "color":
		value := strings.TrimPrefix(strings.TrimSpace(p.value), "#")
		if _, err := strconv.ParseUint(value, 16, 24); len(value) != 6 || err != nil {
			return false
		}
		e.SetPageBackground(strings.ToUpper(value))
		s.wordChanged(v)
	}
	return true
}
