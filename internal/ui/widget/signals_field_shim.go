package widget

import (
	"reflect"

	"github.com/tangoui/tango/ui"
)

// FieldSignal adapts an existing model pointer for the duration of a widget
// build. The signal belongs to the keyed widget slot and retires on unmount.
// Call writeBack after the widget finishes handling input.
func FieldSignal[T any](c *ui.Context, key any, value *T) (*ui.Signal[T], func()) {
	initial := *value
	var signal *ui.Signal[T]
	ui.Scope(c, key, func() {
		signal = ui.UseSignal(c, initial)
	})
	if !reflect.DeepEqual(signal.Peek(), initial) {
		signal.Set(initial)
	}
	return signal, func() {
		edited := signal.Peek()
		if reflect.DeepEqual(initial, edited) || reflect.DeepEqual(*value, edited) {
			return
		}
		*value = edited
		Changed(c)
	}
}
