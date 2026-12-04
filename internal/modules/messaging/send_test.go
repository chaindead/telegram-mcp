package messaging

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
)

func TestSendLogLimits(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l, _ := kernel.NewSendLog(nil, "")
	l.Now = func() time.Time { return now }
	p := kernel.SendPolicy{Enabled: true, MinInterval: 3 * time.Second, MaxPerHour: 3, MaxSameText: 2}

	h := kernel.TextHash("hello")
	if wait, err := l.Check(p, "user:1", h); err != nil || wait != 0 {
		t.Fatalf("first: %v %v", wait, err)
	}
	l.Record("user:1", h, 1, false)

	// Too soon: must wait the rest of the interval.
	now = now.Add(time.Second)
	if wait, err := l.Check(p, "user:2", h); err != nil || wait != 2*time.Second {
		t.Fatalf("interval: %v %v", wait, err)
	}

	now = now.Add(5 * time.Second)
	l.Record("user:2", h, 2, false)

	// Same text to a third chat is refused.
	now = now.Add(5 * time.Second)
	if _, err := l.Check(p, "user:3", h); err == nil || !strings.Contains(err.Error(), "same text") {
		t.Fatalf("same text: %v", err)
	}
	// Same text again to a chat it already went to is fine.
	if _, err := l.Check(p, "user:1", h); err != nil {
		t.Fatalf("same chat: %v", err)
	}

	l.Record("user:3", kernel.TextHash("other"), 3, false)
	if _, err := l.Check(p, "user:4", kernel.TextHash("new")); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("hourly limit: %v", err)
	}

	// An hour later everything is allowed again.
	now = now.Add(time.Hour)
	if _, err := l.Check(p, "user:4", h); err != nil {
		t.Fatalf("after an hour: %v", err)
	}
}

func TestSendLogPersists(t *testing.T) {
	s, err := kernel.OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	l, err := kernel.NewSendLog(s.DB, kernel.DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	l.Record("user:1", kernel.TextHash("x"), 10, false)

	reloaded, err := kernel.NewSendLog(s.DB, kernel.DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Recent) != 1 {
		t.Fatalf("want 1 recent send after reload, got %d", len(reloaded.Recent))
	}
}

func TestParseSchedule(t *testing.T) {
	now := time.Now()
	if got, err := kernel.ParseSchedule("", now); err != nil || !got.IsZero() {
		t.Fatalf("empty: %v %v", got, err)
	}
	future := now.Add(2 * time.Hour).Truncate(time.Minute)
	if got, err := kernel.ParseSchedule(future.Format("2006-01-02 15:04"), now); err != nil || !got.Equal(future) {
		t.Fatalf("local: %v %v", got, err)
	}
	if _, err := kernel.ParseSchedule(future.Format(time.RFC3339), now); err != nil {
		t.Fatalf("rfc3339: %v", err)
	}
	for _, bad := range []string{now.Add(-time.Hour).Format(time.RFC3339), now.AddDate(2, 0, 0).Format(time.RFC3339), "tomorrow"} {
		if _, err := kernel.ParseSchedule(bad, now); err == nil {
			t.Fatalf("%q must fail", bad)
		}
	}
}

func TestSendDisabledByDefault(t *testing.T) {
	c := New(&kernel.Client{})
	if _, err := c.SendMessage(SendArguments{Name: "me", Text: "x"}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("got %v", err)
	}
}

func TestSentMessageID(t *testing.T) {
	if id := kernel.SentMessageID(&tg.UpdateShortSentMessage{ID: 5}, 1); id != 5 {
		t.Fatalf("short: %d", id)
	}
	u := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateMessageID{ID: 9, RandomID: 2},
		&tg.UpdateMessageID{ID: 7, RandomID: 1},
	}}
	if id := kernel.SentMessageID(u, 1); id != 7 {
		t.Fatalf("by random id: %d", id)
	}
}

func TestCanSendTo(t *testing.T) {
	admin := tg.ChatAdminRights{PostMessages: true}
	adminCh := &tg.Channel{ID: 3, Broadcast: true}
	adminCh.SetAdminRights(admin)

	cases := []struct {
		name    string
		kind    string
		id      int64
		history bool
		users   []tg.UserClass
		chats   []tg.ChatClass
		ok      bool
	}{
		{"user with history", kernel.PeerKindUser, 1, true, []tg.UserClass{&tg.User{ID: 1}}, nil, true},
		{"user without history", kernel.PeerKindUser, 1, false, []tg.UserClass{&tg.User{ID: 1}}, nil, false},
		{"deleted user", kernel.PeerKindUser, 1, true, []tg.UserClass{&tg.User{ID: 1, Deleted: true}}, nil, false},
		{"not joined channel", kernel.PeerKindChannel, 2, true, nil, []tg.ChatClass{&tg.Channel{ID: 2, Broadcast: true, Left: true}}, false},
		{"joined channel as reader", kernel.PeerKindChannel, 2, true, nil, []tg.ChatClass{&tg.Channel{ID: 2, Broadcast: true}}, false},
		{"own channel", kernel.PeerKindChannel, 2, true, nil, []tg.ChatClass{&tg.Channel{ID: 2, Broadcast: true, Creator: true}}, true},
		{"admin who can post", kernel.PeerKindChannel, 3, true, nil, []tg.ChatClass{adminCh}, true},
		{"joined supergroup", kernel.PeerKindChannel, 4, true, nil, []tg.ChatClass{&tg.Channel{ID: 4, Megagroup: true}}, true},
		{"left supergroup", kernel.PeerKindChannel, 4, true, nil, []tg.ChatClass{&tg.Channel{ID: 4, Megagroup: true, Left: true}}, false},
		{"basic group member", kernel.PeerKindChat, 5, true, nil, []tg.ChatClass{&tg.Chat{ID: 5}}, true},
		{"left basic group", kernel.PeerKindChat, 5, true, nil, []tg.ChatClass{&tg.Chat{ID: 5, Left: true}}, false},
		{"unknown chat", kernel.PeerKindChannel, 9, true, nil, nil, false},
	}
	for _, c := range cases {
		err := kernel.CanSendTo(c.kind, c.id, c.history, c.users, c.chats)
		if (err == nil) != c.ok {
			t.Errorf("%s: ok=%v err=%v", c.name, c.ok, err)
		}
	}
}
