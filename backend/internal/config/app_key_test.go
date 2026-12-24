package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"maps"
	"strings"
	"testing"
)

func encodePEM(kind string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}))
}

func TestGitHubAppKeyIsOptionalAndChecked(t *testing.T) {
	base := map[string]string{"GITHUB_APP_SLUG": "refline-dev", "GITHUB_WEBHOOK_SECRET": strings.Repeat("w", 32), "TOKEN_ENCRYPTION_KEY": strings.Repeat("ab", 32)}
	load := func(id, key string) (GitHubAppConfig, error) {
		values := maps.Clone(base)
		values["GITHUB_APP_ID"], values["GITHUB_APP_PRIVATE_KEY"] = id, key
		return LoadGitHubApp(lookup(values))
	}
	if cfg, err := load("", ""); err != nil || cfg.AppID != 0 || cfg.PrivateKey != nil {
		t.Fatalf("the App key must be optional: %v", err)
	}
	// The ID was listed in the sample configuration before the key was used.
	if cfg, err := load("77", ""); err != nil || cfg.PrivateKey != nil {
		t.Fatalf("an ID without a key must leave the feature off: %v", err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkcs1 := encodePEM("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pkcs8 := encodePEM("PRIVATE KEY", der)
	for name, value := range map[string]string{"PKCS1": pkcs1, "PKCS8": pkcs8, "escaped line breaks": strings.ReplaceAll(pkcs1, "\n", `\n`), "Windows line breaks": strings.ReplaceAll(pkcs1, "\n", "\r\n")} {
		if cfg, err := load("77", value); err != nil || cfg.AppID != 77 || !key.Equal(cfg.PrivateKey) {
			t.Errorf("%s key rejected: %v", name, err)
		}
	}
	curve, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	curveDER, _ := x509.MarshalPKCS8PrivateKey(curve)
	t.Setenv("GODEBUG", "rsa1024min=0")
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ id, key, variable string }{
		"key without ID": {"", pkcs1, "GITHUB_APP_ID"},
		"zero ID": {"0", pkcs1, "GITHUB_APP_ID"}, "text ID": {"secret-id", pkcs1, "GITHUB_APP_ID"},
		"no PEM": {"77", "secret-value", "GITHUB_APP_PRIVATE_KEY"}, "other algorithm": {"77", encodePEM("PRIVATE KEY", curveDER), "GITHUB_APP_PRIVATE_KEY"},
		"small key": {"77", encodePEM("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(small)), "GITHUB_APP_PRIVATE_KEY"},
	} {
		_, err := load(test.id, test.key)
		if err == nil || !strings.Contains(err.Error(), test.variable) {
			t.Errorf("%s = %v, want %s", name, err, test.variable)
			continue
		}
		if strings.Contains(err.Error(), "secret-") || strings.Contains(err.Error(), "BEGIN") {
			t.Errorf("%s: the error shows a value", name)
		}
	}
}
