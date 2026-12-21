package shell

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfReader struct {
	playing    bool
	speed      float64
	scrollTime time.Time
	tint       color.NRGBA
	night      bool
	inverted   map[*image.RGBA]*image.RGBA
}

func (s *Shell) registerPDFParityReading(add func(command.Command)) {
	active := func() bool { return s.activePDF() != nil }
	add(command.Command{ID: "pd:play", Label: i18n.T("pdf.parity.play"), Enabled: active, Run: func(string) {
		v := s.activePDF()
		v.Reading, v.reader.playing = true, true
	}})
	add(command.Command{ID: "pd:autoscroll", Label: i18n.T("pdf.parity.scroll"), Enabled: active, Run: func(string) {
		r := &s.activePDF().reader
		if r.speed != 0 {
			r.setSpeed(0)
		} else {
			r.setSpeed(65)
		}
	}, Checked: func() bool { return active() && s.activePDF().reader.speed != 0 }})
	add(command.Command{ID: "pd:tint", Label: i18n.T("pdf.parity.readerColor"), Enabled: active, Run: func(string) {
		r := &s.activePDF().reader
		if r.tint.A == 0 && !r.night {
			r.tint = pdfReaderGreen
		} else {
			r.tint = color.NRGBA{}
			r.night, r.inverted = false, nil
		}
	}})
	add(command.Command{ID: "pd:typewriter", Label: i18n.T("pdf.parity.typewriter"), Enabled: s.pdfEditable, Run: func(string) {
		s.setPDFTool(s.activePDF(), "typewriter")
	}, Checked: func() bool { return active() && pdfTool(s.activePDF()) == "typewriter" }})
}

var pdfReaderGreen = color.NRGBA{R: 172, G: 218, B: 156, A: 90}

func (s *Shell) openPDFParityReadingMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("pdf.parity.scroll"):
		for _, speed := range []float64{-130, -65, 65, 130} {
			multiple := fmt.Sprintf("%+.0f×", speed/65)
			items = append(items, widget.MenuItem{Label: multiple, Checked: v.reader.speed == speed, Run: func() { v.reader.setSpeed(speed) }})
		}
		items = append(items, widget.MenuItem{Separator: true}, widget.MenuItem{
			Label: i18n.T("pdf.parity.stopScroll"), Checked: v.reader.speed == 0, Run: func() { v.reader.setSpeed(0) },
		})
	case i18n.T("pdf.parity.readerColor"):
		for _, option := range []struct {
			key    string
			tint   color.NRGBA
			swatch color.NRGBA
			night  bool
		}{
			{"pdf.dropdown.readerDefault", color.NRGBA{}, color.NRGBA{255, 255, 255, 255}, false},
			{"pdf.dropdown.readerDay", color.NRGBA{255, 230, 177, 64}, color.NRGBA{255, 249, 235, 255}, false},
			{"pdf.dropdown.readerNight", color.NRGBA{}, color.NRGBA{31, 33, 37, 255}, true},
			{"pdf.parity.readerGreen", pdfReaderGreen, color.NRGBA{172, 218, 156, 255}, false},
			{"pdf.dropdown.readerParchment", color.NRGBA{205, 158, 93, 84}, color.NRGBA{238, 223, 202, 255}, false},
			{"word.appearance.lightYellow", color.NRGBA{234, 201, 125, 78}, color.NRGBA{234, 201, 125, 255}, false},
			{"word.appearance.lightBlue", color.NRGBA{173, 210, 240, 82}, color.NRGBA{173, 210, 240, 255}, false},
		} {
			if option.key == "word.appearance.lightYellow" {
				items = append(items, widget.MenuItem{Separator: true})
			}
			items = append(items, widget.MenuItem{
				Label: i18n.T(option.key), Swatch: &option.swatch,
				Checked: v.reader.tint == option.tint && v.reader.night == option.night,
				Run: func() {
					v.reader.tint, v.reader.night = option.tint, option.night
					if !option.night {
						v.reader.inverted = nil
					}
				},
			})
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (r *pdfReader) setSpeed(speed float64) {
	r.speed, r.scrollTime = speed, time.Time{}
}

func (r *pdfReader) autoScroll(c *ui.Context, v *pdfDocument, scroll *ui.ScrollBox) {
	if r.speed == 0 {
		return
	}
	now := c.Now()
	limit := float64(max(0, v.Layout.Height-v.ViewportH))
	if !r.scrollTime.IsZero() {
		x, y := scroll.Offset()
		elapsed := min(now.Sub(r.scrollTime).Seconds(), .1)
		y = max(0, min(limit, y+elapsed*r.speed))
		scroll.ScrollTo(x, y)
		v.SetScroll(float32(x), float32(y))
		if y == 0 && r.speed < 0 || y == limit && r.speed > 0 {
			r.setSpeed(0)
			return
		}
	}
	r.scrollTime = now
	c.WakeAt(now.Add(time.Second / 30))
}

// viewBitmap keeps night mode separate from the document and the shared render cache.
func (r *pdfReader) viewBitmap(src *image.RGBA) *image.RGBA {
	if !r.night {
		return src
	}
	if img := r.inverted[src]; img != nil {
		return img
	}
	if len(r.inverted) >= 4 {
		clear(r.inverted)
	}
	if r.inverted == nil {
		r.inverted = make(map[*image.RGBA]*image.RGBA)
	}
	dst := image.NewRGBA(src.Bounds())
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		row := src.PixOffset(src.Rect.Min.X, y)
		for x := range src.Rect.Dx() {
			i := row + 4*x
			j := dst.PixOffset(src.Rect.Min.X+x, y)
			alpha := src.Pix[i+3]
			dst.Pix[j+0] = alpha - src.Pix[i+0]
			dst.Pix[j+1] = alpha - src.Pix[i+1]
			dst.Pix[j+2] = alpha - src.Pix[i+2]
			dst.Pix[j+3] = alpha
		}
	}
	r.inverted[src] = dst
	return dst
}

func (r pdfReader) paintTint(l *paint.List, bounds geom.Rect) {
	if r.tint.A != 0 {
		l.Fill(bounds, geom.Rad(0), r.tint)
	}
}

func (s *Shell) drawPDFPlayback(c *ui.Context, v *pdfDocument) {
	page := min(v.Current, len(v.Sizes)-1)
	if page < 0 {
		return
	}
	size := v.Sizes[page]
	width, height := c.Size().W, c.Size().H
	scale := float32(min(float64(width-32)/size[0], float64(height-72)/size[1]))
	scale = max(.01, scale)
	v.Place(width, height, max(1, int(math.Floor(float64(scale)*100))), false)
	pixelScale := c.PixelScale()
	s.requestPDFImages(v, []int{page}, pixelScale, false)
	w, h := float32(size[0])*scale, float32(size[1])*scale
	p := s.palette()
	ui.StackBox(c, func() {
		ui.Div(c, layout.Abs((width-w)/2, (height-56-h)/2, layout.Unset, layout.Unset), layout.Size(w, h)).
			Bg(p.Paper).Paint(func(l *paint.List, bounds geom.Rect) {
			if img := s.pdfImage(v, page); img != nil {
				drawPDFBitmap(l, v.reader.viewBitmap(img), bounds, pixelScale)
			}
			v.reader.paintTint(l, bounds)
		})
		ui.Row(c, func() {
			if ui.Button(c, i18n.T("addons.previousPage")).Disabled(page == 0).Clicked() {
				v.Current--
				widget.Changed(c)
			}
			label(c, fmt.Sprintf("%d / %d", page+1, len(v.Sizes)), 13, p.Ink)
			if ui.Button(c, i18n.T("addons.nextPage")).Disabled(page == len(v.Sizes)-1).Clicked() {
				v.Current++
				widget.Changed(c)
			}
			if ui.Button(c, i18n.T("shell.commands.close")).Clicked() {
				v.exitPDFPlayback()
				widget.Changed(c)
			}
		}, layout.Abs(16, layout.Unset, 16, 10), layout.Center(), layout.Middle(), layout.Gap(10)).Bg(p.Panel)
	}, layout.Fill()).Bg(color.NRGBA{R: 31, G: 33, B: 37, A: 255})
}

func (v *pdfDocument) exitPDFPlayback() {
	v.Reading, v.reader.playing = false, false
	v.Jump(v.Current, 0, false)
}

func pdfPlaybackKey(key input.Key) bool {
	switch key {
	case input.KeyEscape, input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown, input.KeyPageUp, input.KeyPageDown, input.KeySpace:
		return true
	}
	return false
}

func (v *pdfDocument) handlePDFPlaybackKey(key input.Key) {
	switch key {
	case input.KeyEscape:
		v.exitPDFPlayback()
	case input.KeyLeft, input.KeyUp, input.KeyPageUp:
		v.Current = max(0, v.Current-1)
	case input.KeyRight, input.KeyDown, input.KeyPageDown, input.KeySpace:
		v.Current = min(len(v.Sizes)-1, v.Current+1)
	}
}
