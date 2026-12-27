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

func TestSeparateMigrationURL(t *testing.T) {
	values := map[string]string{
		"APP_ORIGIN":             "https://example.com",
		"DATABASE_URL":           "postgres://refline@pool.example/refline",
		"DATABASE_MIGRATION_URL": "postgres://refline@direct.example/refline",
	}
	cfg, err := Load(lookup(values))
	if err != nil || cfg.DatabaseMigrationURL != values["DATABASE_MIGRATION_URL"] {
		t.Fatal("direct migration URL must be independent from runtime URL")
	}
	delete(values, "DATABASE_MIGRATION_URL")
	cfg, err = Load(lookup(values))
	if err != nil || cfg.DatabaseMigrationURL != values["DATABASE_URL"] {
		t.Fatal("local migration must retain existing runtime URL fallback")
	}
	values["DATABASE_MIGRATION_URL"] = "invalid-connection"
	if _, err := Load(lookup(values)); err == nil || !strings.Contains(err.Error(), "DATABASE_MIGRATION_URL") {
		t.Fatal("invalid migration URL must be rejected")
	}
}

func TestMigrationRejectsNeonPooledURL(t *testing.T) {
	values := map[string]string{
		"APP_ORIGIN":   "https://example.com",
		"DATABASE_URL": "postgres://refline@ep-fixture-pooler.us-east-2.aws.neon.tech/refline",
	}
	cfg, err := Load(lookup(values))
	if err != nil {
		t.Fatal("runtime must accept pooled URL without migration credentials")
	}
	if _, err := cfg.MigrationDSN(); err == nil {
		t.Fatal("migration must not use Neon transaction pooler")
	}
	values["DATABASE_URL"] = "postgres://refline@database.example/refline"
	cfg, err = Load(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.MigrationDSN(); err == nil {
		t.Fatal("remote migration must explicitly declare a direct connection")
	}
	values["DATABASE_MIGRATION_URL"] = "postgres://refline@ep-fixture.us-east-2.aws.neon.tech/refline"
	cfg, err = Load(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if dsn, err := cfg.MigrationDSN(); err != nil || dsn != values["DATABASE_MIGRATION_URL"] {
		t.Fatal("migration must use direct connection")
	}
}

func TestHostedLoginProxyRequiresKey(t *testing.T) {
	if key, err := LoadLoginProxyKey(lookup(nil)); err != nil || len(key) != 0 {
		t.Fatal("local configuration should not require hosted proxy key")
	}
	if _, err := LoadLoginProxyKey(lookup(map[string]string{"VERCEL": "1", "REFLINE_DEPLOYMENT_MODE": "vercel"})); err == nil || !strings.Contains(err.Error(), "LOGIN_PROXY_HMAC_KEY") {
		t.Fatal("hosted configuration must require a proxy key")
	}
	if key, err := LoadLoginProxyKey(lookup(map[string]string{"VERCEL": "1", "REFLINE_DEPLOYMENT_MODE": "vercel", "LOGIN_PROXY_HMAC_KEY": strings.Repeat("01", 32)})); err != nil || len(key) != 32 {
		t.Fatal("valid hosted key rejected")
	}
	if _, err := LoadLoginProxyKey(lookup(map[string]string{"LOGIN_PROXY_HMAC_KEY": strings.Repeat("01", 32)})); err == nil {
		t.Fatal("proxy identity must not be enabled outside its trusted environment")
	}
	if _, err := LoadLoginProxyKey(lookup(map[string]string{"APP_ORIGIN": "https://refline.example.com"})); err == nil || !strings.Contains(err.Error(), "REFLINE_DEPLOYMENT_MODE") {
		t.Fatal("public origin must not silently use local login limits")
	}
	if _, err := LoadLoginProxyKey(lookup(map[string]string{"REFLINE_DEPLOYMENT_MODE": "vercel", "LOGIN_PROXY_HMAC_KEY": strings.Repeat("01", 32)})); err == nil {
		t.Fatal("hosted mode must fail closed when system environment is absent")
	}
	vm := map[string]string{"REFLINE_DEPLOYMENT_MODE": "self-hosted", "APP_ORIGIN": "https://refline.example.com"}
	if _, err := LoadLoginProxyKey(lookup(vm)); err == nil || !strings.Contains(err.Error(), "LOGIN_PROXY_HMAC_KEY") {
		t.Fatal("self-hosted HTTPS must require a proxy key")
	}
	vm["LOGIN_PROXY_HMAC_KEY"] = "short"
	if _, err := LoadLoginProxyKey(lookup(vm)); err == nil || !strings.Contains(err.Error(), "LOGIN_PROXY_HMAC_KEY") || strings.Contains(err.Error(), "short") {
		t.Fatal("self-hosted HTTPS must refuse an invalid key by name only")
	}
	vm["LOGIN_PROXY_HMAC_KEY"] = strings.Repeat("01", 32)
	if key, err := LoadLoginProxyKey(lookup(vm)); err != nil || len(key) != 32 {
		t.Fatal("valid self-hosted key rejected")
	}
	vm["VERCEL"] = "1"
	if _, err := LoadLoginProxyKey(lookup(vm)); err == nil {
		t.Fatal("self-hosted mode must not run on Vercel")
	}
	local := map[string]string{"REFLINE_DEPLOYMENT_MODE": "self-hosted", "APP_ORIGIN": "http://localhost:3100"}
	if key, err := LoadLoginProxyKey(lookup(local)); err != nil || len(key) != 0 {
		t.Fatal("self-hosted HTTP must work without a key")
	}
	local["LOGIN_PROXY_HMAC_KEY"] = "short"
	if _, err := LoadLoginProxyKey(lookup(local)); err == nil {
		t.Fatal("self-hosted HTTP must refuse an invalid key")
	}
}
