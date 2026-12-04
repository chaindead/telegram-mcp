package kernel

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gotd/td/tg"
)

func TestDialogsOffsetRoundTrip(t *testing.T) {
	cases := []tg.InputPeerClass{
		&tg.InputPeerUser{UserID: 42, AccessHash: -1234567890123456789},
		&tg.InputPeerChannel{ChannelID: 1000000001, AccessHash: 1234567890123456789},
		&tg.InputPeerChat{ChatID: 1000000002},
	}
	for _, peer := range cases {
		in := DialogsOffset{MsgID: 123, Date: 1700000000, Peer: peer}
		data, err := in.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}

		var out DialogsOffset
		if err := out.UnmarshalJSON(data); err != nil {
			t.Fatalf("%s: %v", data, err)
		}
		if out.String() != in.String() {
			t.Fatalf("round trip: %s != %s", out.String(), in.String())
		}
	}

	empty := DialogsOffset{}
	if empty.String() != OffsetEnd {
		t.Fatalf("empty offset = %q", empty.String())
	}
}

func TestPeerCachePersists(t *testing.T) {
	s, err := OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cache, err := NewPeerCache(s.DB, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	cache.Add(
		[]tg.UserClass{
			&tg.User{ID: 1, AccessHash: -11, Username: "Alice"},
			&tg.User{ID: 2, AccessHash: 22},            // no username
			&tg.User{ID: 3, AccessHash: 33, Min: true}, // min: must be skipped
		},
		[]tg.ChatClass{
			&tg.Channel{ID: 10, AccessHash: -100, Username: "news"},
			&tg.Chat{ID: 20},
		},
	)

	reloaded, err := NewPeerCache(s.DB, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Len() != 4 {
		t.Fatalf("want 4 peers, got %d", reloaded.Len())
	}
	if p, ok := reloaded.ByUsername("@alice"); !ok || p.AccessHash != -11 {
		t.Fatalf("alice: %+v %v", p, ok)
	}
	if _, ok := reloaded.Get(PeerKindUser, 3); ok {
		t.Fatal("min user must not be cached")
	}
	if p, ok := reloaded.ByUsername("NEWS"); !ok || p.Kind != PeerKindChannel {
		t.Fatalf("news: %+v %v", p, ok)
	}
}

func TestResolvePeerOffline(t *testing.T) {
	cache, _ := NewPeerCache(nil, "")
	cache.Add([]tg.UserClass{&tg.User{ID: 7, AccessHash: 77, Username: "bob"}}, nil)
	c := &Client{Peers: cache}
	ctx := context.Background()

	// api is nil: none of these may call Telegram.
	cases := map[string]tg.InputPeerClass{
		"usr[5:-55]": &tg.InputPeerUser{UserID: 5, AccessHash: -55},
		"chn[6:-66]": &tg.InputPeerChannel{ChannelID: 6, AccessHash: -66},
		"cht[8]":     &tg.InputPeerChat{ChatID: 8},
		"@bob":       &tg.InputPeerUser{UserID: 7, AccessHash: 77},
		"  Bob ":     &tg.InputPeerUser{UserID: 7, AccessHash: 77},
	}
	for name, want := range cases {
		got, err := c.ResolvePeer(ctx, nil, name)
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		if got.String() != want.String() {
			t.Fatalf("%q: got %s want %s", name, got, want)
		}
	}
}

func TestUsernameForUserWithoutOne(t *testing.T) {
	if got := GetUsername(&tg.User{ID: 5, AccessHash: -9}); got != "usr[5:-9]" {
		t.Fatalf("got %q", got)
	}
	if got := GetUsername(&tg.User{ID: 5, AccessHash: -9, Username: "x"}); got != "x" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveSavedMessages(t *testing.T) {
	cache, _ := NewPeerCache(nil, "")
	c := &Client{Peers: cache}
	for _, name := range []string{"me", "Saved Messages", "self"} {
		p, err := c.ResolvePeer(context.Background(), nil, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := p.(*tg.InputPeerSelf); !ok {
			t.Fatalf("%q -> %T", name, p)
		}
	}
}
