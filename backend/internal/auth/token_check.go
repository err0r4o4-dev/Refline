package auth

import (
	"errors"

	"refline/backend/internal/database/sqlc"
)

// ErrTokenKeyMismatch means that the key cannot read the tokens stored in this database.
var ErrTokenKeyMismatch = errors.New("token encryption key does not match the stored token")

// CheckTokenKey decrypts a stored token locally, without contacting GitHub, and discards the value.
func CheckTokenKey(row sqlc.GithubUserToken, cipher *TokenCipher) error {
	if _, err := cipher.open(row.UserID, "access", row.AccessToken); err != nil {
		return ErrTokenKeyMismatch
	}
	return nil
}
