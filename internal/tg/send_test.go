package tg

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func TestSendLogLimits(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l, _ := newSendLog(nil, "")
	l.now = func() time.Time { return now }
	p := SendPolicy{Enabled: true, MinInterval: 3 * time.Second, MaxPerHour: 3, MaxSameText: 2}

	h := textHash("hello")
	if wait, err := l.check(p, "user:1", h); err != nil || wait != 0 {
		t.Fatalf("first: %v %v", wait, err)
	}
	l.record("user:1", h, 1, false)

	// Too soon: must wait the rest of the interval.
	now = now.Add(time.Second)
	if wait, err := l.check(p, "user:2", h); err != nil || wait != 2*time.Second {
		t.Fatalf("interval: %v %v", wait, err)
	}

	now = now.Add(5 * time.Second)
	l.record("user:2", h, 2, false)

	// Same text to a third chat is refused.
	now = now.Add(5 * time.Second)
	if _, err := l.check(p, "user:3", h); err == nil || !strings.Contains(err.Error(), "same text") {
		t.Fatalf("same text: %v", err)
	}
	// Same text again to a chat it already went to is fine.
	if _, err := l.check(p, "user:1", h); err != nil {
		t.Fatalf("same chat: %v", err)
	}

	l.record("user:3", textHash("other"), 3, false)
	if _, err := l.check(p, "user:4", textHash("new")); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("hourly limit: %v", err)
	}

	// An hour later everything is allowed again.
	now = now.Add(time.Hour)
	if _, err := l.check(p, "user:4", h); err != nil {
		t.Fatalf("after an hour: %v", err)
	}
}

func TestSendLogPersists(t *testing.T) {
	s, err := OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	l, err := newSendLog(s.db, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	l.record("user:1", textHash("x"), 10, false)

	reloaded, err := newSendLog(s.db, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.recent) != 1 {
		t.Fatalf("want 1 recent send after reload, got %d", len(reloaded.recent))
	}
}

func TestParseSchedule(t *testing.T) {
	now := time.Now()
	if got, err := parseSchedule("", now); err != nil || !got.IsZero() {
		t.Fatalf("empty: %v %v", got, err)
	}
	future := now.Add(2 * time.Hour).Truncate(time.Minute)
	if got, err := parseSchedule(future.Format("2006-01-02 15:04"), now); err != nil || !got.Equal(future) {
		t.Fatalf("local: %v %v", got, err)
	}
	if _, err := parseSchedule(future.Format(time.RFC3339), now); err != nil {
		t.Fatalf("rfc3339: %v", err)
	}
	for _, bad := range []string{now.Add(-time.Hour).Format(time.RFC3339), now.AddDate(2, 0, 0).Format(time.RFC3339), "tomorrow"} {
		if _, err := parseSchedule(bad, now); err == nil {
			t.Fatalf("%q must fail", bad)
		}
	}
}

func TestSendDisabledByDefault(t *testing.T) {
	c := &Client{}
	if _, err := c.SendMessage(SendArguments{Name: "me", Text: "x"}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("got %v", err)
	}
}

func TestSentMessageID(t *testing.T) {
	if id := sentMessageID(&tg.UpdateShortSentMessage{ID: 5}, 1); id != 5 {
		t.Fatalf("short: %d", id)
	}
	u := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateMessageID{ID: 9, RandomID: 2},
		&tg.UpdateMessageID{ID: 7, RandomID: 1},
	}}
	if id := sentMessageID(u, 1); id != 7 {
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
		{"user with history", PeerKindUser, 1, true, []tg.UserClass{&tg.User{ID: 1}}, nil, true},
		{"user without history", PeerKindUser, 1, false, []tg.UserClass{&tg.User{ID: 1}}, nil, false},
		{"deleted user", PeerKindUser, 1, true, []tg.UserClass{&tg.User{ID: 1, Deleted: true}}, nil, false},
		{"not joined channel", PeerKindChannel, 2, true, nil, []tg.ChatClass{&tg.Channel{ID: 2, Broadcast: true, Left: true}}, false},
		{"joined channel as reader", PeerKindChannel, 2, true, nil, []tg.ChatClass{&tg.Channel{ID: 2, Broadcast: true}}, false},
		{"own channel", PeerKindChannel, 2, true, nil, []tg.ChatClass{&tg.Channel{ID: 2, Broadcast: true, Creator: true}}, true},
		{"admin who can post", PeerKindChannel, 3, true, nil, []tg.ChatClass{adminCh}, true},
		{"joined supergroup", PeerKindChannel, 4, true, nil, []tg.ChatClass{&tg.Channel{ID: 4, Megagroup: true}}, true},
		{"left supergroup", PeerKindChannel, 4, true, nil, []tg.ChatClass{&tg.Channel{ID: 4, Megagroup: true, Left: true}}, false},
		{"basic group member", PeerKindChat, 5, true, nil, []tg.ChatClass{&tg.Chat{ID: 5}}, true},
		{"left basic group", PeerKindChat, 5, true, nil, []tg.ChatClass{&tg.Chat{ID: 5, Left: true}}, false},
		{"unknown chat", PeerKindChannel, 9, true, nil, nil, false},
	}
	for _, c := range cases {
		err := canSendTo(c.kind, c.id, c.history, c.users, c.chats)
		if (err == nil) != c.ok {
			t.Errorf("%s: ok=%v err=%v", c.name, c.ok, err)
		}
	}
}
