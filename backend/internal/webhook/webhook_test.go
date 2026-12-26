package webhook

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func checkSuite(conclusion string) string {
	return `{"action":"completed","installation":{"id":1},"repository":{"id":1},"check_suite":{"head_sha":"` + strings.Repeat("a", 40) + `","conclusion":"` + conclusion + `"}}`
}

func commitStatus(state, sha string) string {
	return `{"state":"` + state + `","sha":"` + sha + `","installation":{"id":1},"repository":{"id":1}}`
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
		{"unsupported event", sign([]byte(`{}`)), "push", "d", []byte(`{}`), 202},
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
