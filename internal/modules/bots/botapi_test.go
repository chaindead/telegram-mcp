package bots

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
)

const fakeBotToken = "123:SECRET"

// fakeBotAPI answers getMe as @shop_bot and records the other calls.
func fakeBotAPI(t *testing.T, fail string) (*httptest.Server, *[]string, *[]map[string]any) {
	t.Helper()
	var methods []string
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/bot"+fakeBotToken+"/") {
			_ = json.NewEncoder(w).Encode(botAPIResult{OK: false, Description: "Unauthorized"})
			return
		}
		method := strings.TrimPrefix(r.URL.Path, "/bot"+fakeBotToken+"/")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		methods = append(methods, method)
		bodies = append(bodies, body)
		switch {
		case method == fail:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": "Bad Request: token " + fakeBotToken + " is broken"})
		case method == "getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"username": "Shop_Bot"}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &methods, &bodies
}

func botClient(base string) *Module {
	c := New(&kernel.Client{})
	c.SetBotTokens([]string{" " + fakeBotToken + " ", ""})
	c.bots.base = base
	return c
}

func TestSetBotCommands(t *testing.T) {
	srv, methods, bodies := fakeBotAPI(t, "")
	c := botClient(srv.URL)

	rsp, err := c.SetBotCommands(SetBotCommandsArguments{
		Bot:          "@shop_bot",
		Commands:     []BotCommandArg{{Command: "/start", Description: "Start"}, {Command: "price", Description: "Prices"}},
		Scope:        "all_private_chats",
		LanguageCode: "uk",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[SetBotCommandsResponse](t, rsp.Content[0].TextContent.Text)
	if !got.Done || got.Commands != 2 || got.Scope != "all_private_chats" || got.Bot != "@shop_bot" {
		t.Fatalf("%+v", got)
	}
	if strings.Join(*methods, ",") != "getMe,setMyCommands" {
		t.Fatalf("calls: %v", *methods)
	}
	body := (*bodies)[1]
	cmds := body["commands"].([]any)
	if cmds[0].(map[string]any)["command"] != "start" || body["language_code"] != "uk" || body["scope"].(map[string]any)["type"] != "all_private_chats" {
		t.Fatalf("body: %v", body)
	}

	// An empty list removes the commands; getMe is not repeated.
	if _, err := c.SetBotCommands(SetBotCommandsArguments{Bot: "shop_bot"}); err != nil {
		t.Fatal(err)
	}
	if (*methods)[2] != "deleteMyCommands" || len(*methods) != 3 {
		t.Fatalf("calls: %v", *methods)
	}
}

func TestSetBotCommandsRefusals(t *testing.T) {
	if _, err := New(&kernel.Client{}).SetBotCommands(SetBotCommandsArguments{Bot: "x"}); err == nil || !strings.Contains(err.Error(), "TG_BOT_TOKENS") {
		t.Fatalf("no tokens: %v", err)
	}

	srv, methods, _ := fakeBotAPI(t, "setMyCommands")
	c := botClient(srv.URL)
	bad := []SetBotCommandsArguments{
		{Bot: "shop_bot", Commands: []BotCommandArg{{Command: "Start", Description: "x"}}},
		{Bot: "shop_bot", Commands: []BotCommandArg{{Command: "a", Description: ""}}},
		{Bot: "shop_bot", Commands: []BotCommandArg{{Command: "a", Description: "x"}, {Command: "/a", Description: "y"}}},
		{Bot: "shop_bot", Scope: "everyone"},
		{Bot: "shop_bot", LanguageCode: "ukr"},
	}
	for _, args := range bad {
		if _, err := c.SetBotCommands(args); err == nil {
			t.Errorf("%+v: want error", args)
		}
	}
	if len(*methods) != 0 {
		t.Fatalf("invalid input must not reach the Bot API: %v", *methods)
	}

	_, err := c.SetBotCommands(SetBotCommandsArguments{Bot: "other_bot"})
	if err == nil || !strings.Contains(err.Error(), "@shop_bot") {
		t.Fatalf("unknown bot: %v", err)
	}

	_, err = c.SetBotCommands(SetBotCommandsArguments{Bot: "shop_bot", Commands: []BotCommandArg{{Command: "a", Description: "x"}}})
	if err == nil || strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "<token>") {
		t.Fatalf("API errors must hide the token: %v", err)
	}
}

func TestBotAPIErrorHidesToken(t *testing.T) {
	c := botClient("http://127.0.0.1:1") // nothing listens here
	_, err := c.SetBotCommands(SetBotCommandsArguments{Bot: "shop_bot"})
	if err == nil || strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("network errors must not show the URL: %v", err)
	}
}
