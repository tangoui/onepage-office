package widget

import (
	"runtime"
	"sync"
	"weak"

	"github.com/tangoui/tango/ui"
)

type windowState struct {
	revision      *ui.Signal[struct{}]
	toastRevision *ui.Signal[struct{}]
	modal         modalFrame
	popups        popups
	tip           hoverTip
	dialogs       map[any]*dialogState
}

var windows sync.Map // weak.Pointer[ui.Context] -> weak.Pointer[windowState]

// BeginFrame installs the widget state for this window at a stable root hook.
func BeginFrame(c *ui.Context, revision *ui.Signal[struct{}]) {
	slot := ui.UseSignal[*windowState](c, nil)
	state := slot.Peek()
	if state == nil {
		if revision == nil {
			revision = ui.NewSignal(struct{}{})
		}
		state = &windowState{revision: revision, toastRevision: ui.NewSignal(struct{}{}), dialogs: make(map[any]*dialogState)}
		slot.Set(state)
		key := weak.Make(c)
		if _, found := windows.Swap(key, weak.Make(state)); !found {
			runtime.AddCleanup(c, removeWindow, key)
		}
	}
	state.revision.Get(c)
	state.modal.previous, state.modal.current = state.modal.current, false
	for key := range state.dialogs {
		var expired bool
		switch k := key.(type) {
		case weak.Pointer[bool]:
			expired = k.Value() == nil
		case weak.Pointer[string]:
			expired = k.Value() == nil
		case weak.Pointer[ui.Signal[bool]]:
			expired = k.Value() == nil
		}
		if expired {
			delete(state.dialogs, key)
		}
	}
}

func removeWindow(key weak.Pointer[ui.Context]) { windows.Delete(key) }

func windowFor(c *ui.Context) *windowState {
	if value, ok := windows.Load(weak.Make(c)); ok {
		return value.(weak.Pointer[windowState]).Value()
	}
	return nil
}

// Observe registers a dependency on in-place model changes.
func Observe(c *ui.Context) {
	if state := windowFor(c); state != nil {
		state.revision.Get(c)
	}
}

// Changed publishes an in-place model change to this window's root.
func Changed(c *ui.Context) {
	if state := windowFor(c); state != nil {
		state.revision.Notify()
	}
}
