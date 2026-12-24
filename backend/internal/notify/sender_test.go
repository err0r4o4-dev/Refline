package notify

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

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, headers ...string) transport {
	return func(*http.Request) (*http.Response, error) {
		header := http.Header{}
		for i := 0; i+1 < len(headers); i += 2 {
			header.Set(headers[i], headers[i+1])
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("provider text"))}, nil
	}
}

var hostile = Message{Event: "merged", Repository: "acme/api", Branch: "feature/001_login", Base: "main", TaskKey: "REF-001",
	Title: "@everyone <!channel> <@1> [x](https://evil.test) *b*\nsecond &\u202eline", URL: "https://github.com/acme/api/pull/7"}

func TestSendBody(t *testing.T) {
	send := func(provider, target string) map[string]any {
		var body map[string]any
		sender := NewSender(transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != target || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("request = %s %s", r.Method, r.URL)
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			return answer(204)(r)
		}))
		if result := sender.Send(context.Background(), provider, target, hostile); result.Kind != Sent {
			t.Fatalf("result = %+v", result)
		}
		return body
	}
	discord := send("discord", discordURL)
	content := discord["content"].(string)
	mentions, _ := json.Marshal(discord["allowed_mentions"])
	if string(mentions) != `{"parse":[]}` || discord["flags"] != float64(4) {
		t.Fatalf("Discord body = %v", discord)
	}
	for _, unsafe := range []string{"[x](", " *b*", " <@1>", "https://evil", " @everyone"} {
		if strings.Contains(content, unsafe) {
			t.Errorf("Discord content keeps %q: %s", unsafe, content)
		}
	}
	slack := send("slack", slackURL)
	text := slack["text"].(string)
	if slack["mrkdwn"] != false || slack["unfurl_links"] != false || !strings.Contains(text, "&lt;!channel&gt; &lt;@1&gt;") || !strings.Contains(text, "second &amp; line") || strings.Contains(text, "<!") {
		t.Fatalf("Slack body = %v", slack)
	}
	for _, text := range []string{content, text} {
		if strings.Count(text, "\n") != 2 || !strings.Contains(text, "REF-001") || !strings.Contains(text, "<https://github.com/acme/api/pull/7>") {
			t.Errorf("message = %q", text)
		}
	}
}

func TestSendResult(t *testing.T) {
	for status, want := range map[int]Kind{200: Sent, 204: Sent, 302: Refused, 400: Refused, 401: Denied, 403: Denied, 404: Gone, 410: Gone, 408: Retry, 429: Retry, 500: Retry, 503: Retry} {
		calls := 0
		sender := NewSender(transport(func(r *http.Request) (*http.Response, error) {
			calls++
			return answer(status, "Location", "https://evil.test/", "Retry-After", "90")(r)
		}))
		result := sender.Send(context.Background(), "slack", slackURL, hostile)
		if result.Kind != want || calls != 1 {
			t.Errorf("%d = %+v after %d calls, want %v", status, result, calls, want)
		}
		if status == 429 && result.RetryAfter != 90*time.Second {
			t.Errorf("Retry-After = %s", result.RetryAfter)
		}
	}
	for header, want := range map[string]time.Duration{"": 0, "-5": 0, "NaN": 0, "soon": 0, "1.2": 2 * time.Second, "1e30": 24 * time.Hour} {
		if got := NewSender(answer(429, "Retry-After", header)).Send(context.Background(), "slack", slackURL, hostile).RetryAfter; got != want {
			t.Errorf("Retry-After %q = %s, want %s", header, got, want)
		}
	}
	broken := NewSender(transport(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection reset") }))
	if result := broken.Send(context.Background(), "slack", slackURL, hostile); result.Kind != Retry {
		t.Errorf("network failure = %+v", result)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	slow := NewSender(transport(func(r *http.Request) (*http.Response, error) { <-r.Context().Done(); return nil, r.Context().Err() }))
	if result := slow.Send(ctx, "slack", slackURL, hostile); result.Kind != Retry {
		t.Errorf("timeout = %+v", result)
	}
}

func TestLongestMessageFitsDiscord(t *testing.T) {
	message := Message{Event: "ci_failed", Repository: strings.Repeat("_", 201), Branch: strings.Repeat("_", 128), Base: strings.Repeat("_", 255), TaskKey: "ABCDEFGHIJ-1234567", Title: strings.Repeat("*", 160), URL: "https://github.com/" + strings.Repeat("a", 230)}
	if text := discordText(message); len(text) > 2000 {
		t.Fatalf("message has %d characters", len(text))
	}
}
