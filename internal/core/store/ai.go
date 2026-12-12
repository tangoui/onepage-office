package store

import (
	"errors"
	"slices"

	"onepage-office/internal/core/ai"
)

type AISettings struct {
	Providers  []ai.Provider `json:",omitempty"`
	DefaultID  string        `json:",omitempty"`
	TrustedIDs []string      `json:",omitempty"`
	// CredentialIDs records which providers have a key in the system credential store.
	CredentialIDs []string `json:",omitempty"`
}

func (v AISettings) clone() AISettings {
	v.Providers = slices.Clone(v.Providers)
	v.TrustedIDs = slices.Clone(v.TrustedIDs)
	v.CredentialIDs = slices.Clone(v.CredentialIDs)
	return v
}

var ErrAIDisabled = errors.New("AI is disabled by administrator policy")

// UpdateAI persists a modification of the latest AI settings. The callback
// runs under the store lock and must not call other Store methods.
func (s *Store) UpdateAI(update func(*AISettings) error) error {
	if s.policy.DisableAI {
		return ErrAIDisabled
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	value := s.settings
	value.AI = value.AI.clone()
	if err := update(&value.AI); err != nil {
		return err
	}
	if err := s.save("settings.json", value); err != nil {
		return err
	}
	s.settings.AI = value.AI.clone()
	return nil
}
