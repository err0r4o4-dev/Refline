package notify

import (
	"strings"
	"testing"
)

const (
	discordURL = "https://discord.com/api/webhooks/" + "123456789012345678/abcDEF_123-abcDEF_123-abcDEF_123"
	slackURL   = "https://hooks.slack.com/services/" + "T0ABC123/B0ABC123/abcdefABCDEF123456789012"
)

func TestParseURL(t *testing.T) {
	for provider, valid := range map[string]string{"discord": discordURL, "slack": slackURL} {
		if got, err := ParseURL(provider, " "+valid+"\n"); err != nil || got != valid {
			t.Fatalf("%s = %q, %v", provider, got, err)
		}
		host := map[string]string{"discord": "discord.com", "slack": "hooks.slack.com"}[provider]
		for _, invalid := range []string{
			"", "https://" + host, strings.Replace(valid, "https", "http", 1), strings.Replace(valid, host, host+".evil.test", 1), strings.Replace(valid, host, "evil-"+host, 1),
			strings.Replace(valid, host, host+":443", 1), strings.Replace(valid, host, "user:pass@"+host, 1), strings.Replace(valid, host, host+"@evil.test", 1), strings.Replace(valid, host, "127.0.0.1", 1),
			strings.Replace(valid, host, strings.ToUpper(host), 1), valid + "/", valid + "/github", valid + "?wait=true", valid + "#x", valid + "%2F..", valid + "\nhttps://evil.test", strings.Replace(valid, "https://"+host, "https://"+host+"/..", 1),
			"x" + valid, valid + strings.Repeat("a", 300),
		} {
			if got, err := ParseURL(provider, invalid); err == nil {
				t.Errorf("%s accepted %q as %q", provider, invalid, got)
			}
		}
	}
	if _, err := ParseURL("discord", slackURL); err == nil {
		t.Error("a Slack URL was accepted for Discord")
	}
	if _, err := ParseURL("teams", discordURL); err == nil {
		t.Error("an unknown provider was accepted")
	}
}
