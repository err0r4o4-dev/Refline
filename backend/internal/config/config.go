package config

import (
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type Config struct {
	Address     string
	AppOrigin   string
	DatabaseURL string
}

type AuthConfig struct {
	ClientID      string
	ClientSecret  string
	CallbackURL   string
	SessionSecret []byte
	SecureCookies bool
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
// and secret in AuthConfig, so the App private key is not needed.
type GitHubAppConfig struct {
	Slug          string
	WebhookSecret []byte
	TokenKey      []byte
}

var appSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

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

	if len(invalid) > 0 {
		return Config{}, fmt.Errorf("missing or invalid configuration: %s", strings.Join(invalid, ", "))
	}
	return cfg, nil
}
