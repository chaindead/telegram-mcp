package kernel

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgmock"
)

const testBotToken = "123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw"

func TestBotTokenID(t *testing.T) {
	if id, err := BotTokenID(" " + testBotToken + "\n"); err != nil || id != 123456789 {
		t.Fatalf("%d %v", id, err)
	}
	for _, bad := range []string{"", "123", "abc:" + strings.Repeat("x", 35), "123456789:short"} {
		if _, err := BotTokenID(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
	if _, err := BotTokenID("123456789:tooshort-but-secret"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("errors must not show the token: %v", err)
	}
}

func TestBotLoginStore(t *testing.T) {
	db, err := OpenSQLiteDB(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if b, err := LoadBotLogin(db, "shop"); err != nil || b != nil {
		t.Fatalf("no login yet: %v %v", b, err)
	}
	if err := SaveBotLogin(db, "shop", BotLogin{ID: 123456789, Username: "shop_bot", Token: testBotToken}); err != nil {
		t.Fatal(err)
	}
	b, err := LoadBotLogin(db, "shop")
	if err != nil || b == nil || b.Username != "shop_bot" || b.Token != testBotToken || b.ID != 123456789 {
		t.Fatalf("%+v %v", b, err)
	}
	if names, _ := BotLogins(db); names["shop"] != "shop_bot" {
		t.Fatalf("names %v", names)
	}

	// Rename and delete carry the bot login with the account.
	if _, err := db.Exec(`INSERT INTO sessions (name, data) VALUES ('shop', x'00')`); err != nil {
		t.Fatal(err)
	}
	if err := RenameAccount(db, "shop", "store"); err != nil {
		t.Fatal(err)
	}
	if b, _ := LoadBotLogin(db, "store"); b == nil {
		t.Fatal("rename must move the bot login")
	}
	if err := DeleteAccountData(db, "store"); err != nil {
		t.Fatal(err)
	}
	if b, _ := LoadBotLogin(db, "store"); b != nil {
		t.Fatal("delete must remove the bot login")
	}
}

func botTestClient(t *testing.T) (*Client, *tgmock.Mock) {
	t.Helper()
	mock := tgmock.NewRequire(t)
	peers, _ := NewPeerCache(nil, "")
	sends, _ := NewSendLog(nil, "")
	return &Client{Peers: peers, Sends: sends, TestAPI: tg.NewClient(mock), Bot: &BotLogin{ID: 1, Username: "shop_bot"}}, mock
}

// Bots address channels and users by id alone; user accounts need the cache.
func TestBotResolvesBareIDs(t *testing.T) {
	user := &Client{Peers: mustPeers(t)}
	if _, err := user.ResolvePeerRaw(context.Background(), nil, "-1001234"); err == nil {
		t.Fatal("a user account needs the access hash from the cache")
	}

	c, _ := botTestClient(t)
	p, err := c.ResolvePeerRaw(context.Background(), nil, "-1001234")
	if ch, ok := p.(*tg.InputPeerChannel); err != nil || !ok || ch.ChannelID == 0 {
		t.Fatalf("%#v %v", p, err)
	}
	if p, err := c.ResolvePeerRaw(context.Background(), nil, "777"); err != nil || p.(*tg.InputPeerUser).UserID != 777 {
		t.Fatalf("%#v %v", p, err)
	}
}

func mustPeers(t *testing.T) *PeerCache {
	p, err := NewPeerCache(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A bot has no dialogs: it checks membership and posting rights instead.
func TestBotCanSend(t *testing.T) {
	c, mock := botTestClient(t)
	ch := &tg.Channel{ID: 50, Title: "News", Broadcast: true, Photo: &tg.ChatPhotoEmpty{}}
	ch.SetAdminRights(tg.ChatAdminRights{EditMessages: true})
	mock.ExpectCall(&tg.ChannelsGetChannelsRequest{ID: []tg.InputChannelClass{&tg.InputChannel{ChannelID: 50}}}).
		ThenResult(&tg.MessagesChats{Chats: []tg.ChatClass{ch}})
	err := c.checkRecipient(context.Background(), c.TestAPI, &tg.InputPeerChannel{ChannelID: 50})
	if err == nil || !strings.Contains(err.Error(), "cannot post") {
		t.Fatalf("an admin without post rights: %v", err)
	}

	ch.SetAdminRights(tg.ChatAdminRights{PostMessages: true})
	mock.ExpectCall(&tg.ChannelsGetChannelsRequest{ID: []tg.InputChannelClass{&tg.InputChannel{ChannelID: 50}}}).
		ThenResult(&tg.MessagesChats{Chats: []tg.ChatClass{ch}})
	if err := c.checkRecipient(context.Background(), c.TestAPI, &tg.InputPeerChannel{ChannelID: 50}); err != nil {
		t.Fatal(err)
	}

	// Users are left to Telegram (only people who started the bot).
	if err := c.checkRecipient(context.Background(), c.TestAPI, &tg.InputPeerUser{UserID: 9}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedBotAction(t *testing.T) {
	c, _ := botTestClient(t)
	calls := 0
	post := func() (int, error) { calls++; return 10 + calls, nil }

	if err := c.GuardedBotAction(context.Background(), PeerKindChannel, 50, "k", post); err == nil || !strings.Contains(err.Error(), "TG_ALLOW_SEND") {
		t.Fatalf("sending off: %v", err)
	}

	c.SetSendPolicy(SendPolicy{Enabled: true, MaxPerHour: 1})
	if err := c.GuardedBotAction(context.Background(), PeerKindChannel, 50, "k", post); err != nil {
		t.Fatal(err)
	}
	if err := c.GuardedBotAction(context.Background(), PeerKindChannel, 50, "k2", post); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("hourly limit: %v", err)
	}

	// Blocked chats are refused before anything is sent. A bot resolves the
	// id in the list without the cache.
	c.SetChatAccess(nil, []string{"-10050"})
	if err := c.GuardedBotAction(context.Background(), PeerKindChannel, 50, "", post); err == nil || !strings.Contains(err.Error(), "TG_BLOCKED_CHATS") {
		t.Fatalf("blocked: %v", err)
	}
	if err := c.BotChatAccess(PeerKindChannel, 50, TierRead); err == nil {
		t.Fatal("reads in a blocked chat must be refused too")
	}
	if calls != 1 {
		t.Fatalf("posted %d times, want 1", calls)
	}
}
