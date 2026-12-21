package shell

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pdfAI struct {
	shell *Shell
	doc   *workspace.Doc
	view  *pdfDocument
}

type pdfAIInput struct {
	pdfAI
	revision int
	ocr      atomic.Bool
}

var (
	errAIPDFChanged = errors.New("PDF changed since AI preparation")
	errAIPDFCopy    = errors.New("PDF disallows text extraction")
	errAIPDFOCR     = errors.New("PDF OCR failed")
)

func (p pdfAI) eligible(op ai.Operation) bool {
	return op == ai.Summarize || op == ai.Translate || op == ai.Question
}

func (p pdfAI) capture(op ai.Operation, arg string) (aiInput, error) {
	var pages []int
	if op != ai.Question {
		pages = p.view.SelectedPages()
	}
	state := &pdfAIInput{pdfAI: p, revision: p.view.Revision}
	session, post := p.view.Session, p.shell.pdf.post
	language := pdfAIOCRLanguage(i18n.Locale())
	return aiInput{
		task: ai.Task{Operation: op, Instruction: arg},
		pdf:  state,
		load: func(ctx context.Context) ([]ai.Section, error) {
			var open func(context.Context, engine.Engine) (engine.Doc, error)
			current, err := session.WithRevision(state.revision, func(doc engine.Doc) error {
				var err error
				open, err = engine.SnapshotDocument(doc)
				return err
			})
			if err != nil {
				return nil, err
			}
			if !current {
				return nil, errAIPDFChanged
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			target, err := compiledPDFEngine()
			if err != nil {
				return nil, err
			}
			snapshot, err := open(ctx, target)
			if err != nil {
				return nil, err
			}
			defer snapshot.Close()
			if !engine.SecurityOf(snapshot).Copy {
				return nil, errAIPDFCopy
			}
			return loadPDFSections(ctx, snapshot, pages, language, p.shell.pdfOCRRecognizer, func() {
				state.ocr.Store(true)
				post(func() {})
			})
		},
	}, nil
}

func (p *pdfAIInput) valid() bool {
	return !p.view.closed && p.doc.Payload == p.view && p.view.Revision == p.revision
}

func pdfAIOCRLanguage(locale string) string {
	switch locale {
	case "zh-CN":
		return "chi_sim+eng"
	case "zh-TW":
		return "chi_tra+eng"
	case "ja":
		return "jpn+eng"
	case "ko":
		return "kor+eng"
	default:
		return "eng"
	}
}

func loadPDFSections(ctx context.Context, doc engine.Doc, pages []int, language string,
	recognizer func(context.Context, string) (ocr.Recognizer, error), notifyOCR func(),
) ([]ai.Section, error) {
	if pages == nil {
		pages = make([]int, doc.PageCount())
		for i := range pages {
			pages[i] = i + 1
		}
	}
	sections := make([]ai.Section, len(pages))
	var empty []int
	for i, page := range pages {
		value, err := engine.PageString(ctx, doc, page-1)
		if err != nil {
			return nil, err
		}
		sections[i] = ai.Section{Page: page, Text: strings.TrimSpace(value)}
		if sections[i].Text == "" {
			empty = append(empty, i)
		}
	}
	if len(empty) == 0 {
		return sections, nil
	}
	notifyOCR()
	rec, err := recognizer(ctx, language)
	if err != nil {
		return nil, pdfAIOCRError(ctx, err)
	}
	for _, i := range empty {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		im, err := doc.Render(ctx, pages[i]-1, 200.0/72, engine.RenderOpt{MaxPixels: 20_000_000, SkipCache: true})
		if err != nil {
			return nil, pdfAIOCRError(ctx, err)
		}
		value, err := ocr.RecognizePicture(ctx, im, rec, language)
		if err != nil {
			return nil, pdfAIOCRError(ctx, err)
		}
		sections[i].Text = strings.TrimSpace(value)
	}
	return sections, nil
}

func pdfAIOCRError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(errAIPDFOCR, err)
}

func pdfAIAnswerSpans(output string, pages []int, link bool) ([]ui.Span, bool) {
	var spans []ui.Span
	found, invalid, start := false, false, 0
	for _, ref := range ai.PageReferences(output) {
		if _, exists := slices.BinarySearch(pages, ref.Page); !exists {
			invalid = true
			continue
		}
		found = true
		if !link {
			continue
		}
		if start < ref.Start {
			spans = append(spans, ui.Span{Text: output[start:ref.Start]})
		}
		spans = append(spans, ui.Span{Text: output[ref.Start:ref.End], Link: strconv.Itoa(ref.Page)})
		start = ref.End
	}
	if start < len(output) && link {
		spans = append(spans, ui.Span{Text: output[start:]})
	}
	return spans, found && !invalid
}

func (p *pdfAIInput) drawAnswer(c *ui.Context, output string, pages []int) {
	spans, _ := pdfAIAnswerSpans(output, pages, p.valid())
	if len(spans) == 0 {
		ui.Text(c, output).Size(13).Color(p.shell.palette().Ink).Layout(layout.MinW(0))
		return
	}
	link := ui.RichText(c, spans...).Size(13).Color(p.shell.palette().Ink).Layout(layout.MinW(0)).ClickedLink()
	if page, err := strconv.Atoi(link); err == nil {
		p.view.Jump(page-1, 0, false)
		widget.Changed(c)
	}
}

func pdfAIOperationLabel(op ai.Operation) string {
	if op == ai.Summarize {
		return i18n.T("ai.pdfSummarize")
	}
	return aiOperationLabel(op)
}

func (s *Shell) drawPDFAIActions(c *ui.Context, chat *aiConversation) {
	ui.Column(c, func() {
		ui.Row(c, func() {
			if ui.Button(c, pdfAIOperationLabel(ai.Summarize)).Clicked() {
				s.beginAI(ai.Summarize, "")
				widget.Changed(c)
			}
			var language string
			options := make([]ui.Option, 0, len(aiTargetLanguages))
			for _, target := range aiTargetLanguages {
				options = append(options, ui.Option{Label: i18n.T("ai.language." + target.key), Value: target.name})
			}
			title := aiOperationLabel(ai.Translate)
			if bindField(c, &language, func(signal *ui.Signal[string]) *ui.SelectW {
				// TODO(signals-field)
				return ui.Select(c, signal, options).A11yLabel(title).Placeholder(title).Width(150)
			}).Changed() {
				s.beginAI(ai.Translate, language)
				widget.Changed(c)
			}
		}, layout.Gap(8))
		label := i18n.T("ai.pdfQuestion")
		bindField(c, &chat.question, func(signal *ui.Signal[string]) *ui.TextAreaW {
			// TODO(signals-field)
			return ui.TextArea(c, signal).Rows(3).A11yLabel(label).Placeholder(label).Layout(layout.MinW(0))
		}).Changed()
		if ui.Button(c, i18n.T("ai.preview")).Primary().Disabled(strings.TrimSpace(chat.question) == "").Clicked() {
			s.beginAI(ai.Question, chat.question)
			chat.question = ""
			widget.Changed(c)
		}
	}, layout.Pad(12), layout.Gap(7), layout.MinW(0), layout.Shrink(0))
}

func (s *Shell) exportPDFAI(entry *aiResult, output string) {
	title := entry.input.pdf.doc.Title
	name := strings.TrimSuffix(title, filepath.Ext(title)) + "-AI.docx"
	path, err := s.docSave.pick(name)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if path == "" {
		return
	}
	path = wordDocumentDefaultName(path)
	post := s.pdf.post
	go func() {
		err := savePDFAIResult(context.Background(), path, output)
		post(func() {
			if err != nil {
				widget.Toast(i18n.T("ai.pdfExportError"))
				return
			}
			widget.Toast(i18n.T("shell.ai.savedAs") + filepath.Base(path))
		})
	}()
}

func savePDFAIResult(ctx context.Context, path, output string) error {
	doc := docx.New()
	for i, line := range strings.Split(output, "\n") {
		p := &docx.Paragraph{}
		p.SetText(line)
		doc.InsertParagraph(i, p)
	}
	return doc.Save(ctx, path)
}
