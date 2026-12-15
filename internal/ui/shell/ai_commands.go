package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

func isAICommand(id string) bool { return id == "ai" || strings.HasPrefix(id, "ai:") }

func (s *Shell) registerAICommands(add func(command.Command)) {
	open := func(string) { s.beginAI("", "") }
	for _, id := range []string{"ai:assistant", "ai:more"} {
		add(command.Command{ID: id, Label: i18n.T("ai.assistant"), Keywords: id,
			Enabled: func() bool { return s.aiFor(s.ws.Active()) != nil }, Run: open})
	}
	add(command.Command{ID: "ai:markdown", Label: i18n.T("ribbon.toolbar.markdownForAi"), Keywords: "ai:markdown",
		Enabled: s.aiEnabled, Run: func(string) { s.openAI() }})
	for _, op := range wordAIOperations {
		id := "ai:" + string(op)
		enabled := func() bool {
			format := s.aiFor(s.ws.Active())
			return format != nil && format.eligible(op)
		}
		if op == ai.Translate {
			for _, language := range aiTargetLanguages {
				target := id + ":" + language.key
				add(command.Command{ID: target, Label: i18n.T("ai.translateTo", "language", i18n.T("ai.language."+language.key)),
					Keywords: target, Enabled: enabled, Run: func(string) { s.beginAI(op, language.name) }})
			}
			continue
		}
		add(command.Command{ID: id, Label: aiOperationLabel(op), Keywords: id,
			Enabled: enabled, Run: func(string) { s.beginAI(op, "") }})
	}
	add(command.Command{ID: "ai:question", Label: aiOperationLabel(ai.Question), Keywords: "ai:question",
		Enabled: func() bool {
			format := s.aiFor(s.ws.Active())
			return format != nil && format.eligible(ai.Question)
		},
		Run: func(string) { s.beginAI(ai.Question, "") }})
	s.registerXLSAICommands(add)
	add(command.Command{ID: "ai", Label: i18n.T("ribbon.toolbar.markdownForAi"), Keywords: "Markdown ai:markdown",
		Enabled: s.aiEnabled, Run: func(string) { s.openAI() }})
}

func (s *Shell) aiRibbon(doc *workspace.Doc) []ribbon.Item {
	if doc.RibbonTab != "ribbon.tab.home" || s.aiFor(doc) == nil {
		return nil
	}
	more := ribbon.B(i18n.T("ai.tab"), "ai", "ai:more")
	more.Dropdown = true
	if doc.Kind == kind.PDF {
		return []ribbon.Item{ribbon.Sep(),
			ribbon.B(pdfAIOperationLabel(ai.Summarize), "ai", "ai:summarize"),
			ribbon.B(aiOperationLabel(ai.Question), "ai", "ai:question"), more}
	}
	if doc.Kind == kind.XLS {
		return []ribbon.Item{ribbon.Sep(), workbookAIRibbonButton(ai.Formula), workbookAIRibbonButton(ai.AnalyzeRange), more}
	}
	return []ribbon.Item{ribbon.Sep(),
		ribbon.B(aiOperationLabel(ai.Polish), "ai", "ai:polish"),
		ribbon.B(aiOperationLabel(ai.Summarize), "ai", "ai:summarize"), more}
}

func (s *Shell) openAIOverflow(c *ui.Context, bounds geom.Rect) {
	items := []widget.MenuItem{{Label: i18n.T("ai.assistant"), Icon: "ai", Run: func() { s.beginAI("", "") }}}
	switch s.ws.Active().Kind {
	case kind.XLS:
		items = append(items, s.workbookAIMenu(ai.ExplainFormula)...)
	case kind.PDF:
		items = append(items, s.wordAIMenu([]ai.Operation{ai.Translate})...)
	default:
		items = append(items, s.wordAIMenu(wordAIOperations)...)
	}
	widget.OpenMenu(c, i18n.T("ai.tab"), items, geom.Pt(bounds.X, bounds.Bottom()))
}

func filterAIRibbon(items []ribbon.Item) []ribbon.Item {
	result := make([]ribbon.Item, 0, len(items))
	for _, item := range items {
		if isAICommand(item.Action) || item.Icon == "xls-ai-analysis" {
			continue
		}
		if len(item.Children) != 0 {
			item.Children = filterAIRibbon(item.Children)
			if len(item.Children) == 0 {
				continue
			}
		}
		result = append(result, item)
	}
	return result
}
