package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxEventSize = 1 << 20

// Stream calls chat completions and invokes onDelta synchronously for each
// text delta. Cancel ctx to interrupt the request. Usage may be zero when the
// service does not report it, or partial when a stream ends with an error.
func (c Client) Stream(ctx context.Context, r Request, onDelta func(string)) (Usage, error) {
	return c.stream(ctx, r, onDelta, idleTimeout)
}

func (c Client) stream(ctx context.Context, r Request, onDelta func(string), idle time.Duration) (Usage, error) {
	var usage Usage
	model := strings.TrimSpace(c.Provider.Model)
	if model == "" {
		return usage, ErrUnconfigured
	}
	if r.Temperature == 0 {
		r.Temperature = .3
	}
	body, err := json.Marshal(struct {
		Model       string    `json:"model"`
		Messages    []Message `json:"messages"`
		Temperature float32   `json:"temperature"`
		MaxTokens   int       `json:"max_tokens,omitempty"`
		Stream      bool      `json:"stream"`
	}{
		Model: model, Messages: r.Messages, Temperature: r.Temperature,
		MaxTokens: r.MaxTokens, Stream: true,
	})
	if err != nil {
		return usage, ErrRequest
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	headerTimer := time.AfterFunc(idle, func() { cancel(ErrNetwork) })
	response, err := c.do(ctx, http.MethodPost, "/chat/completions", body)
	headerTimer.Stop()
	if err != nil {
		return usage, err
	}
	defer response.Body.Close()
	scanner := bufio.NewScanner(idleReader{response.Body, idle, cancel})
	scanner.Buffer(make([]byte, 4096), maxEventSize)
	scanner.Split(sseLines())
	var data strings.Builder
	first, receivedContent, finished := true, false, false
	for {
		scanning := scanner.Scan()
		if ctx.Err() != nil {
			return usage, responseError(ctx)
		}
		line := ""
		if scanning {
			line = scanner.Text()
		} else if scanner.Err() != nil || data.Len() == 0 {
			break
		}
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
			first = false
		}
		if line != "" {
			if field, value, _ := strings.Cut(line, ":"); field == "data" {
				if data.Len()+len(value)+1 > maxEventSize {
					return usage, ErrProtocol
				}
				data.WriteString(strings.TrimPrefix(value, " "))
				data.WriteByte('\n')
			}
			continue
		}
		if data.Len() == 0 {
			continue
		}
		event := strings.TrimSpace(data.String())
		data.Reset()
		if event == "[DONE]" {
			return usage, nil
		}
		var chunk struct {
			Choices []struct {
				Index        int    `json:"index"`
				FinishReason string `json:"finish_reason"`
				Delta        struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *Usage        `json:"usage"`
			Error *errorMessage `json:"error"`
		}
		if !utf8.ValidString(event) || json.Unmarshal([]byte(event), &chunk) != nil {
			return usage, ErrProtocol
		}
		if chunk.Error != nil {
			return usage, c.serviceError(0, chunk.Error.Message)
		}
		if chunk.Usage != nil {
			usage = *chunk.Usage
		}
		for _, choice := range chunk.Choices {
			if choice.Index != 0 {
				continue
			}
			finished = finished || choice.FinishReason != ""
			if choice.Delta.Content != "" {
				receivedContent = true
				if onDelta != nil {
					onDelta(choice.Delta.Content)
				}
			}
		}
	}
	if ctx.Err() != nil {
		return usage, responseError(ctx)
	}
	if scanner.Err() == nil && (finished || receivedContent) {
		return usage, nil
	}
	return usage, ErrProtocol
}

// SSE accepts LF, CRLF and bare CR, including CRLF split across reads.
func sseLines() bufio.SplitFunc {
	afterCR := false
	return func(data []byte, atEOF bool) (int, []byte, error) {
		start := 0
		if afterCR && len(data) > 0 && data[0] == '\n' {
			start = 1
		}
		if i := bytes.IndexAny(data[start:], "\r\n"); i >= 0 {
			end := start + i
			afterCR = data[end] == '\r'
			return end + 1, data[start:end], nil
		}
		if atEOF && len(data) > start {
			return len(data), data[start:], nil
		}
		return 0, nil, nil
	}
}

// Only time spent waiting for a body read counts against the idle deadline.
type idleReader struct {
	io.Reader
	timeout time.Duration
	cancel  context.CancelCauseFunc
}

func (r idleReader) Read(p []byte) (int, error) {
	timer := time.AfterFunc(r.timeout, func() { r.cancel(ErrNetwork) })
	defer timer.Stop()
	return r.Reader.Read(p)
}
