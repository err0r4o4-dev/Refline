package config

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// AIConfig is optional so installations without a gateway can support manual naming.
type AIConfig struct {
	Enabled          bool
	BaseURL          string
	APIKey           string
	Model            string
	Timeout          time.Duration
	DailyLimit       int32
	GlobalDailyLimit int32
}

var workersAIPath = regexp.MustCompile(`^/client/v4/accounts/[a-fA-F0-9]{32}/ai/v1/?$`)

func LoadAI(lookup func(string) (string, bool)) (AIConfig, error) {
	base, _ := lookup("AI_BASE_URL")
	key, _ := lookup("AI_API_KEY")
	model, _ := lookup("AI_MODEL")
	timeout, _ := lookup("AI_TIMEOUT")
	limit, _ := lookup("AI_DAILY_LIMIT")
	globalLimit, _ := lookup("AI_GLOBAL_DAILY_LIMIT")
	freePlanConfirmed, _ := lookup("AI_CLOUDFLARE_FREE_PLAN_CONFIRMED")
	if base == "" && key == "" && model == "" && timeout == "" && limit == "" && globalLimit == "" {
		return AIConfig{}, nil
	}
	cfg := AIConfig{Enabled: true}
	var invalid []string
	parsed, err := url.Parse(base)
	if err != nil || !validAIEndpoint(parsed) {
		invalid = append(invalid, "AI_BASE_URL")
	} else {
		cfg.BaseURL = strings.TrimRight(base, "/")
	}
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
		invalid = append(invalid, "AI_API_KEY")
	} else {
		cfg.APIKey = key
	}
	if model == "" || len(model) > 128 || strings.TrimSpace(model) != model || strings.ContainsAny(model, "\r\n\x00") {
		invalid = append(invalid, "AI_MODEL")
	} else {
		cfg.Model = model
	}
	duration, err := time.ParseDuration(timeout)
	if err != nil || duration <= 0 || duration > 10*time.Second {
		invalid = append(invalid, "AI_TIMEOUT")
	} else {
		cfg.Timeout = duration
	}
	count, err := strconv.ParseInt(limit, 10, 32)
	if err != nil || count <= 0 {
		invalid = append(invalid, "AI_DAILY_LIMIT")
	} else {
		cfg.DailyLimit = int32(count)
	}
	cloudflare := parsed != nil && strings.EqualFold(strings.TrimSuffix(parsed.Hostname(), "."), "api.cloudflare.com")
	mode, _ := lookup("REFLINE_DEPLOYMENT_MODE")
	if mode == "vercel" && !cloudflare {
		invalid = append(invalid, "AI_BASE_URL")
	}
	if cloudflare || globalLimit != "" {
		count, err := strconv.ParseInt(globalLimit, 10, 32)
		if err != nil || count <= 0 || (cloudflare && count > 20) {
			invalid = append(invalid, "AI_GLOBAL_DAILY_LIMIT")
		} else {
			cfg.GlobalDailyLimit = int32(count)
		}
	}
	if cloudflare {
		if freePlanConfirmed != "true" {
			invalid = append(invalid, "AI_CLOUDFLARE_FREE_PLAN_CONFIRMED")
		}
		if parsed.Scheme != "https" || (parsed.Port() != "" && parsed.Port() != "443") || parsed.RawPath != "" || !workersAIPath.MatchString(parsed.Path) {
			invalid = append(invalid, "AI_BASE_URL")
		}
		switch model {
		case "@cf/meta/llama-3.1-8b-instruct-fp8-fast", "@cf/meta/llama-3.3-70b-instruct-fp8-fast", "@cf/qwen/qwen3-30b-a3b-fp8":
		default:
			invalid = append(invalid, "AI_MODEL")
		}
	}
	if len(invalid) > 0 {
		return AIConfig{}, fmt.Errorf("missing or invalid configuration: %s", strings.Join(invalid, ", "))
	}
	return cfg, nil
}

func validAIEndpoint(parsed *url.URL) bool {
	if parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || !strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/v1") {
		return false
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return false
		}
	}
	if parsed.Scheme == "https" {
		return true
	}
	host := parsed.Hostname()
	return parsed.Scheme == "http" && (host == "localhost" || host == "host.docker.internal" || net.ParseIP(host).IsLoopback())
}
