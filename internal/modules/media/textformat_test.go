package media

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

// A channel post: photo, HTML caption, scheduled.
func TestSendFileFormattedScheduled(t *testing.T) {
	c, mock := enabledMock(t, 20)
	dir := t.TempDir()
	c.SetUploadDir(dir, 1)
	kerneltest.WriteFile(t, filepath.Join(dir, "post.jpg"), 50)
	at := time.Now().Add(2 * time.Hour).Truncate(time.Minute)

	mock.ExpectFunc(func(b bin.Encoder) {
		if _, ok := b.(*tg.UploadSaveFilePartRequest); !ok {
			t.Fatalf("want file part, got %T", b)
		}
	}).ThenTrue()
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.MessagesSendMediaRequest)
		if !ok || r.Message != "Sale today" || len(r.Entities) != 1 {
			t.Fatalf("unexpected %#v", b)
		}
		if d, ok := r.GetScheduleDate(); !ok || d != int(at.Unix()) {
			t.Fatalf("schedule %d %v", d, ok)
		}
	}).ThenResult(&tg.UpdateShortSentMessage{ID: 7})

	rsp, err := c.SendFile(SendFileArguments{Chat: "me", File: "post.jpg", Caption: "<b>Sale</b> today", Format: "html", ScheduleAt: at.Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[MediaSentResponse](t, rsp.Content[0].TextContent.Text); got.ScheduledAt == "" {
		t.Fatalf("%+v", got)
	}

	// The caption limit counts the visible text, not the tags.
	text, _, _ := c.FormatText("<b>"+strings.Repeat("x", maxCaptionLength)+"</b>", "html")
	if err := kernel.CheckLength("caption", text, maxCaptionLength); err != nil {
		t.Fatalf("tags must not count: %v", err)
	}
}
