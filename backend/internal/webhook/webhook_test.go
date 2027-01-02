package webhook

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func checkSuite(conclusion string) string {
	return `{"action":"completed","installation":{"id":1},"repository":{"id":1},"check_suite":{"head_sha":"` + strings.Repeat("a", 40) + `","conclusion":"` + conclusion + `"}}`
}

func commitStatus(state, sha string) string {
	return `{"state":"` + state + `","sha":"` + sha + `","installation":{"id":1},"repository":{"id":1}}`
}

// push is a delivery with a new commit on a branch. Each test changes one part of it.
func push(edit func(event, repository map[string]any)) []byte {
	repository := map[string]any{"id": 1, "pushed_at": 1798848000}
	event := map[string]any{"ref": "refs/heads/feature/a", "after": strings.Repeat("a", 40), "deleted": false,
		"commits": []any{map[string]any{"distinct": true}}, "installation": map[string]any{"id": 1}, "repository": repository}
	edit(event, repository)
	body, _ := json.Marshal(event)
	return body
}

func TestPushesThatNeverReachTheDatabase(t *testing.T) {
	secret := []byte("fixture-secret-fixture-secret-32")
	handler := NewHandler(nil, secret, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := chi.NewRouter()
	handler.Register(router)
	for _, test := range []struct {
		name string
		edit func(event, repository map[string]any)
		want int
	}{
		{"tag", func(e, _ map[string]any) { e["ref"] = "refs/tags/v1" }, 202},
		{"deleted branch", func(e, _ map[string]any) { e["deleted"] = true }, 202},
		{"no commits", func(e, _ map[string]any) { e["commits"] = []any{} }, 202},
		{"only known commits", func(e, _ map[string]any) { e["commits"] = []any{map[string]any{"distinct": false}} }, 202},
		{"empty time", func(_, r map[string]any) { r["pushed_at"] = nil }, 202},
		{"missing time", func(_, r map[string]any) { delete(r, "pushed_at") }, 202},
		{"zero time", func(_, r map[string]any) { r["pushed_at"] = 0 }, 202},
		{"unknown time", func(_, r map[string]any) { r["pushed_at"] = "x" }, 202},
		{"invalid commit", func(e, _ map[string]any) { e["after"] = "main" }, 400},
		{"missing installation", func(e, _ map[string]any) { delete(e, "installation") }, 400},
		{"missing repository", func(_, r map[string]any) { delete(r, "id") }, 400},
		{"missing branch name", func(e, _ map[string]any) { e["ref"] = "refs/heads/" }, 400},
		{"long branch name", func(e, _ map[string]any) { e["ref"] = "refs/heads/" + strings.Repeat("a", 256) }, 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := push(test.edit)
			mac := hmac.New(sha256.New, secret)
			mac.Write(body)
			r := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(body))
			r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
			r.Header.Set("X-GitHub-Event", "push")
			r.Header.Set("X-GitHub-Delivery", "d")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != test.want {
				t.Fatalf("status %d, want %d", w.Code, test.want)
			}
		})
	}
}

func TestPushTime(t *testing.T) {
	want := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, raw := range []string{`1798848000`, `"2027-01-02T00:00:00Z"`, `"2027-01-02T07:00:00+07:00"`} {
		if got, ok := pushTime(json.RawMessage(raw)); !ok || got != want {
			t.Fatalf("%s = %v, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{``, `null`, `0`, `-1`, `1.5`, `"x"`, `""`, `{}`} {
		if got, ok := pushTime(json.RawMessage(raw)); ok {
			t.Fatalf("%q = %v", raw, got)
		}
	}
}

func TestSignatureAndLimitsBeforeProcessing(t *testing.T) {
	secret := []byte("fixture-secret-fixture-secret-32")
	// A nil pool proves that rejected and unsupported deliveries never reach the database.
	handler := NewHandler(nil, secret, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := chi.NewRouter()
	handler.Register(router)
	sign := func(body []byte) string {
		mac := hmac.New(sha256.New, secret)
		mac.Write(body)
		return "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}
	legacy := hmac.New(sha1.New, secret)
	legacy.Write([]byte(`{}`))
	large := bytes.Repeat([]byte(" "), maxBody+1)
	for _, test := range []struct {
		name, signature, event, delivery string
		body                             []byte
		want                             int
	}{
		{"missing signature", "", "push", "d", []byte(`{}`), 401},
		{"legacy algorithm", "sha1=" + hex.EncodeToString(legacy.Sum(nil)), "push", "d", []byte(`{}`), 401},
		{"changed body", sign([]byte(`{}`)), "push", "d", []byte(`{ }`), 401},
		{"oversized", sign(large), "push", "d", large, 400},
		{"missing delivery", sign([]byte(`{}`)), "push", "", []byte(`{}`), 400},
		{"missing event", sign([]byte(`{}`)), "", "d", []byte(`{}`), 400},
		{"not JSON", sign([]byte(`x`)), "push", "d", []byte(`x`), 400},
		{"missing installation", sign([]byte(`{"action":"deleted"}`)), "installation", "d", []byte(`{"action":"deleted"}`), 400},
		{"push without a branch", sign([]byte(`{}`)), "push", "d", []byte(`{}`), 202},
		{"successful CI", sign([]byte(checkSuite("success"))), "check_suite", "d", []byte(checkSuite("success")), 202},
		{"CI without a commit", sign([]byte(`{"action":"completed","installation":{"id":1},"repository":{"id":1}}`)), "check_suite", "d", []byte(`{"action":"completed","installation":{"id":1},"repository":{"id":1}}`), 400},
		{"commit status", sign([]byte(commitStatus("success", strings.Repeat("a", 40)))), "status", "d", []byte(commitStatus("success", strings.Repeat("a", 40))), 202},
		{"pending commit status", sign([]byte(commitStatus("pending", strings.Repeat("a", 40)))), "status", "d", []byte(commitStatus("pending", strings.Repeat("a", 40))), 202},
		{"commit status without a commit", sign([]byte(commitStatus("success", "main"))), "status", "d", []byte(commitStatus("success", "main")), 400},
		{"commit status without an installation", sign([]byte(`{"state":"success","repository":{"id":1}}`)), "status", "d", []byte(`{"state":"success","repository":{"id":1}}`), 400},
		{"unused action", sign([]byte(`{"action":"created","installation":{"id":1}}`)), "installation", "d", []byte(`{"action":"created","installation":{"id":1}}`), 202},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(test.body))
			r.Header.Set("X-Hub-Signature-256", test.signature)
			r.Header.Set("X-GitHub-Event", test.event)
			r.Header.Set("X-GitHub-Delivery", test.delivery)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != test.want {
				t.Fatalf("status %d, want %d", w.Code, test.want)
			}
		})
	}
}
