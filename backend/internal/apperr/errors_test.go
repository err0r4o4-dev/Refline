package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
)

func TestWriteDenied(t *testing.T) {
	err := fmt.Errorf("merge: %w", &Denied{Code: "branch_rule_denied", Message: "A branch rule does not allow this"})
	if !errors.Is(err, ErrForbidden) {
		t.Fatal("a refusal with a reason must still count as forbidden")
	}
	w := httptest.NewRecorder()
	Write(slog.New(slog.NewTextHandler(io.Discard, nil)), w, "test", err)
	var body struct{ Code, Message string }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != 403 || body.Code != "branch_rule_denied" || body.Message != "A branch rule does not allow this" {
		t.Fatalf("response = %d %+v", w.Code, body)
	}
}
