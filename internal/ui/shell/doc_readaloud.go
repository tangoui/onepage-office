package shell

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/speech"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

type wordSpeechState struct {
	open      bool
	run       *wordSpeechRun
	highlight docview.Selection
	rateState *ui.Signal[string]
}

func (d *wordSpeechState) rateSignal() *ui.Signal[string] {
	return formSignal(&d.rateState)
}

type wordSpeechRun struct {
	cancel    context.CancelFunc
	rate      atomic.Int32
	paused    atomic.Bool
	current   *ui.Signal[int]
	done      *ui.Signal[*error]
	sentences []docview.SpeechSentence
	shown     int
}

func (s *Shell) registerWordSpeech(add func(command.Command)) {
	add(command.Command{ID: "d:readAloud", Label: i18n.T("m6d.readAloud"), Enabled: s.wordReady,
		Run: func(string) {
			v := s.activeDocument()
			v.speech.open = true
			if v.speech.rateSignal().Peek() == "" {
				v.speech.rateSignal().Set("100")
			}
		}})
}

func wordSpeechTabs(tabs []ribbon.Tab) []ribbon.Tab {
	for i := range tabs {
		if tabs[i].Name == "ribbon.tab.review" {
			tabs = slices.Clone(tabs)
			tabs[i].Items = append(slices.Clone(tabs[i].Items), ribbon.Sep(),
				ribbon.B(i18n.T("m6d.readAloud"), "speaker", "d:readAloud", ribbon.Item{Dropdown: true}),
				ribbon.B(i18n.T("m6d.translation"), "conv", "d:translate", ribbon.Item{Dropdown: true}))
			break
		}
	}
	return tabs
}

func (s *Shell) drawWordSpeech(c *ui.Context, v *wordDocument) {
	d := &v.speech
	if !d.open {
		return
	}
	d.reviewProgress(c, v)
	p := s.palette()
	ui.Row(c, func() {
		label(c, i18n.T("m6d.readAloud"), 13, p.Ink2)
		if d.run == nil {
			if ui.Button(c, i18n.T("m6d.speechPlay")).Clicked() {
				d.start(v.editor, speech.SystemVoice)
				widget.Changed(c)
			}
		} else {
			next := i18n.T("m6d.speechPause")
			if d.run.paused.Load() {
				next = i18n.T("m6d.speechResume")
			}
			if ui.Button(c, next).Clicked() {
				d.run.paused.Store(!d.run.paused.Load())
				widget.Changed(c)
			}
			if ui.Button(c, i18n.T("m6d.speechStop")).Clicked() {
				d.stop()
				widget.Changed(c)
			}
		}
		title := i18n.T("m6d.speechRate")
		label(c, title, 13, p.Ink2)
		if ui.Select(c, d.rateSignal(), []ui.Option{
			{Value: "50", Label: "0.5×"}, {Value: "75", Label: "0.75×"}, {Value: "100", Label: "1×"},
			{Value: "125", Label: "1.25×"}, {Value: "150", Label: "1.5×"}, {Value: "200", Label: "2×"},
		}).A11yLabel(title).Layout(layout.W(92)).Changed() && d.run != nil {
			d.run.rate.Store(speechRate(d.rateSignal().Peek()))
		}
		ui.Div(c, layout.Grow(1))
		if ui.Button(c, i18n.T("m6d.speechClose")).Clicked() {
			d.stop()
			d.open = false
			widget.Changed(c)
		}
	}, layout.H(44), layout.PadVH(0, 12), layout.Gap(10), layout.Middle(), layout.Shrink(0)).Bg(p.Panel2)
}

func speechRate(rate string) int32 {
	value, err := strconv.Atoi(rate)
	if err != nil {
		return 100
	}
	return int32(max(50, min(200, value)))
}

func (d *wordSpeechState) start(e *docview.Editor, synth speech.Synthesizer) {
	d.startSentences(e.SpeechSentences(), synth)
}

func (d *wordSpeechState) startSentences(ranges []docview.SpeechSentence, synth speech.Synthesizer) {
	if len(ranges) == 0 {
		widget.Toast(i18n.T("m6d.noSpeechText"))
		return
	}
	d.stop()
	ctx, cancel := context.WithCancel(context.Background())
	run := &wordSpeechRun{cancel: cancel, done: ui.NewSignal[*error](nil), current: ui.NewSignal(-1), sentences: ranges, shown: -1}
	run.rate.Store(speechRate(d.rateSignal().Peek()))
	d.run = run
	requests := make([]speech.Sentence, len(ranges))
	for i, sentence := range ranges {
		requests[i] = speech.Sentence{Text: sentence.Text}
	}
	go func() {
		err := speech.Read(ctx, requests, synth, func() speech.Controls {
			return speech.Controls{Rate: float64(run.rate.Load()) / 100, Paused: run.paused.Load()}
		}, func(i int) {
			run.current.Set(i)
		})
		run.done.Set(&err)
	}()
}

func (d *wordSpeechState) reviewProgress(c *ui.Context, v *wordDocument) {
	run := d.run
	if run == nil {
		return
	}
	if result := run.done.Get(c); result != nil {
		err := *result
		d.stop()
		if err != nil && !errors.Is(err, context.Canceled) {
			widget.Toast(i18n.T("m6d.speechUnavailable"))
		}
		widget.Changed(c)
		return
	}
	if i := run.current.Get(c); i >= 0 && i != run.shown {
		run.shown = i
		d.highlight = run.sentences[i].Range
		if page, _, _, ok := v.editor.VisualCaret(d.highlight.Anchor); ok && page != v.page {
			v.jump, v.jumpPage = true, page
		}
		widget.Changed(c)
	}
}

func (d *wordSpeechState) stop() {
	if d.run != nil {
		d.run.cancel()
		d.run = nil
	}
	d.highlight = docview.Selection{}
}
