package audit

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
	mcp "github.com/metoro-io/mcp-golang"
)

type destructiveArgs struct {
	kernel.Confirm
	Chat string `json:"chat"`
}

type writeArgs struct {
	Chat string `json:"chat"`
	Text string `json:"text"`
}

// Tool calls reach the audit log over the event bus.
func TestAuditRecordsWritesWithoutText(t *testing.T) {
	s, err := kernel.OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	c := &kernel.Client{Bus: eventbus.New()}
	m, err := New(s.DB, kernel.DefaultAccount, c.Bus)
	if err != nil {
		t.Fatal(err)
	}
	audit := m.Log()

	ok := func(writeArgs) (*mcp.ToolResponse, error) {
		return mcp.NewToolResponse(mcp.NewTextContent("ok")), nil
	}
	fail := func(writeArgs) (*mcp.ToolResponse, error) { return nil, errors.New("boom") }

	read := kernel.NewTool(c, "tg_me", "", kernel.TierRead, ok).Handler.(func(writeArgs) (*mcp.ToolResponse, error))
	write := kernel.NewTool(c, "tg_send", "", kernel.TierWrite, ok).Handler.(func(writeArgs) (*mcp.ToolResponse, error))
	failing := kernel.NewTool(c, "tg_read", "", kernel.TierWrite, fail).Handler.(func(writeArgs) (*mcp.ToolResponse, error))

	destructive := kernel.NewTool(c, "tg_delete_message", "", kernel.TierDestructive, func(destructiveArgs) (*mcp.ToolResponse, error) {
		t.Fatal("must not run without confirm")
		return nil, nil
	}).Handler.(func(destructiveArgs) (*mcp.ToolResponse, error))

	_, _ = read(writeArgs{Chat: "a", Text: "secret text"})
	_, _ = write(writeArgs{Chat: "news", Text: "secret text"})
	_, _ = failing(writeArgs{Chat: "me"})
	_, _ = destructive(destructiveArgs{Chat: "group"})

	entries, err := audit.Recent(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("want 3 entries (reads are not audited), got %d", len(entries))
	}
	if e := entries[0]; e.Tool != "tg_delete_message" || e.OK || e.Tier != "destructive" || !strings.Contains(e.Error, "confirm") {
		t.Fatalf("refused destructive entry: %+v", e)
	}
	entries = entries[1:]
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
