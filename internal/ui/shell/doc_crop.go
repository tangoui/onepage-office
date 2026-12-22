package shell

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func wordCropBounds(src image.Rectangle, edges [4]int) image.Rectangle {
	scale := func(value, size int) int {
		return int(math.Round(float64(value) * float64(size) / 100000))
	}
	r := image.Rect(src.Min.X+scale(edges[0], src.Dx()), src.Min.Y+scale(edges[1], src.Dy()),
		src.Max.X-scale(edges[2], src.Dx()), src.Max.Y-scale(edges[3], src.Dy()))
	return r.Intersect(src)
}

func (s *Shell) drawWordCrop(c *ui.Context, v *wordDocument) {
	p := &v.insert
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.crop"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.drawCropPreview(c, p)
				for index, label := range []string{i18n.T("word.crop.left"), i18n.T("word.crop.top"), i18n.T("word.crop.right"), i18n.T("word.crop.bottom")} {
					wordTextValue(c, label, func() string { return p.cropValues[index] }, func(next string) { p.cropValues[index] = next })
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if p.image == nil {
				return true
			}
			var crop [4]int
			for i, value := range p.cropValues {
				f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || math.IsNaN(f) || f < 0 || f >= 100 {
					widget.Toast(i18n.T("word.crop.enterACropPercentageFrom0To100"))
					return false
				}
				crop[i] = int(math.Round(f * 1000))
			}
			if crop[0]+crop[2] >= 100000 || crop[1]+crop[3] >= 100000 {
				widget.Toast(i18n.T("word.crop.leavePartOfThePictureVisibleInEach"))
				return false
			}
			p.image = v.editor.UpdateImage(p.image, func(im *docx.Image) { im.Crop = crop })
			s.wordChanged(v)
			return true
		},
	}, &p.cropOpen)
	if !p.cropOpen {
		p.cropImage = nil
	}
}

func wordCropDragValue(percent, opposite float64) string {
	return strconv.FormatFloat(min(max(0, percent), max(0, 99-opposite)), 'f', 0, 64)
}

func (s *Shell) drawCropPreview(c *ui.Context, state *wordInsertState) {
	if state.cropImage == nil {
		return
	}
	pixels := state.cropImage.Bounds()
	scale := min(380/float32(pixels.Dx()), 184/float32(pixels.Dy()))
	box := ui.Div(c, layout.Size(float32(pixels.Dx())*scale, float32(pixels.Dy())*scale), layout.Self(layout.AlignCenter)).Bg(s.palette().Panel2)
	frame := box.Rect()
	values := [4]float64{}
	for i, text := range state.cropValues {
		if n, err := strconv.ParseFloat(text, 64); err == nil && n >= 0 && n < 100 {
			values[i] = n
		}
	}
	positions := func(r geom.Rect) (geom.Rect, [4]geom.Point) {
		x := r.X + float32(values[0])*r.W/100
		y := r.Y + float32(values[1])*r.H/100
		w := max(1, r.Right()-float32(values[2])*r.W/100-x)
		h := max(1, r.Bottom()-float32(values[3])*r.H/100-y)
		return geom.R(x, y, w, h), [4]geom.Point{geom.Pt(x, y+h/2), geom.Pt(x+w/2, y), geom.Pt(x+w, y+h/2), geom.Pt(x+w/2, y+h)}
	}
	box.Interact(input.CursorPointer)
	if frame.W > 0 && frame.H > 0 {
		_, points := positions(frame)
		for _, e := range c.PointerEvents() {
			switch e.Kind {
			case input.Press:
				if e.Button == input.ButtonLeft {
					for i, p := range points {
						if geom.R(p.X-7, p.Y-7, 14, 14).Contains(e.Pos) {
							state.cropEdge = i
							break
						}
					}
				}
			case input.Release, input.Move:
				i := state.cropEdge
				if i < 0 {
					continue
				}
				x := float64((e.Pos.X - frame.X) * 100 / frame.W)
				y := float64((e.Pos.Y - frame.Y) * 100 / frame.H)
				state.cropValues[i] = wordCropDragValue([4]float64{x, y, 100 - x, 100 - y}[i], values[(i+2)%4])
				if e.Kind == input.Release {
					state.cropEdge = -1
				}
				widget.Changed(c)
			}
		}
	}
	box.Paint(func(l *paint.List, r geom.Rect) {
		selection, handles := positions(r)
		l.DrawImage(state.cropImage, r, geom.Rad(0))
		l.Fill(r, geom.Rad(0), color.NRGBA{A: 95})
		l.Clip(selection, geom.Rad(0))
		l.DrawImage(state.cropImage, r, geom.Rad(0))
		l.Pop()
		l.Stroke(selection, geom.Rad(0), 1, s.accent())
		for _, p := range handles {
			l.Fill(geom.R(p.X-4, p.Y-4, 8, 8), geom.Rad(2), s.accent())
		}
	})
}
