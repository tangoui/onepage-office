package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestNormalizeEndpoint(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		local     bool
	}{
		{" localhost ", "http://localhost:11434/v1", true},
		{"localhost:11434/v1/", "http://localhost:11434/v1", true},
		{"HTTP://LOCALHOST:1234/", "http://localhost:1234/v1", true},
		{"[::1]:1234", "http://[::1]:1234/v1", true},
		{"::1", "http://[::1]:11434/v1", true},
		{"127.0.0.2:1234", "http://127.0.0.2:1234/v1", true},
		{"example.test/gateway/", "https://example.test/gateway/v1", false},
		{"https://example.test/v1/chat/completions", "https://example.test/v1", false},
		{"http://10.1.2.3:1234/v1/models", "http://10.1.2.3:1234/v1", false},
		{"http://localhost.example.test/v1", "http://localhost.example.test/v1", false},
		{"http://0.0.0.0/v1", "http://0.0.0.0/v1", false},
		{"https://example.test/a%2Fb/v1", "https://example.test/a%2Fb/v1", false},
		{"", "", false},
		{"ftp://localhost/v1", "", false},
		{"http://user:password@localhost", "", false},
		{"https://example.test/?", "", false},
		{"https://example.test/#", "", false},
		{"https://example.test/#token", "", false},
		{"http://localhost:65536", "", false},
		{"http://localhost:", "", false},
		{"http://localhost/bad path", "", false},
		{"http://[not-an-ip]", "", false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := NormalizeEndpoint(tc.raw)
			if got != tc.want || (err == nil) != (tc.want != "") || IsLocal(got) != tc.local {
				t.Fatalf("endpoint = %q, %v, local = %v", got, err, IsLocal(got))
			}
		})
	}
}

func TestOpenAICompatibleServices(t *testing.T) {
	for _, service := range []struct {
		kind, model, key string
	}{
		{"openai", "custom-model", "test-bearer-secret"},
		{"ollama", "qwen2.5:3b", ""},
	} {
		t.Run(service.kind, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantAuth := ""
				if service.key != "" {
					wantAuth = "Bearer " + service.key
				}
				if r.Header.Get("Authorization") != wantAuth {
					t.Error("incorrect authorization header")
				}
				switch {
				case r.Method == "POST" && r.URL.Path == "/v1/chat/completions":
					var body struct {
						Model       string
						Messages    []Message
						Stream      bool
						Temperature float32
						MaxTokens   int `json:"max_tokens"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if body.Model != service.model || len(body.Messages) != 1 ||
						body.Messages[0] != (Message{Role: "user", Content: "Ping"}) ||
						!body.Stream || body.Temperature != .3 || body.MaxTokens != 16 {
						t.Errorf("unexpected request %+v", body)
					}
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, ": keepalive\r\n\r\ndata: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"\xe4")
					w.(http.Flusher).Flush()
					fmt.Fprint(w, "\xbd\xa0\"}}]}\r\n\r\ndata: {\"choices\":[{\"index\":0,\r\ndata: \"delta\":{\"content\":\"好\"}}]}\r\n\r\n")
					fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2,\"total_tokens\":5}}\n\ndata: [DONE]\n\n")
				case r.Method == "GET" && r.URL.Path == "/v1/models":
					fmt.Fprintf(w, `{"object":"list","data":[{"id":%q},{"id":%q},{"id":"another-model"},{"id":""}]}`, service.model, service.model)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			client := Client{Provider: Provider{Kind: service.kind, Model: service.model, Endpoint: server.URL}, APIKey: service.key}
			var output []string
			got, err := client.Stream(t.Context(), Request{Messages: []Message{{Role: "user", Content: "Ping"}}, MaxTokens: 16}, func(delta string) { output = append(output, delta) })
			if err != nil || strings.Join(output, "|") != "你|好" || got != (Usage{3, 2, 5}) {
				t.Fatalf("stream = %+v, %v, %v", got, output, err)
			}
			models, err := client.Models(t.Context())
			if err != nil || strings.Join(models, "|") != service.model+"|another-model" {
				t.Fatalf("models = %v, %v", models, err)
			}
		})
	}
}

func TestStreamAcceptsInitialBOMAndCRLineEndings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "\ufeffdata: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\r\r")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"second\"}}]}\r\n\r\n")
		fmt.Fprint(w, "data: [DONE]\r\r")
	}))
	defer server.Close()
	client := Client{Provider: Provider{Endpoint: server.URL, Model: "model"}}
	var text strings.Builder
	_, err := client.Stream(t.Context(), Request{}, func(delta string) { text.WriteString(delta) })
	if err != nil || text.String() != "firstsecond" {
		t.Fatalf("text = %q, err = %v", text.String(), err)
	}
}

func TestStreamDetectsTruncation(t *testing.T) {
	for _, tail := range []string{
		"data: {\"choices\":[{\"delta\":{\"content\":\"\xe4",
		"data: {\"choices\":[{\"delta\":{\"content\":\"\xe4\"}}]}\n\n",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"text\"}}]}\n\n", tail)
		}))
		client := Client{Provider: Provider{Endpoint: srv.URL, Model: "model"}}
		var output strings.Builder
		_, err := client.Stream(t.Context(), Request{}, func(delta string) { output.WriteString(delta) })
		srv.Close()
		if !errors.Is(err, ErrProtocol) || output.String() != "text" {
			t.Errorf("tail %q: output = %q, err = %v", tail, output.String(), err)
		}
	}
}

func TestStreamCompatibleEOF(t *testing.T) {
	for _, tc := range []struct {
		event string
		want  error
	}{
		{"", ErrProtocol},
		{`{"choices":[{"delta":{"role":"assistant"}}]}`, ErrProtocol},
		{`{"choices":[{"finish_reason":"stop"}]}`, nil},
		{`{"choices":[{"delta":{"content":"text"}}]}`, nil},
	} {
		t.Run(tc.event, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.event != "" {
					fmt.Fprintf(w, "data: %s\n\n", tc.event)
				}
			}))
			defer srv.Close()
			client := Client{Provider: Provider{Endpoint: srv.URL, Model: "model"}}
			_, err := client.Stream(t.Context(), Request{}, nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestServiceErrorsRedactKey(t *testing.T) {
	const secret = "private-test-key"
	for _, tc := range []struct {
		code   int
		reason string
		want   error
	}{
		{401, "incorrect key ", ErrAuth},
		{403, "forbidden ", ErrAuth},
		{404, "not found ", ErrService},
		{404, "model not found ", ErrModel},
		{400, "unknown model ", ErrModel},
		{429, "model rate limit ", ErrService},
		{503, "model server overloaded ", ErrService},
	} {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				fmt.Fprintf(w, `{"error":{"message":%q}}`, tc.reason+secret+strings.Repeat("字", 310))
			}))
			defer srv.Close()
			client := Client{Provider: Provider{Endpoint: srv.URL, Model: "model"}, APIKey: secret}
			_, err := client.Stream(t.Context(), Request{}, nil)
			var detail *ServiceError
			if !errors.Is(err, tc.want) || !errors.As(err, &detail) || detail.StatusCode != tc.code {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error()+detail.Detail, secret) || utf8.RuneCountInString(detail.Detail) != 300 || !strings.Contains(detail.Detail, tc.reason) {
				t.Fatal("error detail did not preserve the redacted, bounded service message")
			}
		})
	}
}

func TestStreamCancellationAndTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, initial  string
		duration, idle time.Duration
		want           error
	}{
		{"context timeout before headers", "", 30 * time.Millisecond, time.Second, context.DeadlineExceeded},
		{"idle after partial event", "data: {", time.Second, 30 * time.Millisecond, ErrNetwork},
		{"user cancellation during stream", "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n", time.Second, time.Second, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				if tc.initial != "" {
					fmt.Fprint(w, tc.initial)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(t.Context(), tc.duration)
			defer cancel()
			client := Client{Provider: Provider{Endpoint: srv.URL, Model: "model"}}
			_, err := client.stream(ctx, Request{}, func(string) { cancel() }, tc.idle)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestModelsRedirectIsNotFollowed(t *testing.T) {
	var reached bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			reached = true
			fmt.Fprint(w, `{"data":[{"id":"model"}]}`)
			return
		}
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	client := Client{Provider: Provider{Endpoint: srv.URL}}
	_, err := client.Models(t.Context())
	srv.Close()
	if !errors.Is(err, ErrService) || reached {
		t.Fatalf("redirect followed = %v, err = %v", reached, err)
	}
}
