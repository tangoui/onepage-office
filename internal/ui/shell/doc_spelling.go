package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/widget"
)

type wordSpelling struct {
	open        bool
	index       int
	replacement string
	issues      []docview.SpellingIssue
}

func (s *Shell) openWordSpelling(v *wordDocument) {
	v.review.spelling = wordSpelling{open: true, issues: v.editor.SpellingIssues()}
	if issues := v.review.spelling.issues; len(issues) > 0 {
		s.revealWordSelection(v, issues[0].Range)
	}
}

func (s *Shell) drawWordSpelling(c *ui.Context, v *wordDocument) {
	check := &v.review.spelling
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.spelling"), Width: 440, Centered: true, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if check.index >= len(check.issues) {
					label(c, i18n.T("word.spelling.noMoreSpellingIssuesFound"), 13, s.palette().Ink2)
					return
				}
				item := check.issues[check.index]
				label(c, item.Word, 15, s.palette().Err)
				wordTextValue(c, i18n.T("word.spelling.replaceWith"), func() string { return check.replacement }, func(next string) { check.replacement = next })
				ui.Row(c, func() {
					if ui.Button(c, i18n.T("word.spelling.ignore")).Clicked() {
						check.index++
						check.replacement = ""
						if check.index < len(check.issues) {
							s.revealWordSelection(v, check.issues[check.index].Range)
						}
					}
					if ui.Button(c, i18n.T("word.spelling.change")).Disabled(v.editor.Document.Settings.ReadOnly).Clicked() && strings.TrimSpace(check.replacement) != "" {
						v.editor.ReplaceMatch(item.Range, strings.TrimSpace(check.replacement))
						s.wordChanged(v)
						s.openWordSpelling(v)
					}
				}, layout.Gap(8))
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &check.open)
}

func (s *Shell) drawWordProofingLanguage(c *ui.Context, v *wordDocument) {
	r := &v.review
	if !r.proofingOpen {
		return
	}
	title := i18n.T("doc.dropdown.proofingLanguage")
	options := wordOptions([]string{"en-US", "zh-CN", "zh-TW", "ja-JP", "ko-KR"}, []string{
		i18n.T("doc.dropdown.proofingEnglish"), i18n.T("doc.dropdown.proofingChinese"),
		i18n.T("doc.dropdown.proofingTraditional"), i18n.T("doc.dropdown.proofingJapanese"), i18n.T("doc.dropdown.proofingKorean"),
	})
	found := false
	for _, option := range options {
		found = found || option.Value == r.proofingLanguageSignal().Peek()
	}
	if !found {
		options = append(options, ui.Option{Value: r.proofingLanguageSignal().Peek(), Label: r.proofingLanguageSignal().Peek()})
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 435, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.RadioGroup(c, r.proofingLanguageSignal(), options).Vertical().Changed()
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			v.editor.FormatText(func(props *docx.RunProps) { props.Language = r.proofingLanguageSignal().Peek() })
			s.wordChanged(v)
			return true
		},
	}, &r.proofingOpen)
}
