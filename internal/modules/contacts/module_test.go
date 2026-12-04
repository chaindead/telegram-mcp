package contacts

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tgmock"
)

// newMockClient is the module on a kernel whose Telegram API is a tgmock.Mock.
func newMockClient(t *testing.T) (*Module, *tgmock.Mock) {
	t.Helper()
	c, mock := kerneltest.NewMockClient(t)
	mod, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	return mod, mock
}
