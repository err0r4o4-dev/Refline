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
		if body.Model != "LLM-Model" || body.Stream || len(body.Messages) != 2 || !strings.Contains(body.Messages[1].Content, "Fix login") || !strings.Contains(body.Messages[1].Content, "Synthetic local description") {
			t.Fatal("incorrect naming request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"branch_name\":\"fix/024-login\"}"},"finish_reason":"stop"}]}`))}, nil
	})
	name, err := adapter.Suggest(context.Background(), Input{Title: "Fix login", Description: "Synthetic local description", TaskNumber: 24, Type: "fix", Template: "{type}/{task_number}-{slug}"})
	if err != nil || name != "fix/024-login" {
		t.Fatalf("unexpected suggestion: %v", err)
	}
}

func TestSuggestSendsTaskNumberOnlyWhenTemplateUsesIt(t *testing.T) {
	for template, want := range map[string]bool{"{type}/{slug}": false, "{type}/{task_number}-{slug}": true} {
		adapter := NewClient("https://router.example/v1", "fixture-key", "LLM-Model", time.Second)
		adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
			var body struct{ Messages []struct{ Content string } }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			var data map[string]any
			if err := json.Unmarshal([]byte(body.Messages[1].Content), &data); err != nil {
				t.Fatal(err)
			}
			if _, sent := data["task_number"]; sent != want {
				t.Errorf("template %q: task number sent=%v, want %v", template, sent, want)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"branch_name\":\"fix/login\"}"},"finish_reason":"stop"}]}`))}, nil
		})
		if _, err := adapter.Suggest(context.Background(), Input{Title: "Fix login", TaskNumber: 24, Type: "fix", Template: template}); err != nil {
			t.Fatal(err)
		}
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

func TestCloudflareQuotaResponse(t *testing.T) {
	adapter := NewClient("https://api.cloudflare.com/client/v4/accounts/fixture/ai/v1", "fixture-key", "@cf/meta/llama-3.3-70b-instruct-fp8-fast", time.Second)
	calls := 0
	adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		body, err := io.ReadAll(r.Body)
		if err != nil || strings.Contains(string(body), "synthetic-private-description") {
			t.Fatal("hosted provider should receive only the minimal task information")
		}
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"120"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	_, err := adapter.Suggest(context.Background(), Input{Title: "Fix login", Description: "synthetic-private-description"})
	var quota *RateLimitError
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &quota) || quota.RetryAt.Before(time.Now().Add(119*time.Second)) || calls != 1 {
		t.Fatal("provider rate limit must be surfaced without retry")
	}
}

func TestSuggestWithUsage(t *testing.T) {
	adapter := NewClient("https://router.example/v1", "fixture-key", "LLM-Model", time.Second)
	adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"branch_name\":\"fix/024-login\"}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":120,"completion_tokens":14,"total_tokens":134}}`))}, nil
	})
	name, usage, err := adapter.SuggestWithUsage(context.Background(), Input{Title: "Fix login", TaskNumber: 24})
	if err != nil || name != "fix/024-login" || usage == nil || usage.PromptTokens != 120 || usage.CompletionTokens != 14 || usage.TotalTokens != 134 {
		t.Fatal("provider usage should be available without logging prompt or response content")
	}
}

func TestSuggestIncludesAvoidNamesAndRetryPrompt(t *testing.T) {
	adapter := NewClient("https://router.example/v1", "fixture-key", "LLM-Model", time.Second)
	var systemMsg, userMsg string
	adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		systemMsg = body.Messages[0].Content
		userMsg = body.Messages[1].Content
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"branch_name\":\"fix/024-oauth-redirect\"}"},"finish_reason":"stop"}]}`))}, nil
	})
	name, err := adapter.Suggest(context.Background(), Input{
		Title:       "แก้ไขหน้าล็อกอิน",
		Description: "แก้ redirect หลัง OAuth callback",
		TaskNumber:  24,
		Type:        "fix",
		Priority:    "high",
		Template:    "{type}/{task_number}-{slug}",
		AvoidNames:  []string{" Fix/024-Login ", "fix/024-login", "", "fix/024-auth-bug"},
		Retry:       true,
	})
	if err != nil || name != "fix/024-oauth-redirect" {
		t.Fatalf("unexpected result: name=%q err=%v", name, err)
	}
	if !strings.Contains(systemMsg, "avoid_names") || !strings.Contains(systemMsg, "previous proposal duplicated") {
		t.Fatalf("expected avoid_names and retry guidance in system prompt: %q", systemMsg)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(userMsg), &payload); err != nil {
		t.Fatal(err)
	}
	if _, hasRetry := payload["Retry"]; hasRetry {
		t.Fatal("internal Retry flag must not be serialized in user payload")
	}
	if payload["priority"] != "high" {
		t.Fatalf("expected priority in payload, got %v", payload["priority"])
	}
	avoid, ok := payload["avoid_names"].([]any)
	if !ok || len(avoid) != 2 || avoid[0] != "fix/024-login" || avoid[1] != "fix/024-auth-bug" {
		t.Fatalf("unexpected avoid_names payload: %#v", payload["avoid_names"])
	}
}

func TestCloudflareMinimalDataStillSendsAvoidNames(t *testing.T) {
	adapter := NewClient("https://api.cloudflare.com/client/v4/accounts/fixture/ai/v1", "fixture-key", "@cf/meta/llama-3.3-70b-instruct-fp8-fast", time.Second)
	var userMsg string
	adapter.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		var body struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		userMsg = body.Messages[1].Content
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"branch_name\":\"fix/024-session-check\"}"},"finish_reason":"stop"}]}`))}, nil
	})
	if _, err := adapter.Suggest(context.Background(), Input{
		Title:       "Fix login",
		Description: "private-description-body",
		TaskNumber:  24,
		Template:    "{type}/{task_number}-{slug}",
		AvoidNames:  []string{"fix/024-login"},
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(userMsg, "private-description-body") {
		t.Fatal("hosted provider must not receive description")
	}
	if !strings.Contains(userMsg, `"avoid_names":["fix/024-login"]`) {
		t.Fatalf("hosted provider should still receive avoid_names: %s", userMsg)
	}
}
