package chats

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
)

func TestFindFolder(t *testing.T) {
	folders := []folder{
		{raw: &tg.DialogFilter{ID: 2, Title: tg.TextWithEntities{Text: "Work"}}},
		{raw: &tg.DialogFilterChatlist{ID: 5, Title: tg.TextWithEntities{Text: "News"}}},
	}
	for ref, want := range map[string]int{"work": 2, " WORK ": 2, "5": 5, "News": 5} {
		f, ok := findFolder(folders, ref)
		if !ok || f.id() != want {
			t.Fatalf("%q: got %d %v", ref, f.id(), ok)
		}
	}
	if _, ok := findFolder(folders, "nope"); ok {
		t.Fatal("unexpected match")
	}
	if id := nextFolderID(folders); id != 3 {
		t.Fatalf("next id = %d", id)
	}
	if id := nextFolderID(nil); id != 2 {
		t.Fatalf("next id for empty = %d", id)
	}
}

func TestFolderPeerEdits(t *testing.T) {
	a := &tg.InputPeerChannel{ChannelID: 1, AccessHash: 11}
	b := &tg.InputPeerUser{UserID: 2, AccessHash: 22}
	f := folder{raw: &tg.DialogFilter{
		ID:           3,
		IncludePeers: []tg.InputPeerClass{a},
		ExcludePeers: []tg.InputPeerClass{b},
	}}

	// Same id, different hash object: still the same peer.
	if !containsPeer(*f.include(), &tg.InputPeerChannel{ChannelID: 1}) {
		t.Fatal("containsPeer by id")
	}
	// Same id but different kind is a different peer.
	if containsPeer(*f.include(), &tg.InputPeerChat{ChatID: 1}) {
		t.Fatal("kind must matter")
	}

	*f.exclude(), _ = withoutPeer(*f.exclude(), b)
	*f.include() = append(*f.include(), b)
	if len(f.raw.(*tg.DialogFilter).ExcludePeers) != 0 || len(f.raw.(*tg.DialogFilter).IncludePeers) != 2 {
		t.Fatalf("edit not applied to underlying filter: %+v", f.raw)
	}

	var removed bool
	*f.include(), removed = withoutPeer(*f.include(), a)
	if !removed || len(*f.include()) != 1 {
		t.Fatal("remove failed")
	}
}

func TestDescribeInputPeer(t *testing.T) {
	cache, _ := kernel.NewPeerCache(nil, "")
	cache.Add(nil, []tg.ChatClass{&tg.Channel{ID: 9, AccessHash: 99, Username: "dev", Title: "Dev news"}})
	c := &kernel.Client{Peers: cache}

	if n, title := c.DescribeInputPeer(&tg.InputPeerChannel{ChannelID: 9, AccessHash: 99}); n != "dev" || title != "Dev news" {
		t.Fatalf("cached: %q %q", n, title)
	}
	if n, _ := c.DescribeInputPeer(&tg.InputPeerChannel{ChannelID: 7, AccessHash: -7}); n != "chn[7:-7]" {
		t.Fatalf("uncached: %q", n)
	}
}
