package app

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

func TestPhase15Aliases(t *testing.T) {
	e, _ := kernel.ParseExposure("read-only-list_folders")
	if e.Allows("tg_folders", kernel.TierRead) {
		t.Fatal("list_folders must map to tg_folders")
	}
}
