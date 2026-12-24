package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Message is everything that leaves Refline. It never holds a description, code, commit messages or email addresses.
type Message struct {
	Event      string
	Repository string
	Branch     string
	Base       string
	TaskKey    string
	Title      string
	URL        string
}

const testEvent = "test"

var headlines = map[string]string{"merged": "Merged", "conflict": "Merge conflict", "ci_failed": "CI failed"}

func (m Message) text(escape func(string) string) string {
	if m.Event == testEvent {
		return "Refline test message. Notifications from this workspace arrive here."
	}
	value := func(text string) string {
		// A line break or a change of text direction in a title must not look like text that Refline wrote.
		return escape(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r) {
				return ' '
			}
			return r
		}, text))
	}
	return headlines[m.Event] + ": " + value(m.Repository) + " " + value(m.Branch) + " → " + value(m.Base) + "\n" + value(m.TaskKey) + " " + value(m.Title) + "\n<" + m.URL + ">"
}

var (
	// Discord shows an escaped punctuation character literally. The colon also stops a link from being detected.
	discordEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, `~`, `\~`, "`", "\\`", `|`, `\|`, `<`, `\<`, `>`, `\>`, `[`, `\[`, `]`, `\]`, `(`, `\(`, `)`, `\)`, `#`, `\#`, `@`, `\@`, `:`, `\:`)
	slackEscaper   = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

func discordText(m Message) string { return m.text(discordEscaper.Replace) }

func body(provider string, m Message) ([]byte, error) {
	if provider == "discord" {
		// No mention notifies anyone, and flag 4 suppresses link previews.
		return json.Marshal(map[string]any{"content": discordText(m), "allowed_mentions": map[string]any{"parse": []string{}}, "flags": 4})
	}
	return json.Marshal(map[string]any{"text": m.text(slackEscaper.Replace), "mrkdwn": false, "unfurl_links": false, "unfurl_media": false})
}

// Kind says what a delivery attempt established.
type Kind string

const (
	Sent    Kind = "sent"
	Retry   Kind = "retry"   // Unknown or temporary, so the message may be sent again.
	Refused Kind = "refused" // The provider rejected this message.
	Denied  Kind = "denied"  // The provider no longer accepts the URL.
	Gone    Kind = "gone"    // The webhook or its channel no longer exists.
)

type Result struct {
	Kind       Kind
	RetryAfter time.Duration
}

// Sender posts to webhook URLs. Its errors never leave it, because they contain the URL.
type Sender struct{ client *http.Client }

// NewSender uses the default transport when none is given.
func NewSender(transport http.RoundTripper) *Sender {
	return &Sender{client: &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Send makes one attempt. target must come from ParseURL.
func (s *Sender) Send(ctx context.Context, provider, target string, m Message) Result {
	content, err := body(provider, m)
	if err != nil {
		return Result{Kind: Refused}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(content))
	if err != nil {
		return Result{Kind: Refused}
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return Result{Kind: Retry}
	}
	defer response.Body.Close()
	io.CopyN(io.Discard, response.Body, 4096)
	switch status := response.StatusCode; {
	case status >= 200 && status < 300:
		return Result{Kind: Sent}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Result{Kind: Denied}
	case status == http.StatusNotFound || status == http.StatusGone:
		return Result{Kind: Gone}
	case status == http.StatusTooManyRequests:
		return Result{Kind: Retry, RetryAfter: retryAfter(response.Header.Get("Retry-After"))}
	case status == http.StatusRequestTimeout || status >= 500:
		return Result{Kind: Retry}
	}
	return Result{Kind: Refused}
}

func retryAfter(header string) time.Duration {
	seconds, err := strconv.ParseFloat(header, 64)
	if err != nil || !(seconds > 0) {
		return 0
	}
	return time.Duration(math.Ceil(min(seconds, maxAge.Seconds()))) * time.Second
}
