package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadAIOptionalAndConfigured(t *testing.T) {
	cfg, err := LoadAI(lookup(nil))
	if err != nil || cfg.Enabled {
		t.Fatal("empty AI settings should keep manual entry available")
	}
	cfg, err = LoadAI(lookup(map[string]string{"AI_BASE_URL": "https://router.example/v1/", "AI_API_KEY": "fixture-key", "AI_MODEL": "LLM-Model", "AI_TIMEOUT": "5s", "AI_DAILY_LIMIT": "20"}))
	if err != nil || !cfg.Enabled || cfg.BaseURL != "https://router.example/v1" || cfg.Model != "LLM-Model" || cfg.Timeout != 5*time.Second || cfg.DailyLimit != 20 {
		t.Fatalf("valid AI settings rejected: %v", err)
	}
}

func TestLoadAIRejectsPartialOrInvalidSettings(t *testing.T) {
	for _, item := range []struct{ key, value string }{{"AI_BASE_URL", "https://fixture-secret@router.example/v1"}, {"AI_BASE_URL", "http://router.example/v1"}, {"AI_BASE_URL", "https://router.example:99999/v1"}, {"AI_API_KEY", ""}, {"AI_MODEL", ""}, {"AI_TIMEOUT", "0s"}, {"AI_DAILY_LIMIT", "0"}} {
		values := map[string]string{"AI_BASE_URL": "https://router.example/v1", "AI_API_KEY": "fixture-key", "AI_MODEL": "LLM-Model", "AI_TIMEOUT": "5s", "AI_DAILY_LIMIT": "20"}
		values[item.key] = item.value
		_, err := LoadAI(lookup(values))
		if err == nil || !strings.Contains(err.Error(), item.key) || strings.Contains(err.Error(), "fixture-secret") || strings.Contains(err.Error(), "fixture-key") {
			t.Fatalf("expected safe configuration error for %s", item.key)
		}
	}
}

func TestCloudflareRequiresBoundedGlobalLimit(t *testing.T) {
	values := map[string]string{
		"AI_BASE_URL": "https://api.cloudflare.com/client/v4/accounts/" + strings.Repeat("a", 32) + "/ai/v1",
		"AI_API_KEY":  "fixture-key", "AI_MODEL": "@cf/meta/llama-3.3-70b-instruct-fp8-fast",
		"AI_TIMEOUT": "5s", "AI_DAILY_LIMIT": "10",
	}
	if _, err := LoadAI(lookup(values)); err == nil || !strings.Contains(err.Error(), "AI_GLOBAL_DAILY_LIMIT") {
		t.Fatal("Cloudflare must require a global request budget")
	}
	values["AI_GLOBAL_DAILY_LIMIT"] = "20"
	if _, err := LoadAI(lookup(values)); err == nil || !strings.Contains(err.Error(), "AI_CLOUDFLARE_FREE_PLAN_CONFIRMED") {
		t.Fatal("Cloudflare must require operator confirmation of the free plan")
	}
	values["AI_CLOUDFLARE_FREE_PLAN_CONFIRMED"] = "true"
	if cfg, err := LoadAI(lookup(values)); err != nil || cfg.GlobalDailyLimit != 20 {
		t.Fatal("bounded Cloudflare configuration rejected")
	}
	values["AI_GLOBAL_DAILY_LIMIT"] = "21"
	if _, err := LoadAI(lookup(values)); err == nil {
		t.Fatal("Cloudflare request ceiling must be enforced")
	}
}

func TestHostedAIOnlyAllowsCloudflare(t *testing.T) {
	values := map[string]string{
		"REFLINE_DEPLOYMENT_MODE": "vercel", "AI_BASE_URL": "https://router.example/v1",
		"AI_API_KEY": "fixture-key", "AI_MODEL": "LLM-Model", "AI_TIMEOUT": "5s", "AI_DAILY_LIMIT": "5",
	}
	if _, err := LoadAI(lookup(values)); err == nil || !strings.Contains(err.Error(), "AI_BASE_URL") {
		t.Fatal("hosted AI must not use another provider")
	}
	values["AI_BASE_URL"] = "https://api.cloudflare.com/client/v4/accounts/invalid-account/ai/v1"
	values["AI_MODEL"] = "@cf/meta/llama-3.3-70b-instruct-fp8-fast"
	values["AI_GLOBAL_DAILY_LIMIT"] = "10"
	values["AI_CLOUDFLARE_FREE_PLAN_CONFIRMED"] = "true"
	if _, err := LoadAI(lookup(values)); err == nil || !strings.Contains(err.Error(), "AI_BASE_URL") {
		t.Fatal("invalid Workers AI account path accepted")
	}
}
