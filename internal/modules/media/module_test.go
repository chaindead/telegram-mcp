package media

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

// enabledMock is newMockClient with sending allowed.
func enabledMock(t *testing.T, perHour int) (*Module, *tgmock.Mock) {
	t.Helper()
	c, mock := kerneltest.EnabledMock(t, perHour)
	mod := New(c)
	return mod, mock
}

// uploadClient is the module with an empty upload folder.
func uploadClient(t *testing.T) (*Module, string) {
	t.Helper()
	c, dir := kerneltest.UploadClient(t)
	mod := New(c)
	return mod, dir
}
