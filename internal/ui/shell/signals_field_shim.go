package shell

import (
	"reflect"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/ui/widget"
)

// bindField builds a configured control, processes its input and writes the
// edited value back before the caller checks Changed or reads its model.
func bindField[T any, W interface{ Changed() bool }](c *ui.Context, field *T, build func(*ui.Signal[T]) W) W {
	signal, writeBack := widget.FieldSignal(c, reflect.ValueOf(build).Pointer(), field)
	control := build(signal)
	control.Changed()
	writeBack()
	return control
}

// formSignal initializes a dialog's zero-valued draft on its owning UI thread.
func formSignal[T any](state **ui.Signal[T]) *ui.Signal[T] {
	if *state == nil {
		var zero T
		*state = ui.NewSignal(zero)
	}
	return *state
}

// controlDraft keeps a derived control value in its own scope. The model
// supplies the current value again after selection changes, undo or a failed edit.
func controlDraft[T comparable](c *ui.Context, key string, value T) *ui.Signal[T] {
	var signal *ui.Signal[T]
	ui.Scope(c, "control-draft:"+key, func() {
		signal = ui.UseSignal(c, value)
	})
	if signal.Peek() != value {
		signal.Set(value)
	}
	return signal
}
