package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgmock"
)

// newMockClient returns a Client whose Telegram API is a tgmock.Mock:
// every request must be expected, and unmet expectations fail the test.
// Nothing reaches Telegram.
func newMockClient(t *testing.T) (*Client, *tgmock.Mock) {
	t.Helper()

	mock := tgmock.NewRequire(t)
	peers, err := NewPeerCache(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	sends, err := newSendLog(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	audit, err := newAuditLog(nil, "")
	if err != nil {
		t.Fatal(err)
	}

	return &Client{
		peers:   peers,
		sends:   sends,
		audit:   audit,
		lookups: newLookupCap("username lookup", 30, 10),
		testAPI: tg.NewClient(mock),
	}, mock
}
