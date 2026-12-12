package policy

import (
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
)

func Load() (Rules, error) {
	const directory = "/Library/Managed Preferences"
	const domain = "com.onepage.office.plist"
	machine, err := readPlist(filepath.Join(directory, domain))
	account, userErr := user.Current()
	if userErr != nil {
		return machine, err
	}
	current, userErr := readPlist(filepath.Join(directory, account.Username, domain))
	machine.DisableAutoUpdate = machine.DisableAutoUpdate || current.DisableAutoUpdate
	machine.DisableMacros = machine.DisableMacros || current.DisableMacros
	machine.DisableTranslation = machine.DisableTranslation || current.DisableTranslation
	machine.DisableAI = machine.DisableAI || current.DisableAI
	machine.DisablePlugins = machine.DisablePlugins || current.DisablePlugins
	if machine.DefaultSaveFormat == "" {
		machine.DefaultSaveFormat = current.DefaultSaveFormat
	}
	if machine.Language == "" {
		machine.Language = current.Language
	}
	return machine, errors.Join(err, userErr)
}

func readPlist(path string) (Rules, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return Rules{}, nil
	} else if err != nil {
		return Rules{}, err
	}
	data, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		return Rules{}, err
	}
	return parse(data)
}
