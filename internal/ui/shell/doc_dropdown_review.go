package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/speech"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordExtraReviewMenu(c *ui.Context, action string) []widget.MenuItem {
	v := s.activeDocument()
	var items []widget.MenuItem
	command := func(label, action string) {
		items = append(items, widget.MenuItem{Label: i18n.T(label), Run: func() { s.run(c, action) }})
	}
	switch action {
	case "d:document-view":
		items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.navigationPane"), Sub: func() []widget.MenuItem {
			return s.wordNavigationMenu(c)
		}})
		command("ribbon.toolbar.ruler", "flag:ruler")
		command("ribbon.toolbar.gridlines", "flag:docGrid")
		command("doc.parity.tableGridlines", "d:table-guides")
		command("doc.parity.taskPane", "d:task-pane")
		items = append(items, widget.MenuItem{Separator: true})
		items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.onePage"), Run: func() {
			s.run(c, "d:one-page")
		}})
		items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.twoPages"), Run: func() {
			if !v.wordViewFlags.twoPages {
				s.run(c, "d:two-pages")
			}
		}})
	case "d:compare":
		command("ribbon.toolbar.compare", "d:compare")
		sources := &v.review.sources
		items = append(items, widget.MenuItem{
			Label: i18n.T("doc.dropdown.compareSources"), Disabled: sources.original == nil,
			Sub: func() []widget.MenuItem {
				var modes []widget.MenuItem
				for mode, key := range []string{"compareHide", "compareOriginal", "compareRevised", "compareShowBoth"} {
					modes = append(modes, widget.MenuItem{Label: i18n.T("doc.dropdown." + key), Checked: sources.mode == mode,
						Run: func() { sources.mode = mode; widget.Changed(c) }})
				}
				return modes
			},
		})
		items = append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.compareOther"), Disabled: s.opener == nil, Run: func() { s.run(c, "d:side-by-side") }})
	case "d:comment":
		command("ribbon.toolbar.newComment2", "d:comment")
	case "d:spell":
		command("ribbon.toolbar.spelling", "d:spell")
		items = append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.proofingLanguage"),
			Disabled: v.editor.Document.Settings.ReadOnly, Run: func() {
				lang := v.editor.CurrentFont().Language
				if lang == "" {
					lang = "en-US"
				}
				{
					var nextProofingOpen bool
					var nextProofingLanguage string
					nextProofingOpen, nextProofingLanguage = true, lang
					v.review.proofingOpen = nextProofingOpen
					v.review.proofingLanguageSignal().Set(nextProofingLanguage)
				}
				widget.Changed(c)
			}})
	case "d:translate":
		command("doc.dropdown.translateDocument", "d:translate")
	case "d:readAloud":
		for _, entry := range []struct {
			label     string
			selection bool
		}{
			{"doc.dropdown.speakDocument", false},
			{"doc.dropdown.speakSelection", true},
		} {
			items = append(items, widget.MenuItem{Label: i18n.T(entry.label),
				Disabled: entry.selection && v.editor.Selection.Empty(), Run: func() {
					selected := docview.Selection{}
					if entry.selection {
						selected = v.editor.Selection
					}
					v.speech.open = true
					v.speech.startSentences(v.editor.SpeechSentencesFor(selected), speech.SystemVoice)
					widget.Changed(c)
				}})
		}
		items = append(items, widget.MenuItem{Separator: true})
		items = append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.speechToolbar"), Checked: v.speech.open, Run: func() {
			if v.speech.open {
				v.speech.stop()
			}
			v.speech.open = !v.speech.open
			widget.Changed(c)
		}})
	}
	return items
}

func (s *Shell) drawWordRevisionAuthor(c *ui.Context, v *wordDocument) {
	r := &v.review
	if !r.authorOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.dropdown.changeAuthor"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("shell.properties.author"), func() string { return r.authorName }, func(next string) { r.authorName = next })
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			v.editor.Document.SetRevisionAuthor(strings.TrimSpace(r.authorName))
			return true
		},
	}, &r.authorOpen)
}
