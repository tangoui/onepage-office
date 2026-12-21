package shell

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tangoui/tango/sys/securestore"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
)

func TestAISettingsProviderLifecycle(t *testing.T) {
	d, s, keys := aiSettingsDriver(t, false)
	saveAISettingsShot(t, d, "ai-empty.png")
	aiClick(t, d, "ai.add")
	aiEnter(t, d, "ai.name", "Workstation")
	aiEnter(t, d, "ai.endpoint", "localhost:11434")
	aiEnter(t, d, "ai.model", "local-model")
	const key = "test-only-secret-not-in-settings"
	click(t, d, a11y.RoleTextbox, i18n.T("ai.key"))
	d.Type(key)
	d.Settle()
	aiClick(t, d, "ai.save")

	v := s.st.Settings().AI
	if len(v.Providers) != 1 || v.DefaultID != v.Providers[0].ID {
		t.Fatalf("first provider should be default: %+v", v)
	}
	first := v.Providers[0]
	if first.Endpoint != "http://localhost:11434/v1" || first.ContextTokens != 8192 || keys["ai-provider-"+first.ID] == "" {
		t.Fatalf("provider or key storage mismatch: %+v", first)
	}
	keyFromStore, err := s.aiServices.readKey(v, first)
	if err != nil || keyFromStore != key {
		t.Fatal("key was not available from secure storage")
	}
	data, err := os.ReadFile(filepath.Join(s.st.DataDir(), "settings.json"))
	if err != nil || strings.Contains(string(data), key) {
		t.Fatalf("could not verify secret-free settings: %v", err)
	}
	if node, ok := d.A11yFind(a11y.RoleTextbox, i18n.T("ai.key")); ok && strings.Contains(node.Value, key) {
		t.Fatal("saved key is exposed in accessibility tree")
	}

	aiClick(t, d, "ai.add")
	aiEnter(t, d, "ai.name", "Remote")
	aiEnter(t, d, "ai.endpoint", "https://example.test")
	aiEnter(t, d, "ai.model", "remote-model")
	aiClick(t, d, "ai.save")
	aiClick(t, d, "ai.makeDefault")
	saveAISettingsShot(t, d, "ai-services.png")
	aiClick(t, d, "ai.test")
	aiWaitText(t, d, i18n.T("ai.remoteConsent", "endpoint", "https://example.test/v1"))
	saveAISettingsShot(t, d, "ai-remote-consent.png")
	aiClick(t, d, "ai.cancel")
	aiEnter(t, d, "ai.model", "updated")
	aiClick(t, d, "ai.save")
	reopened, warnings := store.Open(s.st.DataDir())
	v = reopened.Settings().AI
	if len(warnings) != 0 || len(v.Providers) != 2 || v.DefaultID != v.Providers[1].ID ||
		v.Providers[1].Model != "updated" || len(v.TrustedIDs) != 0 {
		t.Fatalf("edited providers = %+v, %v", v, warnings)
	}
	aiClick(t, d, "ai.delete")
	aiClick(t, d, "ai.confirmDelete")
	aiClick(t, d, "ai.delete")
	aiClick(t, d, "ai.confirmDelete")
	if v := s.st.Settings().AI; len(v.Providers) != 0 || v.DefaultID != "" || len(keys) != 0 {
		t.Fatalf("delete did not clear providers, default and key: %+v", v)
	}
}

func TestAISettingsTestsConnectionAndLoadsModels(t *testing.T) {
	var deny atomic.Bool
	var stall atomic.Bool
	started := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"listed-model"}]}`)
		case "/v1/chat/completions":
			io.Copy(io.Discard, r.Body)
			if stall.Load() {
				started <- struct{}{}
				<-r.Context().Done()
				canceled <- struct{}{}
				return
			}
			if deny.Load() {
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, `{"error":{"message":"refused"}}`)
				return
			}
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	d, s, _ := aiSettingsDriver(t, false)
	window, closeWindow := context.WithCancel(t.Context())
	defer closeWindow()
	s.aiServices.window = window
	aiClick(t, d, "ai.add")
	aiEnter(t, d, "ai.name", "Test")
	aiEnter(t, d, "ai.endpoint", server.URL)
	aiClick(t, d, "ai.models")
	aiWaitText(t, d, i18n.T("ai.modelsReady"))
	click(t, d, a11y.RoleCombobox, i18n.T("ai.modelList"))
	click(t, d, a11y.RoleOption, "listed-model")
	if n, ok := d.A11yFind(a11y.RoleTextbox, i18n.T("ai.model")); !ok || n.Value != "listed-model" {
		t.Fatal("selected model was not copied to the draft")
	}
	aiClick(t, d, "ai.test")
	aiWaitText(t, d, "OK")
	saveAISettingsShot(t, d, "ai-test-success.png")
	deny.Store(true)
	aiClick(t, d, "ai.test")
	aiWaitText(t, d, i18n.T("ai.errorAuth"))
	aiWaitText(t, d, "refused")
	saveAISettingsShot(t, d, "ai-test-error.png")
	stall.Store(true)
	aiClick(t, d, "ai.test")
	aiWaitText(t, d, i18n.T("ai.testing"))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("probe never reached the server")
	}
	aiClick(t, d, "ai.cancel")
	aiWaitText(t, d, i18n.T("ai.canceled"))
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("cancel did not stop the HTTP request")
	}
	aiClick(t, d, "ai.test")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("second probe never reached the server")
	}
	closeWindow()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("window close did not stop the HTTP request")
	}

}

func TestAISettingsChangedEndpointCannotReuseAnOldKey(t *testing.T) {
	authorization := make(chan string, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization <- r.Header.Get("Authorization")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"New endpoint\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer target.Close()
	d, s, _ := aiSettingsDriver(t, false)
	aiClick(t, d, "ai.add")
	aiEnter(t, d, "ai.name", "Switchable service")
	aiEnter(t, d, "ai.endpoint", "localhost:11434")
	aiEnter(t, d, "ai.model", "test")
	click(t, d, a11y.RoleTextbox, i18n.T("ai.key"))
	d.Type("test-old-endpoint-key")
	d.Settle()
	aiClick(t, d, "ai.save")

	id := s.st.Settings().AI.DefaultID
	if err := s.st.UpdateAI(func(v *store.AISettings) error {
		v.TrustedIDs = []string{id}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	get := s.aiServices.getKey
	s.aiServices.getKey = func(string) (string, error) { return "", securestore.ErrUnsupported }
	aiEnter(t, d, "ai.endpoint", target.URL)
	aiClick(t, d, "ai.save")
	aiWaitText(t, d, i18n.T("ai.errorKey"))
	if v := s.st.Settings().AI; v.Providers[0].Endpoint != "http://localhost:11434/v1" || len(v.TrustedIDs) != 1 {
		t.Fatalf("failed key removal changed settings: %+v", v)
	}
	s.aiServices.getKey = get
	aiClick(t, d, "ai.save")
	v := s.st.Settings().AI
	if len(v.TrustedIDs) != 0 || v.DefaultID != id || v.Providers[0].Endpoint != target.URL+"/v1" {
		t.Fatalf("changed provider = %+v", v)
	}

	aiClick(t, d, "ai.test")
	aiWaitText(t, d, "New endpoint")
	if value := <-authorization; value != "" {
		t.Fatal("new endpoint received the old endpoint’s API key")
	}
}

func TestAISettingsDraftKeyDoesNotFollowAddress(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("probe sent a key entered for another address")
		}
		io.WriteString(w, `{"data":[{"id":"available"}]}`)
	}))
	defer target.Close()
	d, s, keys := aiSettingsDriver(t, false)
	aiClick(t, d, "ai.add")
	aiEnter(t, d, "ai.name", "Change address")
	aiEnter(t, d, "ai.endpoint", "localhost:11434")
	aiEnter(t, d, "ai.model", "test")
	click(t, d, a11y.RoleTextbox, i18n.T("ai.key"))
	d.Type("test-old-draft-key")
	d.Settle()

	aiEnter(t, d, "ai.endpoint", target.URL)
	aiClick(t, d, "ai.models")
	aiWaitText(t, d, i18n.T("ai.modelsReady"))
	aiClick(t, d, "ai.save")
	if len(s.st.Settings().AI.Providers) != 1 || len(keys) != 0 {
		t.Fatal("saving the changed address retained the old draft key")
	}
}

func TestAISettingsCancelWhileReadingKey(t *testing.T) {
	d, s, _ := aiSettingsDriver(t, false)
	aiClick(t, d, "ai.add")
	aiEnter(t, d, "ai.name", "Delayed credential")
	aiEnter(t, d, "ai.endpoint", "localhost:11434")
	aiEnter(t, d, "ai.model", "test")
	click(t, d, a11y.RoleTextbox, i18n.T("ai.key"))
	d.Type("test-delayed-key")
	d.Settle()
	aiClick(t, d, "ai.save")
	get := s.aiServices.getKey
	started, release := make(chan struct{}), make(chan struct{})
	var once atomic.Bool
	unblock := func() {
		if once.CompareAndSwap(false, true) {
			close(release)
		}
	}
	defer unblock()
	s.aiServices.getKey = func(name string) (string, error) {
		close(started)
		select {
		case <-release:
		case <-time.After(time.Second):
		}
		return get(name)
	}
	aiClick(t, d, "ai.models")
	aiWaitText(t, d, i18n.T("ai.fetching"))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("probe never started reading the key")
	}
	aiClick(t, d, "ai.cancel")
	aiWaitText(t, d, i18n.T("ai.canceled"))
	unblock()
}

func TestAISettingsReadOnlyUnderPolicy(t *testing.T) {
	d, s, _ := aiSettingsDriver(t, true)
	aiWaitText(t, d, i18n.T("ai.managed"))
	saveAISettingsShot(t, d, "ai-managed.png")
	for _, key := range []string{"ai.add", "ai.save", "ai.delete", "ai.makeDefault", "ai.test", "ai.models"} {
		if node, found := d.A11yFind(a11y.RoleButton, i18n.T(key)); found && node.States&a11y.Disabled == 0 {
			t.Errorf("%s can be activated while AI is disabled", key)
		}
	}
	if _, found := d.A11yFind(a11y.RoleLink, i18n.T("ai.ollamaLink")); found {
		t.Error("installation link is available under policy")
	}
	v := s.st.Settings().AI
	if len(v.Providers) != 1 || v.DefaultID != "managed" {
		t.Fatalf("policy changed existing settings: %+v", v)
	}
}

func aiSettingsDriver(t *testing.T, locked bool) (*ui.Driver, *Shell, map[string]string) {
	t.Helper()
	previous := i18n.Locale()
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale(previous) })
	s := newTestShell(t, kind.Home)
	if locked {
		dir := s.st.DataDir()
		if err := s.st.UpdateAI(func(v *store.AISettings) error {
			v.Providers = []ai.Provider{{ID: "managed", Name: "Managed", Endpoint: "http://localhost:11434/v1", Model: "model", ContextTokens: 8192}}
			v.DefaultID = "managed"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		s.st, _ = store.OpenWithPolicy(dir, policy.Rules{DisableAI: true})
	}
	keys := make(map[string]string)
	s.aiServices = aiSettingsServices{
		getKey: func(name string) (string, error) {
			if key, ok := keys[name]; ok {
				return key, nil
			}
			return "", securestore.ErrNotFound
		},
		setKey:  func(name, key string) error { keys[name] = key; return nil },
		delKey:  func(name string) error { delete(keys, name); return nil },
		openURL: func() error { return nil },
	}
	s.openSettings(0)
	d := driverFor(s)
	aiClick(t, d, "ai.tab")
	t.Cleanup(s.aiSettings.reset)
	return d, s, keys
}

func aiClick(t *testing.T, d clickDriver, key string) {
	t.Helper()
	click(t, d, a11y.RoleButton, i18n.T(key))
}

func aiEnter(t *testing.T, d *ui.Driver, key, value string) {
	t.Helper()
	if err := d.A11yPerform(a11y.RoleTextbox, i18n.T(key), a11y.SetValue, value); err != nil {
		t.Fatal(err)
	}
	d.Settle()
}

func aiWaitText(t *testing.T, d *ui.Driver, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		d.Advance(55 * time.Millisecond)
		d.Frame()
		if _, found := d.FindText(want); found {
			return
		}
		time.Sleep(8 * time.Millisecond)
	}
	t.Fatalf("never saw text %q", want)
}

func saveAISettingsShot(t *testing.T, d *ui.Driver, name string) {
	t.Helper()
	if dir := os.Getenv("ONEPAGE_AI_SHOTS_DIR"); dir != "" {
		if err := d.SavePNG(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}
