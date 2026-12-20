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
