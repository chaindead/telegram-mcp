package realtime

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tgmock"
)

// newMockClient is the module on a kernel whose Telegram API is a tgmock.Mock.
func newMockClient(t *testing.T) (*Module, *tgmock.Mock) {
	t.Helper()
	c, mock := kerneltest.NewMockClient(t)
	mod := New(c)
	return mod, mock
}
