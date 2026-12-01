package tg

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	mcp "github.com/metoro-io/mcp-golang"
)

func TestExposure(t *testing.T) {
	type check struct {
		name string
		tier Tier
		want bool
	}
	cases := []struct {
		spec   string
		checks []check
	}{
		{"", []check{{"tg_me", TierRead, true}, {"tg_send", TierWrite, true}, {"tg_delete_message", TierDestructive, false}}},
		{"default", []check{{"tg_send", TierWrite, true}, {"tg_ban_user", TierDestructive, false}}},
		{"read-only", []check{{"tg_me", TierRead, true}, {"tg_send", TierWrite, false}}},
		{"all", []check{{"tg_ban_user", TierDestructive, true}}},
		// chigwell-style names without the prefix, adding and removing.
		{"read-only+send_message,tg_pin_message-dialogs", []check{
			{"tg_send_message", TierWrite, true},
			{"tg_pin_message", TierWrite, true},
			{"tg_dialogs", TierRead, false},
			{"tg_me", TierRead, true},
			{"tg_read", TierWrite, false},
		}},
		{"default+delete_message", []check{{"tg_delete_message", TierDestructive, true}, {"tg_ban_user", TierDestructive, false}}},
		// Removal wins over addition.
		{"all-ban_user+ban_user", []check{{"tg_ban_user", TierDestructive, false}}},
	}

	for _, c := range cases {
		e, err := ParseExposure(c.spec)
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		for _, ch := range c.checks {
			if got := e.Allows(ch.name, ch.tier); got != ch.want {
				t.Errorf("%q: Allows(%s) = %v, want %v", c.spec, ch.name, got, ch.want)
			}
		}
	}

	if _, err := ParseExposure("everything"); err == nil {
		t.Error("unknown base must fail")
	}

	e, _ := ParseExposure("read-only+tg_me,typo_tool")
	exposed, unknown := e.Filter([]Tool{{Name: "tg_me", Tier: TierRead}, {Name: "tg_send", Tier: TierWrite}})
	if len(exposed) != 1 || len(unknown) != 1 || unknown[0] != "typo_tool" {
		t.Fatalf("exposed %v unknown %v", exposed, unknown)
	}
}

type destructiveArgs struct {
	Chat string `json:"chat"`
	Confirm
}

type writeArgs struct {
	Chat string `json:"chat"`
	Text string `json:"text"`
}

func TestNewToolConfirmGate(t *testing.T) {
	calls := 0
	fn := func(destructiveArgs) (*mcp.ToolResponse, error) {
		calls++
		return mcp.NewToolResponse(mcp.NewTextContent("ok")), nil
	}
	tool := NewTool(&Client{}, "tg_delete_message", "Delete.", TierDestructive, fn)
	handler := tool.Handler.(func(destructiveArgs) (*mcp.ToolResponse, error))

	if _, err := handler(destructiveArgs{Chat: "x"}); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("without confirm: %v", err)
	}
	if calls != 0 {
		t.Fatal("handler ran without confirm")
	}
	if _, err := handler(destructiveArgs{Chat: "x", Confirm: Confirm{true}}); err != nil || calls != 1 {
		t.Fatalf("with confirm: %v calls=%d", err, calls)
	}
	if !strings.Contains(tool.Description, "confirm=true") {
		t.Fatalf("description must mention confirm: %q", tool.Description)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("destructive tool without Confirm in its args must panic")
		}
	}()
	NewTool(&Client{}, "tg_bad", "", TierDestructive, func(writeArgs) (*mcp.ToolResponse, error) { return nil, nil })
}

func TestAuditRecordsWritesWithoutText(t *testing.T) {
	s, err := OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	audit, err := newAuditLog(s.db)
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{audit: audit}

	ok := func(writeArgs) (*mcp.ToolResponse, error) { return mcp.NewToolResponse(mcp.NewTextContent("ok")), nil }
	fail := func(writeArgs) (*mcp.ToolResponse, error) { return nil, errors.New("boom") }

	read := NewTool(c, "tg_me", "", TierRead, ok).Handler.(func(writeArgs) (*mcp.ToolResponse, error))
	write := NewTool(c, "tg_send", "", TierWrite, ok).Handler.(func(writeArgs) (*mcp.ToolResponse, error))
	failing := NewTool(c, "tg_read", "", TierWrite, fail).Handler.(func(writeArgs) (*mcp.ToolResponse, error))

	_, _ = read(writeArgs{Chat: "a", Text: "secret text"})
	_, _ = write(writeArgs{Chat: "news", Text: "secret text"})
	_, _ = failing(writeArgs{Chat: "me"})

	entries, err := audit.Recent(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 entries (reads are not audited), got %d", len(entries))
	}
	if e := entries[0]; e.Tool != "tg_read" || e.OK || e.Error != "boom" || e.Chat != "me" {
		t.Fatalf("failing entry: %+v", e)
	}
	if e := entries[1]; e.Tool != "tg_send" || !e.OK || e.Chat != "news" || e.Tier != "write" || e.ArgsHash == "" {
		t.Fatalf("write entry: %+v", e)
	}
	data, _ := json.Marshal(entries)
	if strings.Contains(string(data), "secret") {
		t.Fatal("audit log must not store message text")
	}
}

func TestToolsHaveTiers(t *testing.T) {
	c := &Client{}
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

	c.SetSendPolicy(SendPolicy{Enabled: true, MaxPerHour: 20})
	found := false
	for _, tool := range c.Tools() {
		if tool.Name == "tg_send_message" {
			found = tool.Tier == TierWrite
		}
	}
	if !found {
		t.Error("tg_send_message must be a write tool when sending is enabled")
	}
}
