//go:build live

package ai_test

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"refline/backend/internal/ai"
	"refline/backend/internal/config"
	"refline/backend/internal/workspace"
)

// TestLiveBranchNaming is an explicit, two-request smoke test using synthetic data.
func TestLiveBranchNaming(t *testing.T) {
	if os.Getenv("REFLINE_AI_LIVE_SMOKE") != "true" {
		t.Skip("explicit live smoke opt-in required")
	}
	cfg, err := config.LoadAI(os.LookupEnv)
	if err != nil || !cfg.Enabled {
		t.Fatal("AI smoke configuration unavailable")
	}
	endpoint, err := url.Parse(cfg.BaseURL)
	if err != nil {
		t.Fatal("invalid AI endpoint")
	}
	if endpoint.Hostname() != "api.cloudflare.com" && endpoint.Hostname() != "localhost" && endpoint.Hostname() != "127.0.0.1" {
		t.Fatal("smoke endpoint must be Cloudflare or local 9Router")
	}
	client := ai.NewClient(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.Timeout)
	for _, sample := range []struct {
		locale string
		title  string
	}{
		{locale: "en", title: "Fix login redirect"},
		{locale: "th", title: "แก้ไขการเปลี่ยนเส้นทางหลังเข้าสู่ระบบ"},
	} {
		if !t.Run(sample.locale, func(t *testing.T) {
			const template = "{type}/{task_number}-{slug}"
			ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
			defer cancel()
			start := time.Now()
			name, usage, err := client.SuggestWithUsage(ctx, ai.Input{Title: sample.title, TaskNumber: 24, Type: "fix", Template: template})
			if err != nil || workspace.ValidateBranchName(template, "fix", 24, name) != nil {
				t.Fatal("provider failed to produce a valid synthetic branch name")
			}
			t.Logf("valid branch name, latency=%s", time.Since(start))
			if usage != nil {
				t.Logf("provider-reported tokens: input=%d output=%d total=%d", usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens)
			} else {
				t.Log("provider token usage unavailable")
			}
		}) {
			return
		}
	}
}
