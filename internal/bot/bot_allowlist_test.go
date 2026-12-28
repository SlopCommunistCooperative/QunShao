package bot

import (
	"maps"
	"strings"
	"testing"
)

func TestBotAllowlist(t *testing.T) {
	env := map[string]string{"CHAT_IDS": "-100"}
	get := func(key string) string { return env[key] }
	for value, want := range map[string]map[int64]bool{
		"":                     nil,
		"  \t ":                nil,
		"42":                   {42: true},
		" 42, 5000000001 ,42 ": {42: true, 5000000001: true},
	} {
		env["BOT_ALLOWLIST"] = value
		cfg, err := ParseSettings(get)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(cfg.BotAllowlist, want) {
			t.Errorf("BOT_ALLOWLIST %q yielded %v", value, cfg.BotAllowlist)
		}
	}
}

func TestBotAllowlistRejectsInvalidEntries(t *testing.T) {
	env := map[string]string{"CHAT_IDS": "-100"}
	for _, entry := range []string{"-100", "0", "+17", "1.5", "1 2", "@examplebot", "", " ", ",42", "9223372036854775808"} {
		env["BOT_ALLOWLIST"] = "5000000001," + entry
		cfg, err := ParseSettings(func(key string) string { return env[key] })
		if err == nil || len(cfg.BotAllowlist) != 0 {
			t.Fatalf("accepted part or all of a list with invalid entry %q", entry)
		}
		if !strings.Contains(err.Error(), "BOT_ALLOWLIST") || strings.ContainsAny(err.Error(), "0123456789@") {
			t.Fatalf("expected error identifying only the setting, got %v", err)
		}
	}
}
