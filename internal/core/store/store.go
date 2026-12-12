package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tangoui/tango/service/paths"

	"onepage-office/internal/core/appinfo"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/policy"
)

const maxRecents = 50

type Recent struct {
	Path    string
	Kind    kind.Kind
	Opened  time.Time
	Starred bool
	Missing bool `json:"-"`
}

type Settings struct {
	AI                      AISettings `json:",omitzero"`
	Theme                   string
	Chrome                  string
	HistoryLimitMB          int
	DefaultSaveFormat       string `json:",omitempty"`
	OpenLastFile            bool   `json:",omitempty"`
	InterfaceFontSize       int    `json:",omitempty"`
	RibbonIconsOnly         bool   `json:",omitempty"`
	DisableAutoBackup       bool   `json:",omitempty"`
	BackupMinutes           int    `json:",omitempty"`
	BackupDirectory         string `json:",omitempty"`
	DisableLiveSpelling     bool   `json:",omitempty"`
	DisableChineseQuotes    bool   `json:",omitempty"`
	DisableAutoLists        bool   `json:",omitempty"`
	Locale                  string `json:",omitempty"` // An empty value follows the system language.
	TranslationURL          string `json:",omitempty"`
	ScreenRecordingMinutes  int    `json:",omitempty"`
	ScreenRecordingShortcut string `json:",omitempty"`
	UserDisableMacros       bool   `json:",omitempty"`
}

func (v Settings) BackupInterval() time.Duration {
	return time.Duration(max(1, v.BackupMinutes)) * time.Minute
}

func (v Settings) ScreenRecordingLimit() time.Duration {
	if v.ScreenRecordingMinutes == 0 {
		return time.Hour
	}
	return time.Duration(v.ScreenRecordingMinutes) * time.Minute
}

func (v Settings) ScreenStopShortcut() string {
	if v.ScreenRecordingShortcut == "" {
		return "Ctrl+Shift+F10"
	}
	return v.ScreenRecordingShortcut
}

type Store struct {
	mu       sync.Mutex
	dir      string
	recent   []Recent
	settings Settings
	policy   policy.Rules
}

func Open(dir string) (*Store, []error) {
	return OpenWithPolicy(dir, policy.Rules{})
}

func OpenWithPolicy(dir string, rules policy.Rules) (*Store, []error) {
	s := &Store{dir: dir, policy: rules, settings: Settings{Theme: "system", Chrome: "auto"}}
	var warnings []error
	if s.dir == "" {
		s.dir = os.Getenv("ONEPAGE_DATA_DIR")
	}
	if s.dir == "" {
		path, err := paths.Data(appinfo.ID)
		if err != nil {
			return s, []error{err}
		}
		s.dir = path
	}

	var settings Settings
	if loaded, warning := s.load("settings.json", &settings, func() bool {
		if settings.Theme == "" {
			settings.Theme = "system"
		}
		if settings.Chrome == "" {
			settings.Chrome = "auto"
		}
		return settings.valid()
	}); warning != nil {
		warnings = append(warnings, warning)
	} else if loaded {
		s.settings = settings
	}

	var recent []Recent
	if loaded, warning := s.load("recent.json", &recent, nil); warning != nil {
		warnings = append(warnings, warning)
	} else if loaded {
		s.recent = recent[:min(len(recent), maxRecents)]
	}
	return s, warnings
}

func (s *Store) load(name string, out any, valid func() bool) (bool, error) {
	path := filepath.Join(s.dir, name)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("读取 %s：%w", name, err)
	}
	err = json.Unmarshal(b, out)
	if err == nil && (valid == nil || valid()) {
		return true, nil
	}
	if err == nil {
		err = errors.New("包含不支持的设置")
	}
	if backupErr := os.Rename(path, path+".bak"); backupErr != nil {
		return false, fmt.Errorf("%s 已损坏，备份失败：%w", name, errors.Join(err, backupErr))
	}
	return false, fmt.Errorf("%s 已损坏，已备份到 %s.bak：%w", name, name, err)
}

func (s *Store) DataDir() string { return s.dir }

func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	value := s.settings
	value.AI = value.AI.clone()
	if s.policy.Language != "" {
		value.Locale = s.policy.Language
	}
	if s.policy.DefaultSaveFormat != "" {
		value.DefaultSaveFormat = s.policy.DefaultSaveFormat
	}
	return value
}

func (s *Store) Policy() policy.Rules { return s.policy }

func (v Settings) valid() bool {
	return v.HistoryLimitMB >= 0 && v.HistoryLimitMB <= 100000 &&
		(v.DefaultSaveFormat == "" || v.DefaultSaveFormat == policy.OfficeOpenXML || v.DefaultSaveFormat == policy.OpenDocument) &&
		(v.InterfaceFontSize == 0 || v.InterfaceFontSize == 12 || v.InterfaceFontSize == 14 || v.InterfaceFontSize == 16) &&
		(v.BackupMinutes == 0 || v.BackupMinutes == 1 || v.BackupMinutes == 5 || v.BackupMinutes == 10 || v.BackupMinutes == 15) &&
		(v.BackupDirectory == "" || filepath.IsAbs(v.BackupDirectory)) &&
		v.ScreenRecordingMinutes >= 0 && v.ScreenRecordingMinutes <= MaxScreenRecordingMinutes &&
		(v.Theme == "system" || v.Theme == "light" || v.Theme == "dark" || v.Theme == "highContrast") &&
		(v.Chrome == "auto" || v.Chrome == "mac" || v.Chrome == "win")
}

const MaxScreenRecordingMinutes = 1440

func (s *Store) SaveSettings(v Settings) error {
	if !v.valid() {
		return errors.New("包含不支持的设置")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.policy.Language != "" {
		v.Locale = s.settings.Locale
	}
	if s.policy.DefaultSaveFormat != "" {
		v.DefaultSaveFormat = s.settings.DefaultSaveFormat
	}
	v.AI = s.settings.AI // AI edits use UpdateAI so stale preference snapshots cannot overwrite them.
	s.settings = v       // Appearance changes in memory even when storage is unavailable.
	return s.save("settings.json", v)
}

func (s *Store) AddRecent(path string) error {
	k, ok := kind.FromPath(path)
	if !ok {
		return nil
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := Recent{Path: path, Kind: k, Opened: time.Now()}
	if i := s.index(path); i >= 0 {
		r.Starred = s.recent[i].Starred
		s.recent = slices.Delete(s.recent, i, i+1)
	}
	s.recent = slices.Insert(s.recent, 0, r)
	s.recent = s.recent[:min(len(s.recent), maxRecents)]
	return s.save("recent.json", s.recent)
}

func (s *Store) Recents(filter kind.Kind) []Recent {
	s.mu.Lock()
	recent := slices.Clone(s.recent)
	s.mu.Unlock()
	var result []Recent
	for _, item := range recent {
		if filter != kind.Home && item.Kind != filter {
			continue
		}
		info, err := os.Stat(item.Path)
		item.Missing = errors.Is(err, os.ErrNotExist) || err == nil && info.IsDir()
		result = append(result, item)
	}
	return result
}

func (s *Store) RemoveRecent(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(path); i >= 0 {
		s.recent = slices.Delete(s.recent, i, i+1)
		return s.save("recent.json", s.recent)
	}
	return nil
}

func (s *Store) SetStarred(path string, v bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(path); i >= 0 {
		s.recent[i].Starred = v
		return s.save("recent.json", s.recent)
	}
	return nil
}

func (s *Store) index(path string) int {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	return slices.IndexFunc(s.recent, func(item Recent) bool {
		return item.Path == path || runtime.GOOS == "windows" && strings.EqualFold(item.Path, path)
	})
}

func (s *Store) save(name string, value any) error {
	if s.dir == "" {
		return errors.New("本地存储目录不可用")
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(s.dir, "."+name+".*")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(value)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, name))
}
