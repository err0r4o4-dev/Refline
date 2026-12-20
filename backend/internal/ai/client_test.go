package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSuggestOpenAIProtocol(t *testing.T) {
	adapter := NewClient("https://router.example/v1", "fixture-key", "LLM-Model", time.Second)
	adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Fatal("incorrect router request")
		}
		var body struct {
			Model    string
			Stream   bool
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "LLM-Model" || body.Stream || len(body.Messages) != 2 || !strings.Contains(body.Messages[1].Content, "Fix login") {
			t.Fatal("incorrect naming request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"branch_name\":\"fix/024-login\"}"},"finish_reason":"stop"}]}`))}, nil
	})
	name, err := adapter.Suggest(context.Background(), Input{Title: "Fix login", TaskNumber: 24, Type: "fix", Template: "{type}/{task_number}-{slug}"})
	if err != nil || name != "fix/024-login" {
		t.Fatalf("unexpected suggestion: %v", err)
	}
}

func TestSuggestRejectsInvalidResponses(t *testing.T) {
	for _, body := range []string{`{}`, `{"choices":[{"message":{"content":"not json"}}]}`, `{"choices":[{"message":{"content":"{\"branch_name\":\"fix/024-login\",\"extra\":true}"},"finish_reason":"stop"}]}`} {
		adapter := NewClient("https://router.example/v1", "fixture-key", "LLM-Model", time.Second)
		adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		if _, err := adapter.Suggest(context.Background(), Input{Title: "Fix login", TaskNumber: 24, Type: "fix", Template: "{type}/{task_number}-{slug}"}); !errors.Is(err, ErrInvalidResponse) {
			t.Fatalf("expected invalid provider response, got %v", err)
		}
	}
}

func TestSuggestUncertainTransportDoesNotRetry(t *testing.T) {
	adapter := NewClient("https://router.example/v1", "fixture-key", "LLM-Model", time.Second)
	calls := 0
	adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) { calls++; return nil, context.DeadlineExceeded })
	if _, err := adapter.Suggest(context.Background(), Input{Title: "Fix login", TaskNumber: 24, Type: "fix", Template: "{type}/{task_number}-{slug}"}); !errors.Is(err, ErrUnknown) || calls != 1 {
		t.Fatal("uncertain outcome must not retry")
	}
}
