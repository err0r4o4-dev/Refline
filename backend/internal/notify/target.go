// Package notify tells a workspace's Discord and Slack channels about merges, conflicts and failed CI.
package notify

import (
	"errors"
	"regexp"
	"strings"
)

// The patterns allow nothing but the identifiers to vary, so a URL cannot point to another host or path.
var (
	discordPattern = regexp.MustCompile(`^https://discord\.com/api/webhooks/([0-9]{15,22})/([A-Za-z0-9_-]{20,200})$`)
	slackPattern   = regexp.MustCompile(`^https://hooks\.slack\.com/services/(T[A-Z0-9]{1,30})/(B[A-Z0-9]{1,30})/([A-Za-z0-9]{10,100})$`)
)

var errURL = errors.New("unsupported webhook URL")

// ParseURL accepts only the incoming webhook URL of the provider and rebuilds it from its validated parts.
func ParseURL(provider, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	switch provider {
	case "discord":
		if parts := discordPattern.FindStringSubmatch(raw); parts != nil {
			return "https://discord.com/api/webhooks/" + parts[1] + "/" + parts[2], nil
		}
	case "slack":
		if parts := slackPattern.FindStringSubmatch(raw); parts != nil {
			return "https://hooks.slack.com/services/" + parts[1] + "/" + parts[2] + "/" + parts[3], nil
		}
	}
	return "", errURL
}
