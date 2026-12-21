package auth

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestVerifyLoginClient(t *testing.T) {
	now := time.Unix(1797840000, 0)
	key := bytes.Repeat([]byte{1}, 32)
	headers := http.Header{
		"X-Refline-Login-Client":    {"3f4e796f4145e36ba7ad442e0384dcc3"},
		"X-Refline-Login-Time":      {"1797840000"},
		"X-Refline-Login-Signature": {"ec7caea761ab8f20b45923689f47d79155caaed5916c9fab422b2f7fcb6e2a0e"},
	}
	if subject, ok := verifyLoginClient(headers, key, now); !ok || subject != uuid.MustParse("3f4e796f-4145-e36b-a7ad-442e0384dcc3") {
		t.Fatal("valid frontend signature rejected")
	}
	for _, test := range []struct {
		header string
		value  string
	}{
		{"X-Refline-Login-Client", "4f4e796f4145e36ba7ad442e0384dcc3"},
		{"X-Refline-Login-Time", "1797840001"},
		{"X-Refline-Login-Signature", "forged"},
	} {
		changed := headers.Clone()
		changed.Set(test.header, test.value)
		if _, ok := verifyLoginClient(changed, key, now); ok {
			t.Fatal("tampered proxy identity accepted")
		}
	}
	if _, ok := verifyLoginClient(headers, key, now.Add(31*time.Second)); ok {
		t.Fatal("expired signature accepted")
	}
	if _, ok := verifyLoginClient(http.Header{}, key, now); ok {
		t.Fatal("unsigned login identity accepted")
	}
}

func TestHostedLoginRejectsUnsignedDirectRequest(t *testing.T) {
	handler := (&Handler{}).WithLoginProxyKey(bytes.Repeat([]byte{1}, 32))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/github", nil)
	request.Header.Set("X-Forwarded-For", "203.0.113.10")
	response := httptest.NewRecorder()
	handler.begin(response, request)
	if response.Code != http.StatusFound || response.Header().Get("Location") != loginFailed {
		t.Fatal("unsigned direct login was not rejected")
	}
}
