package policy

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

func Load() (Rules, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Policies\OnePage Office`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return Rules{}, nil
	}
	if err != nil {
		return Rules{}, err
	}
	defer k.Close()
	var readErr error
	disabled := func(key string) bool {
		val, _, err := k.GetIntegerValue(key)
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			readErr = errors.Join(readErr, err)
		}
		return val != 0
	}
	text := func(key string) string {
		value, _, err := k.GetStringValue(key)
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			readErr = errors.Join(readErr, err)
		}
		return value
	}
	rules, err := (Rules{
		DisableAutoUpdate: disabled("DisableAutoUpdate"), DisableMacros: disabled("DisableMacros"),
		DisableTranslation: disabled("DisableTranslation"), DisablePlugins: disabled("DisablePlugins"),
		DisableAI:         disabled("DisableAI"),
		DefaultSaveFormat: text("DefaultSaveFormat"), Language: text("Language"),
	}).validate()
	return rules, errors.Join(readErr, err)
}
