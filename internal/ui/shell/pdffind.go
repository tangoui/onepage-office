package shell

import (
	"context"
	"fmt"
	"image/color"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) findPDF(v *pdfDocument, query string) {
	if v.findCancel != nil {
		v.findCancel()
	}
	v.Query, v.Hits, v.Hit, v.findResultsQuery = query, nil, 0, ""
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.findCancel = cancel
	post := s.pdf.post
	work := func() {
		var hits []engine.Hit
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			hits, err = doc.Search(ctx, query, engine.SearchOpt{MatchCase: true})
			return err
		})
		complete := func() {
			if ctx.Err() != nil || v.closed {
				return
			}
			if err != nil {
				widget.Toast(i18n.T("pdf.find.couldnTSearch") + err.Error())
				return
			}
			v.Hits, v.Hit, v.findResultsQuery = hits, 0, query
			v.StepHit(0)
		}
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) closePDFFind(v *pdfDocument) {
	v.FindOpen = false
	s.findPDF(v, "")
}

func (s *Shell) drawPDFFind(c *ui.Context, v *pdfDocument, width float32) {
	p := s.palette()
	ui.Key(c, "pdf-find", func() {
		ui.Row(c, func() {
			s.symbol(c, "find", 14, p.Ink3)
			query := v.Query
			queryDraft := controlDraft(c, "pdf-find-query", query)
			field := ui.Input(c, queryDraft).A11yLabel(i18n.T("pdf.find.findInDocument")).Placeholder(i18n.T("pdf.find.findInDocument")).Borderless().Width(min(150, width/3))
			changed := field.Changed()
			if v.findFocus {
				field.Focus().SelectAll()
				v.findFocus = false
			}
			if changed {
				s.findPDF(v, queryDraft.Peek())
				widget.Changed(c)
			}
			for _, e := range c.KeysFor(field.ID()) {
				if e.Down && e.Key == input.KeyEnter {
					step := 1
					if e.Mods.Has(input.ModShift) {
						step = -1
					}
					v.StepHit(step)
					widget.Changed(c)
				}
			}
			status := ""
			if len(v.Hits) > 0 {
				status = fmt.Sprintf(i18n.T("word.review.match"), v.Hit+1, len(v.Hits))
			} else if v.findResultsQuery != "" {
				status = i18n.T("pdf.find.noResults")
			}
			label(c, status, 11.8, p.Ink3).NoWrap().Layout(layout.MinW(52))
			for i, item := range [][2]string{{i18n.T("pdf.find.previous"), "up"}, {i18n.T("pdf.find.next"), "down"}, {i18n.T("pdf.find.closeFind"), "x"}} {
				box := ui.Row(c, func() { s.symbol(c, item[1], 14, p.Ink2) }, layout.Size(24, 26), layout.Center(), layout.Middle()).Radius(5)
				if buttonHit(c, box, item[0], i < 2 && len(v.Hits) == 0, p.Hover).Clicked {
					if i == 2 {
						s.closePDFFind(v)
					} else {
						v.StepHit(2*i - 1)
					}
					widget.Changed(c)
				}
			}
		}, layout.Abs(layout.Unset, 10, 18, layout.Unset), layout.Gap(2), layout.Middle(), layout.PadSE(4, 4, 10)).Bg(p.Panel).Border(1, p.Line).Radius(8).Shadow(paperShadow())
	})
}

func (s *Shell) pdfPageText(v *pdfDocument, page int) engine.PageText {
	if p, ok := v.pageTexts[page]; ok {
		return p
	}
	p, err := readPDFPageText(context.Background(), v, page)
	if err == nil {
		v.cachePageText(page, p)
	}
	return p
}

func readPDFPageText(ctx context.Context, v *pdfDocument, page int) (engine.PageText, error) {
	var p engine.PageText
	err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		p, err = doc.Text(ctx, page)
		return err
	})
	return p, err
}

func (v *pdfDocument) cachePageText(page int, text engine.PageText) {
	if len(v.pageTexts) > 12 {
		clear(v.pageTexts)
	}
	if v.pageTexts == nil {
		v.pageTexts = make(map[int]engine.PageText)
	}
	v.pageTexts[page] = text
}

func (s *Shell) requestPDFAccessibleText(v *pdfDocument) {
	if v.accessibleTextPending {
		return
	}
	// Start with the current page, then expose the rest of the visible pages.
	pages := append([]int{v.Current}, v.Layout.Visible(v.ScrollY, v.ViewportH, 0)...)
	for _, page := range pages {
		if _, ok := v.pageTexts[page]; ok {
			continue
		}
		post := s.pdf.post
		if post == nil {
			s.pdfPageText(v, page)
			continue
		}
		if s.pdfImage(v, page) == nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		v.accessibleTextPending, v.accessibleTextCancel = true, cancel
		revision := v.Revision
		go func() {
			text, _ := readPDFPageText(ctx, v, page)
			post(func() {
				v.accessibleTextPending, v.accessibleTextCancel = false, nil
				if !v.closed && v.Revision == revision && ctx.Err() == nil {
					if _, ok := v.pageTexts[page]; !ok {
						v.cachePageText(page, text)
					}
				}
				cancel()
			})
		}()
		return
	}
}
func (s *Shell) paintPDFText(l *paint.List, v *pdfDocument, pb pdfview.PageBox, rect geom.Rect) {
	for i, hit := range v.Hits {
		if hit.Page != pb.Index {
			continue
		}
		col := color.NRGBA{R: 255, G: 214, A: 95}
		if i == v.Hit {
			col = color.NRGBA{R: 255, G: 152, A: 132}
		}
		for _, box := range hit.Rects {
			l.Fill(pb.DisplayRect(rect, box), geom.Rad(2), col)
		}
	}
	if v.Selection.Page == pb.Index {
		for _, box := range v.Selection.Rects {
			l.Fill(pb.DisplayRect(rect, box), geom.Rad(1), color.NRGBA{R: 64, G: 115, B: 246, A: 70})
		}
	}
}

func copyPDFSelection(v *pdfDocument, write func(string)) {
	if v.Session != nil && !v.Session.Security().Copy {
		widget.Toast(i18n.T("pdf.find.thisDocumentDoesNotAllowCopying"))
		return
	}
	if v.Selection.Text != "" {
		write(v.Selection.Text)
		widget.Toast(i18n.T("pdf.find.copied"))
	}
}
