// Package media is the media module: inspecting, downloading and sending
// photos, videos, files, stickers, GIFs and custom emoji.
package media

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the media module of one account.
type Module struct {
	*kernel.Client

	downloadDir string
	downloadMax int64
	downloads   downloadJobs
}

// New returns the media module on top of the shared kernel.
func New(c *kernel.Client) *Module { return &Module{Client: c} }
