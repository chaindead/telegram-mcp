package kernel

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgmock"
)

// newMockClient is kerneltest.NewMockClient, which kernel tests cannot import.
func newMockClient(t *testing.T) (*Client, *tgmock.Mock) {
	t.Helper()
	mock := tgmock.NewRequire(t)
	peers, err := NewPeerCache(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	sends, err := NewSendLog(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return &Client{
		Bus:     eventbus.New(),
		Peers:   peers,
		Sends:   sends,
		Lookups: NewLookupCap("username lookup", 30, 10),
		TestAPI: tg.NewClient(mock),
	}, mock
}
