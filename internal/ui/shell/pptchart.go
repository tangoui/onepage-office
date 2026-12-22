package shell

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

func (v *pptDocument) insertChart() error {
	model := chart.Model{Kind: chart.Column, Series: []chart.Series{{
		Name: i18n.T("slides.chart.series1"), Categories: []string{i18n.T("slides.chart.q1"), i18n.T("slides.chart.q2"), i18n.T("slides.chart.q3"), i18n.T("slides.chart.q4")}, Values: []float64{32, 45, 38, 56},
	}}}
	slide := v.current()
	id, err := slide.LinkChart(model)
	if err != nil {
		return err
	}
	o := v.view()
	o.Checkpoint()
	o.Add(&pptx.GraphicFrame{Name: i18n.T("ribbon.toolbar.chart"), Xfrm: v.fraction(.15, .22, .70, .62), URI: v.p.ChartNamespace(), RelID: id})
	return nil
}

func (v *pptDocument) chartFrame(id int) *pptx.GraphicFrame {
	frame, ok := v.view().Shape(id).(*pptx.GraphicFrame)
	if !ok || !strings.HasSuffix(frame.URI, "/chart") {
		return nil
	}
	return frame
}

func (v *pptDocument) chartModel(id int) (chart.Model, error) {
	frame := v.chartFrame(id)
	if frame == nil {
		return chart.Model{}, i18n.Error("slides.chart.selectAChart")
	}
	data, err := v.p.ChartData(v.current(), frame.RelID)
	if err != nil {
		return chart.Model{}, err
	}
	return chart.Read(data)
}

func (v *pptDocument) setChartModel(id int, model chart.Model) error {
	frame := v.chartFrame(id)
	if frame == nil {
		return i18n.Error("slides.chart.theChartNoLongerExists")
	}
	relID, err := v.current().LinkChart(model)
	if err != nil {
		return err
	}
	if relID != frame.RelID {
		v.view().Checkpoint()
		frame.RelID = relID
		v.current().Touch()
	}
	return nil
}

func (v *pptDocument) openChartEditor(id int) bool {
	if v.chartFrame(id) == nil {
		return false
	}
	model, err := v.chartModel(id)
	if err != nil {
		widget.Toast(err.Error())
		return true
	}
	v.chartEdit = newChartEditor(model)
	v.chartEditID = id
	return true
}

func (s *Shell) drawPPTChartEditor(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	id := v.chartEditID
	s.drawChartEditor(c, &v.chartEdit, func(model chart.Model) error {
		if err := v.setChartModel(id, model); err != nil {
			return err
		}
		v.changed(tab)
		return nil
	})
}

type chartDataRow struct {
	category, value string
}

type chartDataSeries struct {
	name *ui.Signal[string]
	rows []*ui.Signal[chartDataRow]
}

type chartEditor struct {
	open   bool
	kind   chart.Kind
	series []chartDataSeries
	err    string
}

func newChartEditor(model chart.Model) chartEditor {
	editor := chartEditor{open: true, kind: model.Kind}
	for _, series := range model.Series {
		draft := chartDataSeries{name: ui.NewSignal(series.Name)}
		for i := range max(len(series.Categories), len(series.Values)) {
			var row chartDataRow
			if i < len(series.Categories) {
				row.category = series.Categories[i]
			}
			if i < len(series.Values) {
				row.value = strconv.FormatFloat(series.Values[i], 'g', -1, 64)
			}
			draft.rows = append(draft.rows, ui.NewSignal(row))
		}
		editor.series = append(editor.series, draft)
	}
	if len(editor.series) == 0 {
		editor.series = append(editor.series, chartDataSeries{name: ui.NewSignal(""), rows: []*ui.Signal[chartDataRow]{ui.NewSignal(chartDataRow{})}})
	}
	return editor
}

func (d *chartEditor) model() (chart.Model, error) {
	var model chart.Model
	model.Kind = d.kind
	for j, series := range d.series {
		result := chart.Series{Name: series.name.Peek()}
		for i, draft := range series.rows {
			row := draft.Peek()
			if row.category == "" && strings.TrimSpace(row.value) == "" {
				continue
			}
			value, err := strconv.ParseFloat(strings.TrimSpace(row.value), 64)
			if err != nil {
				return chart.Model{}, fmt.Errorf(i18n.T("slides.chart.enterANumberInSeriesRow"), j+1, i+1)
			}
			result.Categories = append(result.Categories, row.category)
			result.Values = append(result.Values, value)
		}
		model.Series = append(model.Series, result)
	}
	return model, model.Validate()
}

func (s *Shell) drawChartEditor(c *ui.Context, d *chartEditor, apply func(chart.Model) error) {
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.chart.editChartData"), Width: 496, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		ui.Column(c, func() {
			ui.Scroll(c, func() {
				for i := range d.series {
					series := &d.series[i]
					field := fmt.Sprintf(i18n.T("slides.chart.series"), i+1)
					ui.Key(c, fmt.Sprintf("%p", series.name), func() {
						ui.Row(c, func() {
							label(c, field, 12, p.Ink2).Layout(layout.W(68))
							ui.Input(c, series.name).A11yLabel(field).Size(ui.Small).Layout(layout.Grow(1)).Changed()
						}, layout.Gap(8), layout.Middle())
						ui.Row(c, func() {
							label(c, i18n.T("slides.chart.category"), 12, p.Ink2).Layout(layout.Grow(2))
							label(c, i18n.T("ribbon.toolbar.number"), 12, p.Ink2).Layout(layout.Grow(1))
						}, layout.Gap(8))
						for j, row := range series.rows {
							ui.Key(c, fmt.Sprintf("%p", row), func() {
								ui.Row(c, func() {
									ui.Input(c, ui.Field(row, func(v *chartDataRow) *string { return &v.category })).A11yLabel(fmt.Sprintf(i18n.T("slides.chart.category2"), j+1)).Size(ui.Small).Layout(layout.Grow(2)).Changed()
									ui.Input(c, ui.Field(row, func(v *chartDataRow) *string { return &v.value })).A11yLabel(fmt.Sprintf(i18n.T("slides.chart.value"), j+1)).Size(ui.Small).Layout(layout.Grow(1)).Changed()
								}, layout.Gap(8))
							})
						}
						if ui.Button(c, i18n.T("slides.chart.addRow")).Small().Clicked() {
							series.rows = append(series.rows, ui.NewSignal(chartDataRow{}))
							widget.Changed(c)
						}
					})
				}
			}, layout.Gap(5), layout.H(300))
			if d.kind != chart.Pie && ui.Button(c, i18n.T("slides.chart.addSeries")).Small().Clicked() {
				d.series = append(d.series, chartDataSeries{name: ui.NewSignal(""), rows: []*ui.Signal[chartDataRow]{ui.NewSignal(chartDataRow{})}})
				widget.Changed(c)
			}
			if d.err != "" {
				label(c, d.err, 12, p.Err)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, OnOK: func() bool {
		model, err := d.model()
		if err == nil {
			err = apply(model)
		}
		if err != nil {
			d.err = err.Error()
			return false
		}
		return true
	}}, &d.open)
}
