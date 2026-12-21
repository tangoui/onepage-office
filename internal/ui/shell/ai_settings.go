package shell

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tangoui/tango/ui"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/securestore"
	systemshell "github.com/tangoui/tango/sys/shell"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/store"
)

const aiSettingsTimeout = 20 * time.Second

var (
	errAIKey   = errors.New("AI key could not be accessed")
	errAIStale = errors.New("AI service has changed")
)

type aiSettingsServices struct {
	window  context.Context
	getKey  func(string) (string, error)
	setKey  func(string, string) error
	delKey  func(string) error
	openURL func() error
}

func (s *Shell) bindAISettings(app *tango.App, surface *tango.Surface) {
	ctx, cancel := context.WithCancel(context.Background())
	surface.OnClosed(cancel)
	s.aiServices = aiSettingsServices{
		window:  ctx,
		getKey:  func(name string) (string, error) { return securestore.GetString(app, name) },
		setKey:  func(name, key string) error { return securestore.SetString(app, name, key) },
		delKey:  func(name string) error { return securestore.Delete(app, name) },
		openURL: func() error { return systemshell.OpenURL(app, "https://ollama.com/") },
	}
}

type aiProviderForm struct {
	provider ai.Provider
	tokens   string
	key      string
	clearKey bool
}

type aiProviderDraft struct {
	original ai.Provider
	form     *ui.Signal[aiProviderForm]
}

func (d *aiProviderDraft) providerSignal() *ui.Signal[ai.Provider] {
	return ui.Field(d.form, func(v *aiProviderForm) *ai.Provider { return &v.provider })
}

func (d *aiProviderDraft) clearKeySignal() *ui.Signal[bool] {
	return ui.Field(d.form, func(v *aiProviderForm) *bool { return &v.clearKey })
}

func (d *aiProviderDraft) keySignal() *ui.Signal[string] {
	return ui.Field(d.form, func(v *aiProviderForm) *string { return &v.key })
}

func (d *aiProviderDraft) tokensSignal() *ui.Signal[string] {
	return ui.Field(d.form, func(v *aiProviderForm) *string { return &v.tokens })
}

type aiSettingsState struct {
	draft    *aiProviderDraft
	deleting bool
	consent  string
	pending  aiProbe
	active   *aiProbeTask
	models   []string
	status   string
	detail   string
	elapsed  string
}

type aiProbe string

const (
	aiFetchModels aiProbe = "ai.fetching"
	aiTestModel   aiProbe = "ai.testing"
)

type aiProbeTask struct {
	kind   aiProbe
	cancel context.CancelFunc
	done   *ui.Signal[*aiProbeResult]
}

type aiProbeResult struct {
	models  []string
	reply   string
	elapsed time.Duration
	err     error
}

func (d *aiSettingsState) stop() {
	if d.active != nil {
		d.active.cancel()
		d.active = nil
	}
}

func (d *aiSettingsState) reset() {
	d.stop()
	*d = aiSettingsState{}
}

func (d *aiSettingsState) selectProvider(p ai.Provider) {
	d.reset()
	form := aiProviderForm{provider: p, tokens: strconv.Itoa(p.ContextTokens)}
	if p.ContextTokens == 0 {
		form.tokens = strconv.Itoa(ai.DefaultContextTokens)
	}
	if p.ID == "" {
		form.provider.Kind = "openai"
	}
	d.draft = &aiProviderDraft{original: p, form: ui.NewSignal(form)}
}

func aiProviderIndex(v *store.AISettings, id string) int {
	return slices.IndexFunc(v.Providers, func(p ai.Provider) bool { return p.ID == id })
}

func aiDefaultProvider(v store.AISettings) ai.Provider {
	if i := aiProviderIndex(&v, v.DefaultID); i >= 0 {
		return v.Providers[i]
	}
	if len(v.Providers) > 0 {
		return v.Providers[0]
	}
	return ai.Provider{}
}

func aiKeyName(id string) string { return "ai-provider-" + id }

// Binding the credential to the endpoint prevents a stale key from being
// sent after an address change, even if the keychain was temporarily offline.
type aiCredential struct {
	Endpoint string
	Key      string
}

func (a aiSettingsServices) readCredential(id string) (aiCredential, error) {
	var credential aiCredential
	if id == "" || a.getKey == nil {
		return credential, errAIKey
	}
	value, err := a.getKey(aiKeyName(id))
	if errors.Is(err, securestore.ErrNotFound) {
		return credential, nil
	}
	if err != nil || json.Unmarshal([]byte(value), &credential) != nil {
		return aiCredential{}, errAIKey
	}
	return credential, nil
}

func (a aiSettingsServices) readKey(settings store.AISettings, p ai.Provider) (string, error) {
	if !slices.Contains(settings.CredentialIDs, p.ID) {
		return "", nil
	}
	credential, err := a.readCredential(p.ID)
	if err != nil || credential.Endpoint != p.Endpoint || credential.Key == "" {
		return "", errAIKey
	}
	return credential.Key, nil
}

func (a aiSettingsServices) writeCredential(id string, credential aiCredential) error {
	var err error
	switch {
	case credential.Key != "" && a.setKey != nil:
		value, marshalErr := json.Marshal(credential)
		if marshalErr != nil {
			return errAIKey
		}
		err = a.setKey(aiKeyName(id), string(value))
	case credential.Key == "" && a.delKey != nil:
		err = a.delKey(aiKeyName(id))
	default:
		return errAIKey
	}
	if err != nil && !(credential.Key == "" && errors.Is(err, securestore.ErrNotFound)) {
		return errAIKey
	}
	return nil
}

func (s *Shell) saveAIProvider() {
	d := &s.aiSettings
	draft := d.draft
	p := draft.providerSignal().Peek()
	p.Name = strings.TrimSpace(p.Name)
	p.Model = strings.TrimSpace(p.Model)
	if p.Name == "" {
		d.status = "ai.errorName"
		return
	}
	endpoint, err := ai.NormalizeEndpoint(p.Endpoint)
	if err != nil {
		d.status = "ai.errorEndpoint"
		return
	}
	p.Endpoint = endpoint
	if p.Model == "" {
		d.status = "ai.errorModel"
		return
	}
	p.ContextTokens, err = strconv.Atoi(strings.TrimSpace(draft.tokensSignal().Peek()))
	if err != nil || p.ContextTokens < 1 {
		d.status = "ai.errorTokens"
		return
	}
	if p.ID == "" {
		p.ID = rand.Text()
	}
	endpointChanged := draft.original.ID != "" && draft.original.Endpoint != p.Endpoint
	updateKey := draft.keySignal().Peek() != "" || draft.clearKeySignal().Peek() || endpointChanged
	err = s.updateAIProvider(draft.original, func(v *store.AISettings, index int) {
		if index < 0 {
			v.Providers = append(v.Providers, p)
		} else {
			v.Providers[index] = p
		}
		if v.DefaultID == "" {
			v.DefaultID = p.ID
		}
		if endpointChanged {
			v.TrustedIDs = slices.DeleteFunc(v.TrustedIDs, func(id string) bool { return id == p.ID })
		}
	}, p.ID, aiCredential{Endpoint: p.Endpoint, Key: strings.TrimSpace(draft.keySignal().Peek())}, updateKey)
	if err != nil {
		d.status = aiSaveError(err)
		return
	}
	d.selectProvider(p)
	d.status = "ai.saved"
}

func (s *Shell) deleteAIProvider() {
	d := &s.aiSettings
	p := d.draft.original
	err := s.updateAIProvider(p, func(v *store.AISettings, index int) {
		v.Providers = slices.Delete(v.Providers, index, index+1)
		v.TrustedIDs = slices.DeleteFunc(v.TrustedIDs, func(id string) bool { return id == p.ID })
		if v.DefaultID == p.ID {
			v.DefaultID = aiDefaultProvider(*v).ID
		}
	}, p.ID, aiCredential{}, true)
	if err != nil {
		d.deleting = false
		d.status = aiSaveError(err)
		return
	}
	d.reset()
	d.status = "ai.deleted"
}

func (s *Shell) setDefaultAIProvider() {
	d := &s.aiSettings
	p := d.draft.original
	err := s.updateAIProvider(p, func(v *store.AISettings, _ int) {
		v.DefaultID = p.ID
	}, "", aiCredential{}, false)
	d.status = "ai.saved"
	if err != nil {
		d.status = aiSaveError(err)
	}
}

// Serialize updates across windows through credential rollback.
var aiCredentialWrites sync.Mutex

func (s *Shell) updateAIProvider(original ai.Provider, update func(*store.AISettings, int), id string, credential aiCredential, updateKey bool) error {
	aiCredentialWrites.Lock()
	defer aiCredentialWrites.Unlock()
	var previous aiCredential
	keyChanged := false
	err := s.st.UpdateAI(func(v *store.AISettings) error {
		index := aiProviderIndex(v, original.ID)
		if original.ID != "" && (index < 0 || v.Providers[index] != original) {
			return errAIStale
		}
		if updateKey {
			hasKey := slices.Contains(v.CredentialIDs, id)
			if hasKey {
				var err error
				previous, err = s.aiServices.readCredential(id)
				if err != nil {
					return err
				}
			}
			if previous.Key != credential.Key || credential.Key != "" && previous.Endpoint != credential.Endpoint {
				if err := s.aiServices.writeCredential(id, credential); err != nil {
					return err
				}
				keyChanged = true
			}
			if credential.Key != "" && !hasKey {
				v.CredentialIDs = append(v.CredentialIDs, id)
			}
			if credential.Key == "" && hasKey {
				v.CredentialIDs = slices.DeleteFunc(v.CredentialIDs, func(keyID string) bool { return keyID == id })
			}
		}
		update(v, index)
		return nil
	})
	if err != nil && keyChanged {
		if s.aiServices.writeCredential(id, previous) != nil {
			return errAIKey
		}
	}
	return err
}

func aiSaveError(err error) string {
	switch {
	case errors.Is(err, errAIKey):
		return "ai.errorKey"
	case errors.Is(err, errAIStale):
		return "ai.errorStale"
	case errors.Is(err, store.ErrAIDisabled):
		return "ai.managed"
	default:
		return "ai.errorSave"
	}
}

func (s *Shell) startAIProbe(kind aiProbe, confirmed string) {
	d := &s.aiSettings
	if s.st.Policy().DisableAI || d.active != nil {
		return
	}
	d.status, d.detail, d.elapsed = "", "", ""
	p := d.draft.providerSignal().Peek()
	endpoint, err := ai.NormalizeEndpoint(p.Endpoint)
	if err != nil {
		d.status = "ai.errorEndpoint"
		return
	}
	p.Endpoint = endpoint
	p.Model = strings.TrimSpace(p.Model)
	if kind == aiTestModel && p.Model == "" {
		d.status = "ai.errorModel"
		return
	}
	if !ai.IsLocal(endpoint) && confirmed != endpoint {
		d.consent, d.pending = endpoint, kind
		return
	}
	d.consent, d.pending = "", ""
	key := strings.TrimSpace(d.draft.keySignal().Peek())
	v := s.st.Settings().AI
	useSavedKey := key == "" && !d.draft.clearKeySignal().Peek() && d.draft.original.ID != "" && d.draft.original.Endpoint == endpoint
	if useSavedKey {
		index := aiProviderIndex(&v, p.ID)
		if index < 0 || v.Providers[index].Endpoint != endpoint {
			d.status = "ai.errorStale"
			return
		}
	}
	if kind == aiFetchModels {
		d.models = nil
	}
	services := s.aiServices
	parent := services.window
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, aiSettingsTimeout)
	result := ui.NewSignal[*aiProbeResult](nil)
	d.active = &aiProbeTask{kind: kind, cancel: cancel, done: result}
	client := ai.Client{Provider: p, APIKey: key}
	go func() {
		defer cancel()
		if useSavedKey {
			var err error
			client.APIKey, err = services.readKey(v, p)
			if err != nil {
				result.Set(&aiProbeResult{err: err})
				return
			}
		}
		if err := ctx.Err(); err != nil {
			result.Set(&aiProbeResult{err: err})
			return
		}
		probe := runAIProbe(ctx, client, kind)
		result.Set(&probe)
	}()
}

func runAIProbe(ctx context.Context, client ai.Client, kind aiProbe) aiProbeResult {
	start := time.Now()
	var result aiProbeResult
	if kind == aiFetchModels {
		result.models, result.err = client.Models(ctx)
	} else {
		var reply strings.Builder
		_, result.err = client.Stream(ctx, ai.Request{
			Messages: []ai.Message{{Role: "user", Content: "Reply with OK."}}, MaxTokens: 32,
		}, func(delta string) {
			if reply.Len() < 4096 {
				reply.WriteString(delta[:min(len(delta), 4096-reply.Len())])
			}
		})
		answer := strings.ToValidUTF8(strings.TrimSpace(reply.String()), "")
		if client.APIKey != "" {
			answer = strings.ReplaceAll(answer, client.APIKey, "[redacted]")
		}
		runes := []rune(answer)
		result.reply = string(runes[:min(len(runes), 300)])
	}
	result.elapsed = time.Since(start)
	return result
}

func (d *aiSettingsState) applyProbe(kind aiProbe, result aiProbeResult) {
	if err := result.err; err != nil {
		switch {
		case errors.Is(err, errAIKey):
			d.status = "ai.errorKey"
		case errors.Is(err, ai.ErrAuth):
			d.status = "ai.errorAuth"
		case errors.Is(err, ai.ErrModel):
			d.status = "ai.errorModelService"
		case errors.Is(err, context.Canceled):
			d.status = "ai.canceled"
		case errors.Is(err, context.DeadlineExceeded):
			d.status = "ai.errorTimeout"
		case errors.Is(err, ai.ErrNetwork):
			d.status = "ai.errorNetwork"
		case errors.Is(err, ai.ErrProtocol):
			d.status = "ai.errorProtocol"
		default:
			d.status = "ai.errorService"
		}
		var serviceErr *ai.ServiceError
		if errors.As(err, &serviceErr) {
			d.detail = serviceErr.Detail
			if serviceErr.StatusCode != 0 {
				d.elapsed = fmt.Sprintf("HTTP %d", serviceErr.StatusCode)
			}
		}
		return
	}
	if kind == aiFetchModels {
		d.models = result.models
		d.status = "ai.modelsReady"
		if len(result.models) == 0 {
			d.status = "ai.modelsEmpty"
		}
		return
	}
	d.status, d.detail = "ai.testReady", result.reply
	d.elapsed = strconv.FormatInt(result.elapsed.Milliseconds(), 10)
	if d.elapsed == "0" {
		d.elapsed = "<1"
	}
}
