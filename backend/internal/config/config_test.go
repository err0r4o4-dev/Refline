package config

import (
	"strings"
	"testing"
)

func lookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestLoadValidConfiguration(t *testing.T) {
	cfg, err := Load(lookup(map[string]string{
		"PORT": "8100", "APP_ORIGIN": "http://localhost:3100",
		"DATABASE_URL": "postgres://refline@localhost:5433/refline?sslmode=disable",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != ":8100" || cfg.AppOrigin != "http://localhost:3100" || !strings.HasPrefix(cfg.DatabaseURL, "postgres://") {
		t.Fatal("configuration does not match the local development target")
	}
}

func TestLoadNormalizesOriginLikeBrowsers(t *testing.T) {
	for value, want := range map[string]string{
		"https://Example.com": "https://example.com", "https://example.com:443/": "https://example.com",
		"http://LOCALHOST:80": "http://localhost", "http://[::1]:3100": "http://[::1]:3100", "https://example.com:8443": "https://example.com:8443",
	} {
		cfg, err := Load(lookup(map[string]string{"APP_ORIGIN": value, "DATABASE_URL": "postgres://refline@localhost:5433/refline"}))
		if err != nil || cfg.AppOrigin != want {
			t.Errorf("origin %q = %q, want %q", value, cfg.AppOrigin, want)
		}
	}
}

func TestLoadMissingConfiguration(t *testing.T) {
	_, err := Load(lookup(nil))
	if err == nil || !strings.Contains(err.Error(), "APP_ORIGIN") || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatal("missing configuration must identify both required variable names")
	}
}

func TestLoadRejectsInvalidConfigurationWithoutEchoingValues(t *testing.T) {
	base := map[string]string{"APP_ORIGIN": "http://localhost:3100", "DATABASE_URL": "postgres://refline@localhost:5433/refline"}
	for _, tc := range []struct{ name, value string }{
		{"PORT", "65536"}, {"PORT", "not-a-port"},
		{"APP_ORIGIN", "http://localhost:3100/path"}, {"APP_ORIGIN", "file:///tmp"},
		{"DATABASE_URL", "invalid-database-url"},
	} {
		t.Run(tc.name+"/"+tc.value, func(t *testing.T) {
			values := map[string]string{"APP_ORIGIN": base["APP_ORIGIN"], "DATABASE_URL": base["DATABASE_URL"]}
			values[tc.name] = tc.value
			_, err := Load(lookup(values))
			if err == nil || !strings.Contains(err.Error(), tc.name) || strings.Contains(err.Error(), tc.value) {
				t.Fatal("invalid configuration must report only the variable name")
			}
		})
	}
}

func TestGitHubAppConfigReportsNamesOnly(t *testing.T) {
	values := map[string]string{"GITHUB_APP_SLUG": "refline-dev", "GITHUB_WEBHOOK_SECRET": strings.Repeat("w", 32), "TOKEN_ENCRYPTION_KEY": strings.Repeat("ab", 32)}
	cfg, err := LoadGitHubApp(lookup(values))
	if err != nil || cfg.Slug != "refline-dev" || len(cfg.TokenKey) != 32 {
		t.Fatal("valid App settings rejected")
	}
	for name, value := range map[string]string{"GITHUB_APP_SLUG": "../evil", "GITHUB_WEBHOOK_SECRET": "short-value", "TOKEN_ENCRYPTION_KEY": strings.Repeat("zz", 32)} {
		changed := map[string]string{}
		for key, original := range values {
			changed[key] = original
		}
		changed[name] = value
		if _, err := LoadGitHubApp(lookup(changed)); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), value) {
			t.Errorf("invalid %s must report only its name", name)
		}
	}
}

func TestAuthConfigRequiresCanonicalCallbackAndStrongSecret(t *testing.T) {
	secret := strings.Repeat("x", 32)
	values := map[string]string{"GITHUB_CLIENT_ID": "fixture-client", "GITHUB_CLIENT_SECRET": secret, "SESSION_SECRET": secret, "GITHUB_CALLBACK_URL": "http://localhost:3100/api/v1/auth/github/callback"}
	if _, err := LoadAuth(lookup(values), "http://localhost:3100"); err != nil {
		t.Fatal(err)
	}
	values["GITHUB_CALLBACK_URL"] = "https://other.invalid/api/v1/auth/github/callback"
	values["SESSION_SECRET"] = "short"
	if _, err := LoadAuth(lookup(values), "http://localhost:3100"); err == nil || !strings.Contains(err.Error(), "GITHUB_CALLBACK_URL") || !strings.Contains(err.Error(), "SESSION_SECRET") || strings.Contains(err.Error(), "short") {
		t.Fatal("invalid auth settings must return names only")
	}
}
