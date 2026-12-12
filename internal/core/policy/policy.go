// Package policy reads administrator-managed local settings.
package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

const (
	OfficeOpenXML = "ooxml"
	OpenDocument  = "opendocument"
)

type Rules struct {
	DisableAutoUpdate  bool
	DisableMacros      bool
	DisableTranslation bool
	DisableAI          bool
	DisablePlugins     bool
	DefaultSaveFormat  string
	Language           string
}

func parse(data []byte) (Rules, error) {
	var r Rules
	if err := json.Unmarshal(data, &r); err != nil {
		return Rules{}, err
	}
	return r.validate()
}

func (r Rules) validate() (Rules, error) {
	var err error
	switch r.DefaultSaveFormat {
	case "", OfficeOpenXML, OpenDocument:
	default:
		err = fmt.Errorf("unsupported policy DefaultSaveFormat %q", r.DefaultSaveFormat)
		r.DefaultSaveFormat = ""
	}
	switch r.Language {
	case "", "zh-CN", "zh-TW", "en", "ja", "ko":
	default:
		err = errors.Join(err, fmt.Errorf("unsupported policy Language %q", r.Language))
		r.Language = ""
	}
	return r, err
}

func readFile(path string) (Rules, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Rules{}, nil
	}
	if err != nil {
		return Rules{}, err
	}
	return parse(data)
}
