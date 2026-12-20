package auth

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
)

func TestTokenCipherBindsUserAndKind(t *testing.T) {
	cipher, err := NewTokenCipher(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.Must(uuid.NewV7())
	sealed := cipher.seal(user, "access", "fixture-token")
	if bytes.Contains(sealed, []byte("fixture-token")) || bytes.Equal(sealed, cipher.seal(user, "access", "fixture-token")) {
		t.Fatal("ciphertext must hide the token and use a fresh nonce")
	}
	if value, err := cipher.open(user, "access", sealed); err != nil || value != "fixture-token" {
		t.Fatal("token did not round trip")
	}
	other, _ := NewTokenCipher(bytes.Repeat([]byte{2}, 32))
	for name, open := range map[string]func() (string, error){
		"another user": func() (string, error) { return cipher.open(uuid.Must(uuid.NewV7()), "access", sealed) },
		"another kind": func() (string, error) { return cipher.open(user, "refresh", sealed) },
		"another key":  func() (string, error) { return other.open(user, "access", sealed) },
		"truncated":    func() (string, error) { return cipher.open(user, "access", sealed[:5]) },
	} {
		if _, err := open(); err == nil {
			t.Errorf("opened with %s", name)
		}
	}
	if _, err := NewTokenCipher(make([]byte, 16)); err == nil {
		t.Error("short key accepted")
	}
}
