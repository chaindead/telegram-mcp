package app

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
)

func sendingAccount(t *testing.T, bot *kernel.BotLogin) *Account {
	t.Helper()
	kc := &kernel.Client{Bus: eventbus.New(), Bot: bot}
	kc.SetSendPolicy(kernel.SendPolicy{Enabled: true})
	a, err := NewAccount(kc)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// Every tool kept for bot accounts exists, so a rename cannot drop it.
func TestBotAccountToolsExist(t *testing.T) {
	all := map[string]bool{}
	for _, tool := range sendingAccount(t, nil).Tools() {
		all[tool.Name] = true
	}
	for name := range botAccountTools {
		if !all[name] {
			t.Errorf("botAccountTools lists %s, which no module offers", name)
		}
	}
}

func TestBotAccountGetsBotTools(t *testing.T) {
	user := sendingAccount(t, nil).Tools()
	bot := sendingAccount(t, &kernel.BotLogin{ID: 1, Username: "shop_bot"}).Tools()

	names := map[string]bool{}
	for _, tool := range bot {
		names[tool.Name] = true
		if !botAccountTools[tool.Name] && !strings.HasPrefix(tool.Name, "tg_bot_") {
			t.Errorf("bot account got %s", tool.Name)
		}
	}
	for _, want := range []string{"tg_send_message", "tg_ban_user", "tg_bot_send_message", "tg_bot_send_media", "tg_me"} {
		if !names[want] {
			t.Errorf("bot account is missing %s", want)
		}
	}
	for _, userOnly := range []string{"tg_dialogs", "tg_get_history", "tg_search", "tg_list_contacts", "tg_send"} {
		if names[userOnly] {
			t.Errorf("bot account must not get %s", userOnly)
		}
	}
	if len(bot) >= len(user) {
		t.Fatalf("bot account has %d tools, user account %d", len(bot), len(user))
	}

	// User accounts keep every tool, the Bot API ones included.
	hasBotTools := false
	for _, tool := range user {
		hasBotTools = hasBotTools || tool.Name == "tg_bot_send_message"
	}
	if !hasBotTools {
		t.Fatal("user accounts must offer the tg_bot_* tools (for TG_BOT_TOKENS)")
	}
}
