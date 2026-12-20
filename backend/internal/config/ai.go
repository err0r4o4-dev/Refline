package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AIConfig is optional so installations without a gateway can support manual naming.
type AIConfig struct {
	Enabled    bool
	BaseURL    string
	APIKey     string
	Model      string
	Timeout    time.Duration
	DailyLimit int32
}

func LoadAI(lookup func(string) (string, bool)) (AIConfig, error) {
	base, _ := lookup("AI_BASE_URL")
	key, _ := lookup("AI_API_KEY")
	model, _ := lookup("AI_MODEL")
	timeout, _ := lookup("AI_TIMEOUT")
	limit, _ := lookup("AI_DAILY_LIMIT")
	if base == "" && key == "" && model == "" && timeout == "" && limit == "" {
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
