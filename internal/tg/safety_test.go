package tg

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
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

	audit, err := newAuditLog(s.db, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{audit: audit}

	ok := func(writeArgs) (*mcp.ToolResponse, error) { return mcp.NewToolResponse(mcp.NewTextContent("ok")), nil }
	fail := func(writeArgs) (*mcp.ToolResponse, error) { return nil, errors.New("boom") }

	read := NewTool(c, "tg_me", "", TierRead, ok).Handler.(func(writeArgs) (*mcp.ToolResponse, error))
	write := NewTool(c, "tg_send", "", TierWrite, ok).Handler.(func(writeArgs) (*mcp.ToolResponse, error))
	failing := NewTool(c, "tg_read", "", TierWrite, fail).Handler.(func(writeArgs) (*mcp.ToolResponse, error))

	destructive := NewTool(c, "tg_delete_message", "", TierDestructive, func(destructiveArgs) (*mcp.ToolResponse, error) {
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

func TestParseNumericIDAndLinks(t *testing.T) {
	ids := map[string]struct {
		kind string
		id   int64
	}{
		"-1001234567890": {PeerKindChannel, 1234567890},
		"-4567":          {PeerKindChat, 4567},
		"123456":         {PeerKindUser, 123456},
	}
	for in, want := range ids {
		kind, id, ok := parseNumericID(in)
		if !ok || kind != want.kind || id != want.id {
			t.Errorf("%q: got %s %d %v", in, kind, id, ok)
		}
	}
	for _, bad := range []string{"", "0", "abc", "-1000"} {
		if _, _, ok := parseNumericID(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}

	links := map[string]linkRef{
		"https://t.me/durov":         {username: "durov"},
		"t.me/durov/123":             {username: "durov"},
		"http://telegram.me/channel": {username: "channel"},
		"https://t.me/s/news?x=1":    {username: "news"},
		"https://t.me/c/1234567/89":  {channelID: 1234567},
		"https://t.me/+AbCdEf":       {invite: true},
		"https://t.me/joinchat/AbCd": {invite: true},
	}
	for in, want := range links {
		got, ok := parseLink(in)
		if !ok || got != want {
			t.Errorf("%q: got %+v %v", in, got, ok)
		}
	}
	if _, ok := parseLink("@durov"); ok {
		t.Error("a username is not a link")
	}
}

func TestResolveUsernameCacheAndCap(t *testing.T) {
	c, mock := newMockClient(t)
	ctx := context.Background()

	// Exactly one lookup: the second resolve comes from the cache.
	mock.ExpectCall(&tg.ContactsResolveUsernameRequest{Username: "news"}).ThenResult(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerChannel{ChannelID: 1},
		Chats: []tg.ChatClass{&tg.Channel{ID: 1, AccessHash: 11, Username: "news", Title: "News", Photo: &tg.ChatPhotoEmpty{}}},
	})
	for i := 0; i < 2; i++ {
		p, err := c.resolvePeer(ctx, c.testAPI, "@news")
		if err != nil {
			t.Fatal(err)
		}
		if ch, ok := p.(*tg.InputPeerChannel); !ok || ch.ChannelID != 1 || ch.AccessHash != 11 {
			t.Fatalf("got %#v", p)
		}
	}

	// Known ids and links resolve from the cache without a request.
	for _, ref := range []string{"-1001", "https://t.me/news/5", "https://t.me/c/1/5"} {
		if _, err := c.resolvePeer(ctx, c.testAPI, ref); err != nil {
			t.Fatalf("%q: %v", ref, err)
		}
	}
	if _, err := c.resolvePeer(ctx, c.testAPI, "-1009999"); err == nil {
		t.Fatal("unknown channel id must fail without a request")
	}

	// Once the cap is used up, lookups are refused without a request.
	c.lookups = newLookupCap("username lookup", 1, 1)
	mock.ExpectCall(&tg.ContactsResolveUsernameRequest{Username: "first"}).ThenResult(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerUser{UserID: 2},
		Users: []tg.UserClass{&tg.User{ID: 2, AccessHash: 22, Username: "first"}},
	})
	if _, err := c.resolvePeer(ctx, c.testAPI, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.resolvePeer(ctx, c.testAPI, "second"); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("want lookup limit error, got %v", err)
	}
}

func TestChatAccessLists(t *testing.T) {
	c, mock := newMockClient(t)
	ctx := context.Background()
	c.SetChatAccess([]string{"chn[1:11]", "me"}, []string{"chn[2:22]"})

	// "me" in a list needs the own user id once.
	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 77, Self: true}}})

	cases := []struct {
		name string
		tier Tier
		ok   bool
	}{
		{"chn[2:22]", TierRead, false},        // blocked for every tool
		{"chn[2:22]", TierWrite, false},       // blocked
		{"chn[3:33]", TierRead, true},         // reads are not limited by the allow list
		{"chn[3:33]", TierWrite, false},       // writes only inside the allow list
		{"chn[3:33]", TierDestructive, false}, // same for destructive
		{"chn[1:11]", TierWrite, true},        // allowed
		{"me", TierWrite, true},               // Saved Messages allowed
		{"usr[77:0]", TierWrite, true},        // own account by id is Saved Messages too
	}
	for _, cs := range cases {
		_, err := c.resolveTarget(ctx, c.testAPI, cs.name, cs.tier)
		if (err == nil) != cs.ok {
			t.Errorf("%s as %s: ok=%v err=%v", cs.name, cs.tier, cs.ok, err)
		}
	}

	visible, err := c.visibleFunc(ctx, c.testAPI)
	if err != nil {
		t.Fatal(err)
	}
	if visible(PeerKindChannel, 2) || !visible(PeerKindChannel, 3) {
		t.Fatal("blocked chat must be hidden from listings, others shown")
	}
}

func TestDialogsHideBlockedChats(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"chn[2:22]"})

	mock.ExpectCall(&tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: DefaultDialogsLimit}).
		ThenResult(&tg.MessagesDialogs{
			Dialogs: []tg.DialogClass{
				&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 1}, NotifySettings: tg.PeerNotifySettings{}},
				&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 2}, NotifySettings: tg.PeerNotifySettings{}},
			},
			Chats: []tg.ChatClass{
				&tg.Channel{ID: 1, AccessHash: 11, Title: "Visible", Photo: &tg.ChatPhotoEmpty{}},
				&tg.Channel{ID: 2, AccessHash: 22, Title: "Hidden", Photo: &tg.ChatPhotoEmpty{}},
			},
		})

	rsp, err := c.GetDialogs(DialogsArguments{})
	if err != nil {
		t.Fatal(err)
	}
	text := rsp.Content[0].TextContent.Text
	if !strings.Contains(text, "Visible") || strings.Contains(text, "Hidden") {
		t.Fatalf("blocked chat must not be listed: %s", text)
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
