package shell

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/convert/markdown"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/widget"
)

type wordAI struct {
	shell *Shell
	doc   *workspace.Doc
	view  *wordDocument
}

func (w wordAI) eligible(op ai.Operation) bool {
	if op == ai.Summarize {
		return true
	}
	e := w.view.editor
	if e.Document.Settings.ReadOnly {
		return false
	}
	return op == ai.Continue || op == ai.Custom || !e.Selection.Empty()
}

func (w wordAI) capture(op ai.Operation, arg string) (aiInput, error) {
	e := w.view.editor
	selection := e.Selection
	_, end := selection.Ordered()
	atCaret := docview.Selection{Anchor: e.Selection.Focus, Focus: e.Selection.Focus}
	end = e.EndOfParagraph(end)
	after := docview.Selection{Anchor: end, Focus: end}
	revision := e.Revision()
	input := aiInput{task: ai.Task{Operation: op, Instruction: arg}}
	input.write.valid = func() bool {
		return w.shell.ws.Active() == w.doc && w.shell.activeDocument() == w.view && w.view.editor == e && e.CanWriteTextAt(revision)
	}
	apply := func(target docview.Selection, prefix, suffix string) func(string) bool {
		return func(text string) bool {
			if !input.write.valid() || !e.ApplyTextAt(revision, target, prefix+text+suffix) {
				return false
			}
			w.shell.wordChanged(w.view)
			return true
		}
	}

	switch op {
	case ai.Continue:
		source := e.TextBefore(e.Selection.Focus, 2000)
		input.sections = []ai.Section{{Text: source}}
		input.write.insert = apply(atCaret, "", "")
	case ai.Custom:
		insert := after
		prefix := "\n"
		if selection.Empty() {
			selection = e.BodyRange()
			insert, prefix = atCaret, ""
		}
		input.sections = []ai.Section{{Text: e.TextInRange(selection)}}
		input.write.replace, input.write.insert = apply(selection, "", ""), apply(insert, prefix, "")
	case ai.Summarize:
		convert := markdown.SnapshotWordSections(e.Document, markdown.Options{OmitImages: true})
		input.load = func(ctx context.Context) ([]ai.Section, error) {
			sections, err := convert(ctx)
			if err != nil {
				return nil, err
			}
			result := make([]ai.Section, len(sections))
			for i, section := range sections {
				result[i] = ai.Section{Text: section}
			}
			return result, nil
		}
		input.write.insert = func(text string) bool {
			if !input.write.valid() || !e.InsertTextAtStart(revision, text) {
				return false
			}
			w.shell.wordChanged(w.view)
			return true
		}
		input.write.insertLabel = "ai.insertStart"
	default:
		input.sections = []ai.Section{{Text: e.SelectedText()}}
		input.write.replace = apply(selection, "", "")
		if op == ai.Translate {
			input.write.insert = apply(after, "\n", "")
		} else {
			input.task.Context = e.SelectionContext()
		}
	}
	if len(input.sections) > 0 {
		input.sample = input.sections[0].Text
	}
	return input, nil
}

var wordAIOperations = []ai.Operation{
	ai.Rewrite, ai.Polish, ai.Shorten, ai.Expand, ai.Translate, ai.Continue, ai.Custom, ai.Summarize,
}

var aiTargetLanguages = []struct{ key, name string }{
	{"chineseSimplified", "Simplified Chinese"},
	{"chineseTraditional", "Traditional Chinese"},
	{"english", "English"},
	{"japanese", "Japanese"},
	{"korean", "Korean"},
	{"french", "French"},
	{"german", "German"},
	{"spanish", "Spanish"},
}

func aiOperationLabel(op ai.Operation) string {
	if op == ai.Continue {
		return i18n.T("ai.continueWriting")
	}
	return i18n.T("ai." + string(op))
}

func (s *Shell) wordAIMenu(operations []ai.Operation) []widget.MenuItem {
	format := s.aiFor(s.ws.Active())
	if format == nil {
		return nil
	}
	items := make([]widget.MenuItem, 0, len(operations))
	for _, op := range operations {
		item := widget.MenuItem{Label: aiOperationLabel(op), Disabled: !format.eligible(op), Run: func() { s.beginAI(op, "") }}
		if op == ai.Translate {
			item.Run = nil
			item.Sub = func() []widget.MenuItem {
				var languages []widget.MenuItem
				for _, language := range aiTargetLanguages {
					languages = append(languages, widget.MenuItem{Label: i18n.T("ai.language." + language.key),
						Run: func() { s.beginAI(ai.Translate, language.name) }})
				}
				return languages
			}
		}
		items = append(items, item)
	}
	return items
}

func (s *Shell) drawWordAISelection(c *ui.Context, view *wordDocument, bounds, caret geom.Rect) {
	if !s.aiEnabled() || view.dragging || view.editor.Document.Settings.ReadOnly ||
		view.editor.Selection.Empty() || !bounds.Contains(geom.Pt(caret.X, caret.Y)) ||
		widget.ModalOpen(c) || widget.MenuOpen(c) || s.ws.Active().PartialContent {
		return
	}
	var clicked bool
	var anchor geom.Rect
	ui.Overlay(c, ui.OverlayOptions{AnchorRect: caret, Place: ui.TopStart, Offset: 6}, func() {
		button := ui.Button(c, i18n.T("ai.tab")).A11yLabel(i18n.T("ai.selectionMenu"))
		clicked = button.Clicked()
		anchor, _ = c.RectOf(button.ID())
	}, layout.Pad(2))
	if clicked {
		widget.OpenMenu(c, i18n.T("ai.selectionMenu"), s.wordAIMenu(wordAIOperations[:7]), geom.Pt(anchor.X, anchor.Bottom()))
	}
}

func (s *Shell) openWordAIContext(c *ui.Context, at geom.Point) {
	items := s.wordAIMenu(wordAIOperations[:7])
	if len(items) != 0 {
		widget.OpenMenu(c, i18n.T("ai.contextMenu"), []widget.MenuItem{
			{Label: i18n.T("ai.tab"), Icon: "ai", Sub: func() []widget.MenuItem { return items }},
		}, at)
	}
}

func aiPreviewText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for i, end := 0, 0; end < len(s); i++ {
		if i == 160 {
			return s[:end] + "…"
		}
		_, size := utf8.DecodeRuneInString(s[end:])
		end += size
	}
	return s
}
