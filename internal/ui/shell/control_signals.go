package shell

import "github.com/tangoui/tango/ui"

// formSignal initializes a dialog's zero-valued draft on its owning UI thread.
func formSignal[T any](state **ui.Signal[T]) *ui.Signal[T] {
	if *state == nil {
		var zero T
		*state = ui.NewSignal(zero)
	}
	return *state
}

// controlDraft keeps a derived control value in its own scope. Callers
// supply the current model value and commit user edits explicitly.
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
