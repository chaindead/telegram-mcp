package kernel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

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
		kind, id, ok := ParseNumericID(in)
		if !ok || kind != want.kind || id != want.id {
			t.Errorf("%q: got %s %d %v", in, kind, id, ok)
		}
	}
	for _, bad := range []string{"", "0", "abc", "-1000"} {
		if _, _, ok := ParseNumericID(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}

	links := map[string]linkRef{
		"https://t.me/durov":         {Username: "durov"},
		"t.me/durov/123":             {Username: "durov"},
		"http://telegram.me/channel": {Username: "channel"},
		"https://t.me/s/news?x=1":    {Username: "news"},
		"https://t.me/c/1234567/89":  {channelID: 1234567},
		"https://t.me/+AbCdEf":       {invite: true},
		"https://t.me/joinchat/AbCd": {invite: true},
	}
	for in, want := range links {
		got, ok := ParseLink(in)
		if !ok || got != want {
			t.Errorf("%q: got %+v %v", in, got, ok)
		}
	}
	if _, ok := ParseLink("@durov"); ok {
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
		p, err := c.ResolvePeer(ctx, c.TestAPI, "@news")
		if err != nil {
			t.Fatal(err)
		}
		if ch, ok := p.(*tg.InputPeerChannel); !ok || ch.ChannelID != 1 || ch.AccessHash != 11 {
			t.Fatalf("got %#v", p)
		}
	}

	// Known ids and links resolve from the cache without a request.
	for _, ref := range []string{"-1001", "https://t.me/news/5", "https://t.me/c/1/5"} {
		if _, err := c.ResolvePeer(ctx, c.TestAPI, ref); err != nil {
			t.Fatalf("%q: %v", ref, err)
		}
	}
	if _, err := c.ResolvePeer(ctx, c.TestAPI, "-1009999"); err == nil {
		t.Fatal("unknown channel id must fail without a request")
	}

	// Once the cap is used up, lookups are refused without a request.
	c.Lookups = NewLookupCap("username lookup", 1, 1)
	mock.ExpectCall(&tg.ContactsResolveUsernameRequest{Username: "first"}).ThenResult(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerUser{UserID: 2},
		Users: []tg.UserClass{&tg.User{ID: 2, AccessHash: 22, Username: "first"}},
	})
	if _, err := c.ResolvePeer(ctx, c.TestAPI, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResolvePeer(ctx, c.TestAPI, "second"); err == nil || !strings.Contains(err.Error(), "limit") {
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
		_, err := c.ResolveTarget(ctx, c.TestAPI, cs.name, cs.tier)
		if (err == nil) != cs.ok {
			t.Errorf("%s as %s: ok=%v err=%v", cs.name, cs.tier, cs.ok, err)
		}
	}

	visible, err := c.VisibleFunc(ctx, c.TestAPI)
	if err != nil {
		t.Fatal(err)
	}
	if visible(PeerKindChannel, 2) || !visible(PeerKindChannel, 3) {
		t.Fatal("blocked chat must be hidden from listings, others shown")
	}
}
