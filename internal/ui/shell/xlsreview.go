package shell

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/speech"
	"onepage-office/internal/ui/widget"
)

type xlsReviewState struct {
	languageOpen, skipProofing bool
	toolbar                    bool
	speech                     *xlsReadingRun
	enterSpeechState           *ui.Signal[bool]
	skipDraftState             *ui.Signal[bool]
}

func (d *xlsReviewState) skipDraftSignal() *ui.Signal[bool] {
	return formSignal(&d.skipDraftState)
}

func (d *xlsReviewState) enterSpeechSignal() *ui.Signal[bool] {
	return formSignal(&d.enterSpeechState)
}

type xlsReadingRun struct {
	cancel context.CancelFunc
	paused atomic.Bool
	done   *ui.Signal[*error]
}

type xlsSpeechScope uint8

const (
	xlsSpeechBook xlsSpeechScope = iota
	xlsSpeechSelection
	xlsSpeechCell
)

func (s *Shell) xlsReviewDropdown(c *ui.Context, x *xlsDocument, title string) []widget.MenuItem {
	d := &x.review
	entry := func(key, icon string, run func()) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon, Run: run}
	}
	switch title {
	case i18n.T("ribbon.toolbar.spelling"):
		return []widget.MenuItem{
			entry("ribbon.toolbar.spelling", "check", func() { s.run(c, "x:spell") }),
			entry("sheet.dropdown.proofingLanguage", "gear", func() {
				{
					var nextLanguageOpen bool
					var nextSkipDraft bool
					nextLanguageOpen, nextSkipDraft = true, d.skipProofing
					d.languageOpen = nextLanguageOpen
					d.skipDraftSignal().Set(nextSkipDraft)
				}
			}),
		}
	case i18n.T("m6d.readAloud"):
		enter := entry("sheet.dropdown.enterSpeech", "", func() {
			d.enterSpeechSignal().Set(!d.enterSpeechSignal().Peek())
			d.toolbar = true
			if d.enterSpeechSignal().Peek() {
				c.SetFocus(x.gridID)
			}
		})
		enter.Checked = d.enterSpeechSignal().Peek()
		toolbar := entry("sheet.dropdown.showSpeech", "", func() { d.toolbar = true })
		toolbar.Checked = d.toolbar
		return []widget.MenuItem{
			entry("sheet.dropdown.fullSpeech", "speaker", func() { x.startXLSSpeech(xlsSpeechBook, speech.SystemVoice) }),
			entry("sheet.dropdown.selectionSpeech", "speaker", func() { x.startXLSSpeech(xlsSpeechSelection, speech.SystemVoice) }),
			{Separator: true}, enter, toolbar,
		}
	case i18n.T("sheet.dropdown.resetNote"):
		ws, view := x.current()
		at := view.Active()
		reset := func(key string, target *sheet.Ref, disabled bool) widget.MenuItem {
			item := entry(key, "rotate", func() {
				xlsToast(x.mutate(sheet.ResetNoteLayout{Sheet: ws.Name(), At: target}))
			})
			item.Disabled = disabled
			return item
		}
		notes := x.book.SheetNotes(ws.Name())
		return []widget.MenuItem{
			reset("sheet.dropdown.resetNote", &at, notes[at] == ""),
			reset("sheet.dropdown.resetAllNotes", nil, len(notes) == 0),
		}
	case i18n.T("sheet.dropdown.showNotes"):
		ws, view := x.current()
		at := view.Active()
		notes := x.book.SheetNotes(ws.Name())
		current := entry("sheet.dropdown.showActiveNote", "comment", func() {
			if view.showNotes {
				view.showNotes = false
				view.visibleNotes = make(map[sheet.Ref]bool, len(notes)-1)
				for ref := range notes {
					if ref != at {
						view.visibleNotes[ref] = true
					}
				}
			} else if view.visibleNotes[at] {
				delete(view.visibleNotes, at)
			} else {
				if view.visibleNotes == nil {
					view.visibleNotes = make(map[sheet.Ref]bool)
				}
				view.visibleNotes[at] = true
			}
		})
		current.Disabled = notes[at] == ""
		current.Checked = !current.Disabled && (view.showNotes || view.visibleNotes[at])
		all := entry("sheet.parity.showAllNotes", "xls-show-comments", func() {
			view.showNotes = !view.showNotes
			clear(view.visibleNotes)
		})
		all.Disabled = len(notes) == 0
		all.Checked = view.showNotes
		return []widget.MenuItem{current, all}
	}
	return nil
}

func (s *Shell) drawXLSProofingLanguage(c *ui.Context, x *xlsDocument) {
	d := &x.review
	if !d.languageOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("sheet.dropdown.proofingLanguage"), Width: 340, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, i18n.T("sheet.dropdown.englishProofing"), 13, s.palette().Ink)
				ui.Checkbox(c, i18n.T("sheet.dropdown.skipProofing"), d.skipDraftSignal()).Changed()
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool { d.skipProofing = d.skipDraftSignal().Peek(); return true },
	}, &d.languageOpen)
}

func (x *xlsDocument) xlsSpeechSentences(scope xlsSpeechScope) []speech.Sentence {
	ws, view := x.current()
	var sentences []speech.Sentence
	appendCell := func(cell sheet.Cell) {
		style := x.book.Style(cell.StyleID)
		if text := strings.TrimSpace(xlsDisplay(cell.Value, style.NumFmt)); text != "" {
			sentences = append(sentences, speech.Sentence{Text: text})
		}
	}
	if scope == xlsSpeechCell {
		at := view.Active()
		appendCell(ws.Cell(at.Row, at.Col))
		return sentences
	}
	if scope == xlsSpeechSelection {
		seen := make(map[sheet.Ref]bool)
		for _, rng := range view.Ranges() {
			ws.Iter(rng, func(row, col int, cell sheet.Cell) bool {
				at := sheet.Ref{Row: row, Col: col}
				if !seen[at] {
					appendCell(cell)
					seen[at] = true
				}
				return true
			})
		}
		return sentences
	}
	for _, worksheet := range x.book.Sheets() {
		if !x.book.SheetVisible(worksheet.Name()) {
			continue
		}
		worksheet.Iter(workbookCells, func(_, _ int, cell sheet.Cell) bool {
			appendCell(cell)
			return true
		})
	}
	return sentences
}

func (x *xlsDocument) startXLSSpeech(scope xlsSpeechScope, synth speech.Synthesizer) {
	text := x.xlsSpeechSentences(scope)
	if len(text) == 0 {
		widget.Toast(i18n.T("m6d.noSpeechText"))
		return
	}
	d := &x.review
	d.stopSpeech()
	d.toolbar = true
	ctx, cancel := context.WithCancel(context.Background())
	run := &xlsReadingRun{cancel: cancel, done: ui.NewSignal[*error](nil)}
	d.speech = run
	go func() {
		err := speech.Read(ctx, text, synth, func() speech.Controls {
			return speech.Controls{Rate: 1, Paused: run.paused.Load()}
		}, func(int) {})
		run.done.Set(&err)
	}()
}

func (d *xlsReviewState) stopSpeech() {
	if d.speech != nil {
		d.speech.cancel()
		d.speech = nil
	}
}

func (s *Shell) drawXLSSpeech(c *ui.Context, x *xlsDocument) {
	d := &x.review
	if !d.toolbar {
		return
	}
	if d.speech != nil {
		if result := d.speech.done.Get(c); result != nil {
			err := *result
			d.stopSpeech()
			if err != nil {
				widget.Toast(i18n.T("m6d.speechUnavailable"))
			}
		}
	}
	ui.Row(c, func() {
		label(c, i18n.T("m6d.readAloud"), 13, s.palette().Ink2)
		if d.speech == nil {
			if ui.Button(c, i18n.T("m6d.speechPlay")).Clicked() {
				x.startXLSSpeech(xlsSpeechSelection, speech.SystemVoice)
			}
		} else {
			key := "m6d.speechPause"
			if d.speech.paused.Load() {
				key = "m6d.speechResume"
			}
			if ui.Button(c, i18n.T(key)).Clicked() {
				d.speech.paused.Store(!d.speech.paused.Load())
			}
			if ui.Button(c, i18n.T("m6d.speechStop")).Clicked() {
				d.stopSpeech()
			}
		}
		ui.Checkbox(c, i18n.T("sheet.dropdown.enterSpeech"), d.enterSpeechSignal()).Changed()
		ui.Div(c, layout.Grow(1))
		if ui.Button(c, i18n.T("m6d.speechClose")).Clicked() {
			d.stopSpeech()
			d.toolbar = false
			d.enterSpeechSignal().Set(false)
		}
	}, layout.H(42), layout.PadVH(0, 12), layout.Gap(8), layout.Middle(), layout.Shrink(0)).Bg(s.palette().Panel2)
}
