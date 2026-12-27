package auth

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"refline/backend/internal/database/sqlc"
)

func TestCheckTokenKey(t *testing.T) {
	keyA, keyB := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	a, err := NewTokenCipher(keyA)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewTokenCipher(keyB)
	if err != nil {
		t.Fatal(err)
	}
	const secret = "fixture-access-token"
	user := uuid.Must(uuid.NewV7())
	row := sqlc.GithubUserToken{UserID: user, AccessToken: a.seal(user, "access", secret)}
	if err := CheckTokenKey(row, a); err != nil {
		t.Fatal("the key that sealed the token was refused")
	}
	err = CheckTokenKey(row, b)
	if !errors.Is(err, ErrTokenKeyMismatch) {
		t.Fatalf("another key must be reported as a mismatch, got %v", err)
	}
	for _, private := range []string{secret, hex.EncodeToString(keyA), hex.EncodeToString(keyB), string(keyB)} {
		if strings.Contains(err.Error(), private) {
			t.Fatal("the error must not contain the token or a key")
		}
	}
	moved := row
	moved.UserID = uuid.Must(uuid.NewV7())
	if err := CheckTokenKey(moved, a); !errors.Is(err, ErrTokenKeyMismatch) {
		t.Fatal("a token of another user must not pass")
	}
}
