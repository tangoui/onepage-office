// Package ai calls user-configured OpenAI-compatible services.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultContextTokens = 8192
	connectTimeout       = 10 * time.Second
	idleTimeout          = 60 * time.Second
	maxModelsBody        = 2 << 20
)

type Provider struct {
	ID, Name, Kind string // Kind is "ollama", "lmstudio", or "openai".
	Endpoint       string // OpenAI-compatible base URL ending in /v1.
	Model          string
	ContextTokens  int
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Request struct {
	Messages    []Message
	Temperature float32 // Zero uses the default temperature of 0.3.
	MaxTokens   int
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type Client struct {
	Provider Provider
	APIKey   string
	HTTP     *http.Client
}

var (
	ErrUnconfigured = errors.New("AI service is not configured")
	ErrAuth         = errors.New("AI service authentication failed")
	ErrModel        = errors.New("AI model is unavailable")
	ErrNetwork      = errors.New("AI service connection failed or timed out")
	ErrService      = errors.New("AI service returned an error")
	ErrProtocol     = errors.New("AI service returned an incomplete or invalid response")
	ErrRequest      = errors.New("invalid AI request")
)

// ServiceError exposes bounded, redacted service detail for explicit display.
type ServiceError struct {
	StatusCode int
	Detail     string
	cause      error
}

func (e *ServiceError) Error() string {
	if e.StatusCode == 0 {
		return e.cause.Error()
	}
	return fmt.Sprintf("%s (HTTP %d)", e.cause, e.StatusCode)
}

func (e *ServiceError) Unwrap() error { return e.cause }

var defaultTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}).DialContext,
	ForceAttemptHTTP2:     true,
	TLSHandshakeTimeout:   connectTimeout,
	ResponseHeaderTimeout: idleTimeout,
	IdleConnTimeout:       90 * time.Second,
}

func (c Client) do(ctx context.Context, method, suffix string, body []byte) (*http.Response, error) {
	endpoint, err := NormalizeEndpoint(c.Provider.Endpoint)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint+suffix, bytes.NewReader(body))
	if err != nil {
		return nil, ErrEndpoint
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	client := http.Client{Transport: defaultTransport}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	// A redirect could send the request or credentials to an unconfirmed host.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return nil, responseError(ctx)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if ctx.Err() != nil {
			return nil, responseError(ctx)
		}
		var payload struct {
			Error *errorMessage `json:"error"`
		}
		detail := string(data)
		if json.Unmarshal(data, &payload) == nil && payload.Error != nil {
			detail = payload.Error.Message
		}
		return nil, c.serviceError(response.StatusCode, detail)
	}
	return response, nil
}

func responseError(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), ErrNetwork) {
		return ErrNetwork
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.Join(ErrNetwork, context.DeadlineExceeded)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrNetwork
}

type errorMessage struct {
	Message string `json:"message"`
}

func (c Client) serviceError(status int, detail string) error {
	detail = strings.TrimSpace(c.redact(detail))
	cause := ErrService
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		cause = ErrAuth
	case (status == http.StatusBadRequest || status == http.StatusNotFound) && strings.Contains(strings.ToLower(detail), "model"):
		cause = ErrModel
	}
	runes := []rune(detail)
	return &ServiceError{StatusCode: status, Detail: string(runes[:min(len(runes), 300)]), cause: cause}
}

func (c Client) redact(value string) string {
	if c.APIKey == "" {
		return value
	}
	encoded, _ := json.Marshal(c.APIKey)
	for _, secret := range []string{c.APIKey, url.QueryEscape(c.APIKey), url.PathEscape(c.APIKey), string(encoded[1 : len(encoded)-1])} {
		value = strings.ReplaceAll(value, secret, "[redacted]")
	}
	return value
}

// Models lists available model IDs in the order reported by the service.
func (c Client) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, idleTimeout)
	defer cancel()
	response, err := c.do(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxModelsBody+1))
	if err != nil {
		return nil, responseError(ctx)
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Error *errorMessage `json:"error"`
	}
	if len(body) > maxModelsBody || json.Unmarshal(body, &payload) != nil {
		return nil, ErrProtocol
	}
	if payload.Error != nil {
		return nil, c.serviceError(0, payload.Error.Message)
	}
	if payload.Data == nil {
		return nil, ErrProtocol
	}
	models := make([]string, 0, len(payload.Data))
	seen := make(map[string]bool, len(payload.Data))
	for _, model := range payload.Data {
		id := strings.TrimSpace(model.ID)
		if id != "" && !seen[id] && c.redact(id) == id {
			seen[id] = true
			models = append(models, id)
		}
	}
	return models, nil
}
