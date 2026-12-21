package shell

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/widget"
)

func TestPDFPropertySignalCommit(t *testing.T) {
	s := newTestShell(t, kind.Home)
	opacity := float64(20)
	var applied []float64
	choice := "a"
	d := ui.NewDriver(func(c *ui.Context) {
		widget.BeginFrame(c, s.revision)
		ui.Column(c, func() {
			s.pdfPropertySlider(c, "Opacity", opacity, 20, 100, 5, "", func(value float64) {
				opacity = value
				applied = append(applied, value)
			})
			s.pdfPropertySelect(c, "Choice", choice, []ui.Option{{Label: "First", Value: "a"}, {Label: "Second", Value: "b"}}, func(value string) {
				choice = value
			})
		})
	}, ui.DriverOptions{Width: 400, Height: 300, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	if err := d.A11yPerform(a11y.RoleSlider, "Opacity", a11y.SetValue, "60"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	if opacity != 60 || len(applied) != 1 || applied[0] != 60 {
		t.Fatalf("slider commit opacity=%v, calls=%v", opacity, applied)
	}
	click(t, d, a11y.RoleCombobox, "Choice")
	click(t, d, a11y.RoleOption, "Second")
	if choice != "b" {
		t.Fatalf("select committed %q", choice)
	}
}

func TestFieldWatchDialogDraft(t *testing.T) {
	form := ui.NewSignal(pdfConvertViewFormValues{rangeMode: "all"})
	field := ui.Field(form, func(v *pdfConvertViewFormValues) *string { return &v.rangeMode })
	var calls [][2]string
	d := ui.NewDriver(func(c *ui.Context) {
		ui.Watch(c, field, func(next, previous string) {
			calls = append(calls, [2]string{next, previous})
		})
		ui.Input(c, field)
	}, ui.DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if len(calls) != 0 {
		t.Fatalf("watch called on mount: %v", calls)
	}
	form.Update(func(v pdfConvertViewFormValues) pdfConvertViewFormValues { v.dpi = "300"; return v })
	d.Frame()
	if len(calls) != 0 {
		t.Fatalf("another field notified: %v", calls)
	}
	field.Set("current")
	field.Set("custom")
	d.Frame()
	if len(calls) != 1 || calls[0] != [2]string{"custom", "all"} || form.Peek().rangeMode != "custom" {
		t.Fatalf("watch calls=%v form=%+v", calls, form.Peek())
	}
}
