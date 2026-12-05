// Package realtime is the realtime module: Telegram updates while the server
// runs, the event log tools wait on, incoming message bursts and the feed file.
package realtime

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the realtime module of one account.
type Module struct {
	*kernel.Client

	events *eventLog
	bursts *burstTracker
	feed   *incomingFeed
}

// New returns the realtime module on top of the shared kernel. Nothing runs
// until EnableEvents.
func New(c *kernel.Client) *Module { return &Module{Client: c} }
