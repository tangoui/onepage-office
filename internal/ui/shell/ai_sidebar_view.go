package shell

import (
	"math"
	"net/url"
	"onepage-office/internal/ui/widget"
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
)

func (s *Shell) aiSidebarWidth(c *ui.Context, doc *workspace.Doc) float32 {
	if chat := s.aiChats[doc]; chat != nil && chat.open && s.aiEnabled() {
		return min(380, c.Size().W*.46)
	}
	return 0
}

func (s *Shell) drawAISidebar(c *ui.Context, doc *workspace.Doc, width float32) {
	chat := s.aiChats[doc]
	isPDF := doc.Kind == kind.PDF
	p := s.palette()
	ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
	ui.Column(c, func() {
		ui.Row(c, func() {
			if ui.Button(c, i18n.T("ai.assistant")).Text().Disabled(!chat.markdown).Clicked() {
				chat.markdown = false
				widget.Changed(c)
			}
			if doc.Kind == kind.DOC && ui.Button(c, i18n.T("ai.markdownTab")).Text().Disabled(chat.markdown).Clicked() {
				s.openMarkdownSidebar(doc)
				widget.Changed(c)
			}
			ui.Div(c, layout.Grow(1))
			if ui.Button(c, "×").Text().A11yLabel(i18n.T("ai.closeSidebar")).Clicked() {
				chat.open = false
				widget.Changed(c)
			}
		}, layout.H(42), layout.Middle(), layout.Gap(5), layout.PadVH(0, 12))
		ui.Div(c, layout.H(1)).Bg(p.Line)

		if chat.markdown {
			s.drawAI(c, chat.markdownView, width)
			return
		}

		scroll := ui.Scroll(c, func() {
			for i, entry := range chat.entries {
				ui.Key(c, i, func() { s.drawAIResult(c, chat, entry) })
			}
		}, layout.Grow(1), layout.MinH(0), layout.MinW(0), layout.Pad(12), layout.Gap(10))
		if chat.scrollEnd {
			scroll.ScrollTo(0, math.MaxFloat32)
			chat.scrollEnd = false
		}

		if chat.draft != nil {
			s.drawAIDraft(c, chat)
			return
		}
		if chat.active != nil {
			ui.Row(c, func() {
				if ui.Button(c, i18n.T("ai.stop")).Clicked() {
					chat.stop()
				}
			}, layout.Pad(12))
			return
		}
		if len(chat.entries) == 0 && !s.drawAISetup(c) {
			return
		}
		if isPDF {
			s.drawPDFAIActions(c, chat)
			return
		}
		ui.Row(c, func() {
			format := s.aiFor(doc)
			if doc.Kind == kind.XLS {
				s.drawXLSAIActions(c, format)
				return
			}
			if format != nil && format.eligible(ai.Summarize) && ui.Button(c, i18n.T("ai.summarize")).Primary().Clicked() {
				s.beginAI(ai.Summarize, "")
				widget.Changed(c)
			}
		}, layout.Pad(12))
	}, layout.W(width), layout.Shrink(0), layout.MinH(0)).Bg(p.Panel)
}

// drawAISetup reports whether the current settings can send completions.
func (s *Shell) drawAISetup(c *ui.Context) bool {
	provider := aiDefaultProvider(s.st.Settings().AI)
	if _, err := ai.NormalizeEndpoint(provider.Endpoint); err == nil && strings.TrimSpace(provider.Model) != "" {
		return true
	}
	p := s.palette()
	ui.Column(c, func() {
		ui.Text(c, i18n.T("ai.setupGuide")).Size(13).Color(p.Ink2).Layout(layout.MinW(0))
		if ui.Button(c, i18n.T("ai.openSettings")).Primary().Clicked() {
			s.openSettings(aiSettingsTab)
			widget.Changed(c)
		}
	}, layout.Pad(12), layout.Gap(8))
	return false
}

func (s *Shell) drawAIDraft(c *ui.Context, chat *aiConversation) {
	draft := chat.draft
	p := s.palette()
	ui.Div(c, layout.H(1)).Bg(p.Line)

	if !s.drawAISetup(c) {
		return
	}
	needsInstruction := aiNeedsInstruction(draft.operation)
	if !draft.ready && draft.errorKey == "" && (!needsInstruction || draft.input.task.Operation != "") {
		s.prepareAIDraft(chat)
	}
	ocr := draft.input.pdf != nil && draft.input.pdf.ocr.Load()
	if draft.prepareCancel != nil {
		ui.Column(c, func() {
			ui.Row(c, func() {
				label(c, i18n.T("ai.preparing"), 12, p.Ink2)
				if ui.Button(c, i18n.T("ai.stop")).Clicked() {
					chat.discardDraft()
					widget.Changed(c)
				}
			}, layout.Gap(8), layout.Middle())
			if ocr {
				label(c, i18n.T("ai.pdfOCR"), 12, p.Ink2).Layout(layout.MinW(0))
			}
		}, layout.Pad(12), layout.Gap(5))
		return
	}
	ui.Column(c, func() {
		title := aiOperationLabel(draft.operation)
		if draft.input.pdf != nil {
			title = pdfAIOperationLabel(draft.operation)
		}
		label(c, title, 13, p.Ink).Weight(text.Weight(600))
		if needsInstruction && !draft.ready && draft.input.task.Operation == "" {
			key := "ai.instruction"
			if draft.operation == ai.Question {
				key = "ai.pdfQuestion"
			} else if draft.operation == ai.Formula {
				key = "ai.xlsFormulaInstruction"
			}
			bindField(c, &draft.instruction, func(signal *ui.Signal[string]) *ui.TextAreaW {
				// TODO(signals-field)
				return ui.TextArea(c, signal).Rows(3).A11yLabel(i18n.T(key)).
					Placeholder(i18n.T(key)).Layout(layout.MinW(0))
			}).Changed()
			if ui.Button(c, i18n.T("ai.preview")).Disabled(strings.TrimSpace(draft.instruction) == "").Clicked() {
				s.prepareAIDraft(chat)
				widget.Changed(c)
			}
		}
		if draft.ready {
			target, _ := url.Parse(draft.provider.Endpoint)
			ui.Text(c, i18n.T("ai.requestTarget", "endpoint", draft.provider.Endpoint, "model", draft.provider.Model)).Size(12).Color(p.Ink2).
				Layout(layout.MinW(0))
			key := "ai.requestCharacters"
			if draft.plan.RequestCount() > 1 {
				key = "ai.requestSegments"
			}
			label(c, i18n.T(key, "count", i18n.FormatNumber(draft.plan.RequestCount()), "characters", i18n.FormatNumber(draft.plan.Characters())), 12, p.Ink2).
				Layout(layout.MinW(0))
			if draft.input.pdf != nil && draft.plan.Retrieved() {
				ui.Text(c, i18n.T("ai.pdfRetrieved")).Size(12).Color(p.Warn).Layout(layout.MinW(0))
			}
			if ocr {
				label(c, i18n.T("ai.pdfOCR"), 12, p.Ink2).Layout(layout.MinW(0))
			}
			if source := aiPreviewText(draft.input.sample); source != "" {
				ui.Text(c, source).Size(12).Color(p.Ink2).Layout(layout.MinW(0))
			}
			if draft.input.notice != "" {
				ui.Text(c, draft.input.notice).Size(12).Color(p.Warn).Layout(layout.MinW(0))
			}
			if !ai.IsLocal(draft.provider.Endpoint) && !slices.Contains(s.st.Settings().AI.TrustedIDs, draft.provider.ID) {
				ui.Text(c, i18n.T("ai.firstSend", "host", target.Hostname())).Size(12).Color(p.Warn).Layout(layout.MinW(0))
				bindField(c, &draft.trust, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("ai.trustService"), signal)
				}).Changed()
			}
		}
		if draft.errorKey != "" {
			ui.Text(c, i18n.T(draft.errorKey)).Size(12).Color(p.Warn).Layout(layout.MinW(0))
		}
		ui.Row(c, func() {
			if draft.ready && ui.Button(c, i18n.T("ai.send")).Primary().Clicked() {
				s.sendAI(chat)
				widget.Changed(c)
			}
			if ui.Button(c, i18n.T("ai.cancel")).Text().Clicked() {
				chat.discardDraft()
				widget.Changed(c)
			}
		}, layout.Gap(5))
	}, layout.Pad(12), layout.Gap(7), layout.MinW(0), layout.Shrink(0))
}

func (s *Shell) drawAIResult(c *ui.Context, chat *aiConversation, entry *aiResult) {
	p := s.palette()
	ui.Column(c, func() {
		title := aiOperationLabel(entry.operation)
		if entry.input.pdf != nil {
			title = pdfAIOperationLabel(entry.operation)
		}
		label(c, title, 13, p.Ink).Weight(text.Weight(600))
		if chat.active == entry {
			status := i18n.T("ai.generating")
			if entry.operation == ai.Formula && entry.current == 2 {
				status = i18n.T("ai.xlsFormulaRetrying")
			}
			if entry.total > 1 && entry.current > 0 {
				status = i18n.T("ai.segmentProgress", "current", i18n.FormatNumber(entry.current), "total", i18n.FormatNumber(entry.total))
			}
			label(c, status, 12, p.Ink3)
		}
		output := entry.output.String()
		if output != "" {
			if entry.input.pdf != nil && entry.operation == ai.Question {
				entry.input.pdf.drawAnswer(c, output, entry.pages)
			} else {
				ui.Text(c, output).Size(13).Color(p.Ink).Layout(layout.MinW(0))
			}
		}
		if entry.complete && entry.operation == ai.Formula {
			s.drawXLSAIPreview(c, entry)
		}
		if entry.input.notice != "" {
			ui.Text(c, entry.input.notice).Size(12).Color(p.Warn).Layout(layout.MinW(0))
		}
		if entry.errorKey != "" {
			ui.Text(c, i18n.T(entry.errorKey)).Size(12).Color(p.Warn).Layout(layout.MinW(0))
		}
		if entry.written {
			label(c, i18n.T("ai.written"), 12, p.Ink2)
		}
		if chat.active != entry {
			ui.Row(c, func() {
				write := entry.input.write
				valid := entry.complete && !entry.written && write.valid != nil && write.valid()
				action := func(key string, fn func(string) bool) {
					if ui.Button(c, i18n.T(key)).Text().Small().Disabled(!valid || fn == nil).Clicked() {
						entry.written = fn(output)
						widget.Changed(c)
					}
				}
				if entry.input.pdf == nil {
					if !isWorkbookAIOperation(entry.operation) {
						action("ai.replace", write.replace)
					}
					insert := write.insertLabel
					if insert == "" {
						insert = "ai.insert"
					}
					if write.insert != nil || !isWorkbookAIOperation(entry.operation) {
						action(insert, write.insert)
					}
				}
				if ui.Button(c, i18n.T("ai.copy")).Text().Small().Disabled(output == "").Clicked() {
					c.Window().WriteClipboard(output)
				}
				if entry.input.pdf != nil && s.docSave.pick != nil && s.pdf.post != nil &&
					ui.Button(c, i18n.T("ai.pdfExport")).Text().Small().Disabled(!entry.complete).Clicked() {
					s.exportPDFAI(entry, output)
				}
				if ui.Button(c, i18n.T("ai.retry")).Text().Small().Disabled(chat.active != nil).Clicked() {
					s.retryAI(chat, entry)
					widget.Changed(c)
				}
			}, layout.Gap(2))
		}
	}, layout.Pad(8), layout.MinW(0), layout.Gap(5)).Bg(p.Panel2).Radius(6)
}
