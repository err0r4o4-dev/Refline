package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// verifyLoginClient authenticates the server-only proxy assertion. The subject
// is a keyed pseudonym of the client IP; the API never needs the raw address.
func verifyLoginClient(headers http.Header, key []byte, now time.Time) (uuid.UUID, bool) {
	client := headers.Values("X-Refline-Login-Client")
	timestamp := headers.Values("X-Refline-Login-Time")
	signature := headers.Values("X-Refline-Login-Signature")
	if len(client) != 1 || len(timestamp) != 1 || len(signature) != 1 || len(client[0]) != 32 || len(signature[0]) != 64 {
		return uuid.Nil, false
	}
	seconds, err := strconv.ParseInt(timestamp[0], 10, 64)
	if err != nil || strconv.FormatInt(seconds, 10) != timestamp[0] || seconds < now.Add(-30*time.Second).Unix() || seconds > now.Add(30*time.Second).Unix() {
		return uuid.Nil, false
	}
	subject, err := hex.DecodeString(client[0])
	if err != nil {
		return uuid.Nil, false
	}
	proof, err := hex.DecodeString(signature[0])
	if err != nil {
		return uuid.Nil, false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("refline-login:v1:" + timestamp[0] + ":" + client[0]))
	if !hmac.Equal(proof, mac.Sum(nil)) {
		return uuid.Nil, false
	}
	id, err := uuid.FromBytes(subject)
	return id, err == nil && id != uuid.Nil
}
