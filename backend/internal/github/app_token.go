package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"strconv"
	"sync"
	"time"

	gh "github.com/google/go-github/v93/github"
	"refline/backend/internal/apperr"
)

// tokenMargin is the remaining lifetime at which an installation token is replaced.
const tokenMargin = 5 * time.Minute

type tokenScope struct{ installation, repository int64 }

type installationToken struct {
	value   string
	expires time.Time
}

// AppTokens gets installation tokens with the App's private key. They can only read the CI of one repository, and they
// are kept in memory. Use them for signed webhooks only, never to answer a user, because they ignore the user's access.
type AppTokens struct {
	api    *API
	id     int64
	key    *rsa.PrivateKey
	now    func() time.Time
	lock   sync.Mutex
	cached map[tokenScope]installationToken
}

func NewAppTokens(appID int64, key *rsa.PrivateKey) *AppTokens {
	return &AppTokens{api: NewAPI(), id: appID, key: key, now: time.Now, cached: map[tokenScope]installationToken{}}
}

// jwt authenticates as the App. It starts a minute early, because GitHub's clock can be behind.
func (t *AppTokens) jwt() (string, error) {
	now := time.Now()
	claims, err := json.Marshal(map[string]any{"iss": strconv.FormatInt(t.id, 10), "iat": now.Add(-time.Minute).Unix(), "exp": now.Add(8 * time.Minute).Unix()})
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	content := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(content))
	signature, err := rsa.SignPKCS1v15(rand.Reader, t.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return content + "." + encode(signature), nil
}

func (t *AppTokens) cachedToken(scope tokenScope) (string, bool) {
	t.lock.Lock()
	defer t.lock.Unlock()
	token, found := t.cached[scope]
	return token.value, found && t.now().Add(tokenMargin).Before(token.expires)
}

// ChecksToken returns a token that can read the checks and commit statuses of one repository.
func (t *AppTokens) ChecksToken(ctx context.Context, installation, repositoryID int64) (string, error) {
	scope := tokenScope{installation, repositoryID}
	if token, ok := t.cachedToken(scope); ok {
		return token, nil
	}
	signed, err := t.jwt()
	if err != nil {
		return "", apperr.ProviderUnavailable
	}
	client, err := t.api.as(signed)
	if err != nil {
		return "", err
	}
	read := "read"
	created, _, err := client.Apps.CreateInstallationToken(ctx, installation, &gh.InstallationTokenOptions{
		RepositoryIDs: []int64{repositoryID}, Permissions: &gh.InstallationPermissions{Checks: &read, Statuses: &read}})
	if err != nil {
		return "", failure(err)
	}
	if created.GetToken() == "" || created.GetExpiresAt().IsZero() {
		return "", apperr.ProviderUnavailable
	}
	t.lock.Lock()
	defer t.lock.Unlock()
	maps.DeleteFunc(t.cached, func(_ tokenScope, token installationToken) bool { return !t.now().Add(tokenMargin).Before(token.expires) })
	t.cached[scope] = installationToken{value: created.GetToken(), expires: created.GetExpiresAt().Time}
	return created.GetToken(), nil
}
