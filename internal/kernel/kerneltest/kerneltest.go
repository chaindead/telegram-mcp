// Package kerneltest builds kernel clients whose Telegram API is a
// tgmock.Mock, plus fixtures shared by the module tests. Nothing reaches
// Telegram.
package kerneltest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgmock"
)

// NewMockClient returns a kernel client whose Telegram API is a tgmock.Mock:
// every request must be expected, and unmet expectations fail the test.
func NewMockClient(t *testing.T) (*kernel.Client, *tgmock.Mock) {
	t.Helper()

	mock := tgmock.NewRequire(t)
	peers, err := kernel.NewPeerCache(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	sends, err := kernel.NewSendLog(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return &kernel.Client{
		Bus:     eventbus.New(),
		Peers:   peers,
		Sends:   sends,
		Lookups: kernel.NewLookupCap("username lookup", 30, 10),
		TestAPI: tg.NewClient(mock),
	}, mock
}

// EnabledMock is NewMockClient with sending allowed, perHour sends an hour.
func EnabledMock(t *testing.T, perHour int) (*kernel.Client, *tgmock.Mock) {
	t.Helper()
	c, mock := NewMockClient(t)
	c.SetSendPolicy(kernel.SendPolicy{Enabled: true, MaxPerHour: perHour, MaxSameText: 2})
	return c, mock
}

// UploadClient is NewMockClient with an empty upload folder of 1 MB files.
func UploadClient(t *testing.T) (*kernel.Client, string) {
	t.Helper()
	c, _ := NewMockClient(t)
	dir := t.TempDir()
	c.SetUploadDir(dir, 1)
	return c, dir
}

// WriteFile writes size bytes to path, creating its folder.
func WriteFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0600); err != nil {
		t.Fatal(err)
	}
}

// Decode parses a tool's JSON answer.
func Decode[T any](t *testing.T, text string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("decode %s: %v", text, err)
	}
	return v
}

// Ptr returns a pointer to i.
func Ptr(i int) *int { return &i }

// TestDialog is a dialog with the given unread count, mute and top message.
func TestDialog(p tg.PeerClass, unread int, muteUntil int, topMessage int) *tg.Dialog {
	d := &tg.Dialog{Peer: p, UnreadCount: unread, TopMessage: topMessage, NotifySettings: tg.PeerNotifySettings{}}
	if muteUntil > 0 {
		d.NotifySettings.SetMuteUntil(muteUntil)
	}
	return d
}

// TestChannel is a channel (or supergroup when megagroup) without a photo.
func TestChannel(id, hash int64, title, username string, megagroup bool) *tg.Channel {
	return &tg.Channel{ID: id, AccessHash: hash, Title: title, Username: username, Megagroup: megagroup, Broadcast: !megagroup, Photo: &tg.ChatPhotoEmpty{}}
}

// TestChat is a basic group of 3 without a photo.
func TestChat(id int64, title string) *tg.Chat {
	return &tg.Chat{ID: id, Title: title, Photo: &tg.ChatPhotoEmpty{}, ParticipantsCount: 3}
}

// TestUser is a user with a first name and username.
func TestUser(id, hash int64, first, username string) *tg.User {
	return &tg.User{ID: id, AccessHash: hash, FirstName: first, Username: username}
}

// UserMsg is a private message from userID.
func UserMsg(id, userID int, text string) *tg.Message {
	return &tg.Message{ID: id, PeerID: &tg.PeerUser{UserID: int64(userID)}, Date: 1_700_000_000 + id, Message: text}
}

// InIDs turns message ids into InputMessageID.
func InIDs(ids ...int) []tg.InputMessageClass {
	out := make([]tg.InputMessageClass, len(ids))
	for i, id := range ids {
		out[i] = &tg.InputMessageID{ID: id}
	}
	return out
}
