package shell

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"strings"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) pastePPTMode(c *ui.Context, v *pptDocument, mode string) {
	data := s.pptClipboard
	changed := false
	switch mode {
	case "source":
		if data.slide != nil && data.slide != v.current() {
			data.shapes = slideview.CloneShapes(data.shapes)
			freezePPTTheme(data.shapes, data.slide)
		}
		changed = v.pasteObjects(data.slide, data.shapes)
	case "destination":
		changed = v.pasteObjects(data.slide, data.shapes)
	case "text":
		value := strings.Join(pptx.ShapeText(data.shapes), "\n")
		if value == "" {
			value = c.Window().ReadClipboard()
		}
		if value != "" {
			if v.edit != nil {
				changed = v.writeText(value)
			} else {
				changed = v.insertText(value, false)
			}
		}
	case "picture":
		changed = v.pastePPTPicture(data)
	}
	if changed {
		v.changed(s.ws.Active())
	}
	widget.Changed(c)
}

func freezePPTTheme(shapes []pptx.Shape, source *pptx.Slide) {
	theme, mapping := source.ClipboardTheme()
	freeze := func(color *dml.Color) {
		if color.Kind == "schemeClr" && color.Value != "phClr" {
			rgb := slidepaint.ResolveColor(*color, theme, mapping)
			transforms := ""
			if rgb.A != 255 {
				transforms = fmt.Sprintf("alpha:%d", int(rgb.A)*100000/255)
			}
			*color = dml.Color{Kind: "srgbClr", Value: fmt.Sprintf("%02X%02X%02X", rgb.R, rgb.G, rgb.B), Transforms: transforms}
		}
	}
	for _, shape := range shapes {
		switch shape := shape.(type) {
		case *pptx.SpShape:
			freeze(&shape.Fill.Color)
			freeze(&shape.Line.Color)
			if shape.Text != nil {
				for i := range shape.Text.Paras {
					para := &shape.Text.Paras[i]
					for j := range para.Runs {
						freeze(&para.Runs[j].Color)
					}
				}
			}
		case *pptx.Group:
			freezePPTTheme(shape.Shapes, source)
		}
	}
}

func (v *pptDocument) pastePPTPicture(data pptClipboardState) bool {
	source := data.slide
	if source == nil || len(data.shapes) == 0 {
		return false
	}
	pres := source.OwnerPresentation()
	if pres == nil {
		return false
	}
	slide := *source
	slide.Background = dml.Paint{Kind: "noFill"}
	slide.Shapes = data.shapes
	slide.ShowMasterShapes = false
	w, h := slidepaint.SlideSize(pres)
	scale := 1200 / max(w, h)
	emptyInk := []pptx.InkStroke{}
	img := slidepaint.Thumbnail(&slide, pres, int(w*scale+.5), int(h*scale+.5), slidepaint.Opt{InkOverride: &emptyInk})
	bounds := image.Rectangle{}
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y).A > 0 {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if bounds.Empty() {
		return false
	}
	var value bytes.Buffer
	if err := png.Encode(&value, img.SubImage(bounds)); err != nil {
		return false
	}
	return v.insertImage(value.Bytes())
}

func (v *pptDocument) pptSlidesFromOutline(tab *workspace.Doc, outline string) bool {
	if v.poster {
		return false
	}
	type paragraph struct {
		title string
		body  []string
	}
	var blocks []paragraph
	for _, line := range strings.Split(strings.ReplaceAll(outline, "\r\n", "\n"), "\n") {
		value := strings.TrimSpace(line)
		if value == "" {
			continue
		}
		switch {
		case len(blocks) > 0 && (line != strings.TrimLeft(line, " \t") || strings.HasPrefix(value, "- ")):
			last := &blocks[len(blocks)-1]
			last.body = append(last.body, strings.TrimPrefix(value, "- "))
		default:
			blocks = append(blocks, paragraph{title: strings.TrimSpace(strings.TrimLeft(value, "#"))})
		}
	}
	if len(blocks) == 0 {
		return false
	}
	restore := v.deckState()
	for _, block := range blocks {
		at := v.index + 1
		var template *pptx.Layout
		for _, candidate := range v.p.Layouts {
			if candidate.Kind == "obj" {
				template = candidate
				break
			}
		}
		slide := v.p.AddSlide(template, at)
		if slide == nil {
			restore()
			return false
		}
		var hasTitle, hasBody bool
		if template != nil {
			for _, shape := range template.Shapes {
				ref, ok := shape.(*pptx.SpShape)
				if !ok || ref.Placeholder == nil {
					continue
				}
				var lines []string
				switch ref.Placeholder.Type {
				case "title", "ctrTitle":
					if !hasTitle {
						lines, hasTitle = []string{block.title}, true
					}
				case "", "body", "obj":
					if !hasBody {
						lines, hasBody = block.body, true
					}
				}
				if len(lines) > 0 {
					ph := *ref.Placeholder
					slide.AddShape(&pptx.SpShape{Name: ref.Name, Placeholder: &ph, Text: pptOutlineText(lines)})
				}
			}
		}
		if !hasTitle {
			slide.AddShape(&pptx.SpShape{Name: block.title, Geom: "rect", Xfrm: v.fraction(.1, .08, .8, .14),
				Text: pptOutlineText([]string{block.title})})
		}
		if !hasBody && len(block.body) > 0 {
			slide.AddShape(&pptx.SpShape{Name: i18n.T("ribbon.toolbar.textBox"), Geom: "rect", Xfrm: v.fraction(.1, .25, .8, .55),
				Text: pptOutlineText(block.body)})
		}
		v.goTo(at, false)
	}
	v.finishPPTDeckEdit(tab, restore)
	return true
}

func pptOutlineText(lines []string) *dml.TextBody {
	body := &dml.TextBody{}
	for _, line := range lines {
		body.Paras = append(body.Paras, dml.Para{Runs: []dml.Run{{Text: line}}})
	}
	return body
}

func (s *Shell) openPPTReuseSlides(v *pptDocument) {
	if v.poster || s.opener == nil {
		return
	}
	files, err := s.opener(kind.PPT)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(files) == 0 {
		return
	}
	deck, err := pptx.Open(context.Background(), files[0])
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	v.home.reuseDeck = deck
	v.home.reuseSelected = make([]*ui.Signal[bool], len(deck.Slides))
	for i := range v.home.reuseSelected {
		v.home.reuseSelected[i] = ui.NewSignal(false)
	}
	v.home.mode = "reuse"
}

func (s *Shell) drawPPTReuseSlides(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.home
	deck := d.reuseDeck
	if deck == nil {
		return
	}
	d.open = true
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.dropdown.home.reuse"), Width: 485,
		Body: func(c *ui.Context, _ int) {
			ui.Scroll(c, func() {
				for i, slide := range deck.Slides {
					title := strings.Join(pptx.ShapeText(slide.Shapes), " ")
					title = string([]rune(title)[:min(len([]rune(title)), 56)])
					ui.Key(c, fmt.Sprintf("%p", slide), func() {
						ui.Checkbox(c, fmt.Sprintf(i18n.T("slides.review.slide"), i+1, title), d.reuseSelected[i]).Changed()
					})
				}
			})
		}, OnOK: func() bool {
			var selected []*pptx.Slide
			for i, yes := range d.reuseSelected {
				if yes.Peek() {
					selected = append(selected, deck.Slides[i])
				}
			}
			if len(selected) == 0 {
				return false
			}
			if err := v.reusePPTSlides(tab, selected); err != nil {
				widget.Toast(err.Error())
				return false
			}
			return true
		}}, &d.open)
	if !d.open {
		d.mode, d.reuseDeck, d.reuseSelected = "", nil, nil
	}
}

func (v *pptDocument) reusePPTSlides(tab *workspace.Doc, slides []*pptx.Slide) error {
	restore := v.deckState()
	for _, source := range slides {
		var template *pptx.Layout
		if source.Layout != nil {
			for _, layout := range v.p.Layouts {
				if layout.Kind == source.Layout.Kind {
					template = layout
					break
				}
			}
		}
		at := v.index + 1
		slide := v.p.AddSlide(template, at)
		if slide == nil {
			restore()
			return fmt.Errorf("could not add slide")
		}
		objects := slideview.CloneShapes(source.Shapes)
		if err := slide.ImportShapeLinks(source, objects); err != nil {
			restore()
			return err
		}
		for _, shape := range objects {
			slide.AddShape(shape)
		}
		slide.Background = source.Background
		slide.Notes = source.Notes
		slide.Touch()
		v.goTo(at, false)
	}
	v.finishPPTDeckEdit(tab, restore)
	return nil
}
