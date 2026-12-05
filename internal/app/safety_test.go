package app

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
)

func TestExposure(t *testing.T) {
	type check struct {
		name string
		tier kernel.Tier
		want bool
	}
	cases := []struct {
		spec   string
		checks []check
	}{
		{"", []check{{"tg_me", kernel.TierRead, true}, {"tg_send", kernel.TierWrite, true}, {"tg_delete_message", kernel.TierDestructive, false}}},
		{"default", []check{{"tg_send", kernel.TierWrite, true}, {"tg_ban_user", kernel.TierDestructive, false}}},
		{"read-only", []check{{"tg_me", kernel.TierRead, true}, {"tg_send", kernel.TierWrite, false}}},
		{"all", []check{{"tg_ban_user", kernel.TierDestructive, true}}},
		// chigwell-style names without the prefix, adding and removing.
		{"read-only+send_message,tg_pin_message-dialogs", []check{
			{"tg_send_message", kernel.TierWrite, true},
			{"tg_pin_message", kernel.TierWrite, true},
			{"tg_dialogs", kernel.TierRead, false},
			{"tg_me", kernel.TierRead, true},
			{"tg_read", kernel.TierWrite, false},
		}},
		{"default+delete_message", []check{{"tg_delete_message", kernel.TierDestructive, true}, {"tg_ban_user", kernel.TierDestructive, false}}},
		// Removal wins over addition.
		{"all-ban_user+ban_user", []check{{"tg_ban_user", kernel.TierDestructive, false}}},
	}

	for _, c := range cases {
		e, err := kernel.ParseExposure(c.spec)
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		for _, ch := range c.checks {
			if got := e.Allows(ch.name, ch.tier); got != ch.want {
				t.Errorf("%q: Allows(%s) = %v, want %v", c.spec, ch.name, got, ch.want)
			}
		}
	}

	if _, err := kernel.ParseExposure("everything"); err == nil {
		t.Error("unknown base must fail")
	}

	e, _ := kernel.ParseExposure("read-only+tg_me,typo_tool")
	exposed, unknown := e.Filter([]kernel.Tool{{Name: "tg_me", Tier: kernel.TierRead}, {Name: "tg_send", Tier: kernel.TierWrite}})
	if len(exposed) != 1 || len(unknown) != 1 || unknown[0] != "typo_tool" {
		t.Fatalf("exposed %v unknown %v", exposed, unknown)
	}
}

func TestToolsHaveTiers(t *testing.T) {
	c, err := NewAccount(&kernel.Client{Bus: eventbus.New()})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range c.Tools() {
		if tool.Description == "" || tool.Handler == nil {
			t.Errorf("%s: missing description or handler", tool.Name)
		}
		if names[tool.Name] {
			t.Errorf("duplicate tool %s", tool.Name)
		}
		names[tool.Name] = true
	}
	if names["tg_send_message"] {
		t.Error("tg_send_message must only exist when sending is enabled")
	}

	c.Kernel.SetSendPolicy(kernel.SendPolicy{Enabled: true, MaxPerHour: 20})
	found := false
	for _, tool := range c.Tools() {
		if tool.Name == "tg_send_message" {
			found = tool.Tier == kernel.TierWrite
		}
	}
	if !found {
		t.Error("tg_send_message must be a write tool when sending is enabled")
	}
}
