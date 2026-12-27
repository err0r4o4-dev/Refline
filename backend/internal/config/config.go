package config

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type Config struct {
	Address              string
	AppOrigin            string
	DatabaseURL          string
	DatabaseMigrationURL string
	migrationExplicit    bool
}

// MigrationDSN rejects Neon transaction poolers because Goose uses session locks.
func (cfg Config) MigrationDSN() (string, error) {
	parsed, err := url.Parse(cfg.DatabaseMigrationURL)
	if err != nil || parsed.Hostname() == "" {
		return "", fmt.Errorf("missing or invalid configuration: DATABASE_MIGRATION_URL")
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if !cfg.migrationExplicit && host != "localhost" && host != "postgres" && !net.ParseIP(host).IsLoopback() {
		return "", fmt.Errorf("DATABASE_MIGRATION_URL must be explicitly configured for a remote database")
	}
	endpoint, _, _ := strings.Cut(host, ".")
	if strings.HasSuffix(host, ".neon.tech") && strings.HasSuffix(endpoint, "-pooler") {
		return "", fmt.Errorf("DATABASE_MIGRATION_URL must use a direct connection")
	}
	return cfg.DatabaseMigrationURL, nil
}

type AuthConfig struct {
	ClientID      string
	ClientSecret  string
	CallbackURL   string
	SessionSecret []byte
	SecureCookies bool
}

// LoadLoginProxyKey enables authenticated client identity behind a trusted edge. It is required on Vercel and for a
// self-hosted HTTPS origin and refused in local mode. Self-hosted HTTP works without it, and the API then refuses a key.
func LoadLoginProxyKey(lookup func(string) (string, bool)) ([]byte, error) {
	hosted, _ := lookup("VERCEL")
	mode, _ := lookup("REFLINE_DEPLOYMENT_MODE")
	origin, _ := lookup("APP_ORIGIN")
	secure := strings.HasPrefix(strings.ToLower(origin), "https://")
	if mode == "" && hosted != "1" && !secure {
		mode = "local"
	}
	if (mode != "local" && mode != "self-hosted" && mode != "vercel") ||
		(hosted == "1" && mode != "vercel") || (mode == "local" && secure) {
		return nil, fmt.Errorf("missing or invalid configuration: REFLINE_DEPLOYMENT_MODE")
	}
	value, _ := lookup("LOGIN_PROXY_HMAC_KEY")
	if mode == "vercel" && hosted != "1" {
		return nil, fmt.Errorf("missing or invalid configuration: VERCEL")
	}
	if value == "" && (mode == "local" || (mode == "self-hosted" && !secure)) {
		return nil, nil
	}
	if mode == "local" {
		return nil, fmt.Errorf("LOGIN_PROXY_HMAC_KEY requires the vercel or self-hosted deployment mode")
	}
	key, err := hex.DecodeString(value)
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("missing or invalid configuration: LOGIN_PROXY_HMAC_KEY")
	}
	return key, nil
}

func LoadAuth(lookup func(string) (string, bool), origin string) (AuthConfig, error) {
	var cfg AuthConfig
	var invalid []string
	value, _ := lookup("GITHUB_CLIENT_ID")
	if strings.TrimSpace(value) == "" {
		invalid = append(invalid, "GITHUB_CLIENT_ID")
	} else {
		cfg.ClientID = value
	}
	value, _ = lookup("GITHUB_CLIENT_SECRET")
	if strings.TrimSpace(value) == "" {
		invalid = append(invalid, "GITHUB_CLIENT_SECRET")
	} else {
		cfg.ClientSecret = value
	}
	value, _ = lookup("SESSION_SECRET")
	if len(value) < 32 {
		invalid = append(invalid, "SESSION_SECRET")
	} else {
		cfg.SessionSecret = []byte(value)
	}
	value, _ = lookup("GITHUB_CALLBACK_URL")
	if value != origin+"/api/v1/auth/github/callback" {
		invalid = append(invalid, "GITHUB_CALLBACK_URL")
	} else {
		cfg.CallbackURL = value
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Hostname() == "" {
		invalid = append(invalid, "APP_ORIGIN")
	} else {
		cfg.SecureCookies = parsed.Scheme == "https"
		if !cfg.SecureCookies && (parsed.Scheme != "http" || (parsed.Hostname() != "localhost" && !net.ParseIP(parsed.Hostname()).IsLoopback())) {
			invalid = append(invalid, "APP_ORIGIN")
		}
	}
	if len(invalid) > 0 {
		return AuthConfig{}, fmt.Errorf("missing or invalid configuration: %s", strings.Join(invalid, ", "))
	}
	return cfg, nil
}

// GitHubAppConfig holds settings for the GitHub App integration. Its user access tokens use the client ID
// and secret in AuthConfig. The optional App private key lets signed webhooks read CI while no user is present.
type GitHubAppConfig struct {
	Slug          string
	WebhookSecret []byte
	TokenKey      []byte
	AppID         int64
	PrivateKey    *rsa.PrivateKey
}

var appSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// parseAppKey accepts the PEM file from GitHub, also with its line breaks written as \n.
func parseAppKey(value string) *rsa.PrivateKey {
	block, _ := pem.Decode([]byte(strings.ReplaceAll(value, `\n`, "\n")))
	if block == nil {
		return nil
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		parsed, _ := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, _ = parsed.(*rsa.PrivateKey)
	}
	if key == nil || key.N.BitLen() < 2048 {
		return nil
	}
	return key
}

func LoadGitHubApp(lookup func(string) (string, bool)) (GitHubAppConfig, error) {
	var cfg GitHubAppConfig
	var invalid []string
	value, _ := lookup("GITHUB_APP_SLUG")
	if len(value) > 100 || !appSlug.MatchString(value) {
		invalid = append(invalid, "GITHUB_APP_SLUG")
	} else {
		cfg.Slug = value
	}
	value, _ = lookup("GITHUB_WEBHOOK_SECRET")
	if len(value) < 32 {
		invalid = append(invalid, "GITHUB_WEBHOOK_SECRET")
	} else {
		cfg.WebhookSecret = []byte(value)
	}
	value, _ = lookup("TOKEN_ENCRYPTION_KEY")
	if key, err := hex.DecodeString(value); err != nil || len(key) != 32 {
		invalid = append(invalid, "TOKEN_ENCRYPTION_KEY")
	} else {
		cfg.TokenKey = key
	}
	if value, _ = lookup("GITHUB_APP_PRIVATE_KEY"); value != "" {
		if cfg.PrivateKey = parseAppKey(value); cfg.PrivateKey == nil {
			invalid = append(invalid, "GITHUB_APP_PRIVATE_KEY")
		}
		id, _ := lookup("GITHUB_APP_ID")
		if number, err := strconv.ParseInt(id, 10, 64); err != nil || number < 1 {
			invalid = append(invalid, "GITHUB_APP_ID")
		} else {
			cfg.AppID = number
		}
	}
	if len(invalid) > 0 {
		return GitHubAppConfig{}, fmt.Errorf("missing or invalid configuration: %s", strings.Join(invalid, ", "))
	}
	return cfg, nil
}

// canonicalOrigin matches the Origin header that browsers send: lowercase host without a default port.
func canonicalOrigin(origin *url.URL) string {
	host := strings.ToLower(origin.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := origin.Port()
	if port == "" || (origin.Scheme == "https" && port == "443") || (origin.Scheme == "http" && port == "80") {
		return origin.Scheme + "://" + host
	}
	return origin.Scheme + "://" + host + ":" + port
}

// Load validates the foundation settings without including values in errors.
func Load(lookup func(string) (string, bool)) (Config, error) {
	var cfg Config
	var invalid []string
	portValue, present := lookup("PORT")
	if !present || portValue == "" {
		portValue = "8100"
	}
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		invalid = append(invalid, "PORT")
	} else {
		cfg.Address = ":" + strconv.Itoa(port)
	}

	originValue, _ := lookup("APP_ORIGIN")
	origin, err := url.Parse(originValue)
	if err != nil || origin.Hostname() == "" || (origin.Scheme != "http" && origin.Scheme != "https") ||
		origin.User != nil || (origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		invalid = append(invalid, "APP_ORIGIN")
	} else {
		cfg.AppOrigin = canonicalOrigin(origin)
	}

	databaseValue, _ := lookup("DATABASE_URL")
	databaseURL, err := url.Parse(databaseValue)
	if err != nil || databaseURL.Hostname() == "" || (databaseURL.Scheme != "postgres" && databaseURL.Scheme != "postgresql") ||
		databaseURL.Path == "" || databaseURL.Path == "/" || databaseURL.Fragment != "" {
		invalid = append(invalid, "DATABASE_URL")
	} else {
		cfg.DatabaseURL = databaseValue
	}

	migrationValue, _ := lookup("DATABASE_MIGRATION_URL")
	if migrationValue == "" {
		cfg.DatabaseMigrationURL = cfg.DatabaseURL
	} else {
		migrationURL, err := url.Parse(migrationValue)
		if err != nil || migrationURL.Hostname() == "" || (migrationURL.Scheme != "postgres" && migrationURL.Scheme != "postgresql") ||
			migrationURL.Path == "" || migrationURL.Path == "/" || migrationURL.Fragment != "" {
			invalid = append(invalid, "DATABASE_MIGRATION_URL")
		} else {
			cfg.DatabaseMigrationURL = migrationValue
			cfg.migrationExplicit = true
		}
	}

	if len(invalid) > 0 {
		return Config{}, fmt.Errorf("missing or invalid configuration: %s", strings.Join(invalid, ", "))
	}
	return cfg, nil
}
