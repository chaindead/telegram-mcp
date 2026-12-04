package tg

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func TestFormatText(t *testing.T) {
	c, _ := newMockClient(t)
	text, ents, err := c.formatText(`<b>New</b> site for <a href="https://example.com">a salon</a>`, "html")
	if err != nil {
		t.Fatal(err)
	}
	if text != "New site for a salon" || len(ents) != 2 {
		t.Fatalf("%q %#v", text, ents)
	}
	if _, ok := ents[0].(*tg.MessageEntityBold); !ok {
		t.Fatalf("first entity %T", ents[0])
	}
	if u, ok := ents[1].(*tg.MessageEntityTextURL); !ok || u.URL != "https://example.com" {
		t.Fatalf("link %#v", ents[1])
	}

	if text, ents, _ := c.formatText("<b>kept</b>", ""); text != "<b>kept</b>" || ents != nil {
		t.Fatal("plain must keep the text as is")
	}
	if _, _, err := c.formatText("x", "markdown"); err == nil {
		t.Fatal("unknown format")
	}
	// A mention of a user without a known access hash stays plain text.
	if text, ents, err := c.formatText(`<a href="tg://user?id=99">x</a>`, "html"); err != nil || text != "x" || len(ents) != 0 {
		t.Fatalf("unknown mention: %q %v %v", text, ents, err)
	}
	c.peers.put(Peer{Kind: PeerKindUser, ID: 99, AccessHash: 990})
	if _, ents, _ := c.formatText(`<a href="tg://user?id=99">x</a>`, "html"); len(ents) != 1 {
		t.Fatalf("known mention: %v", ents)
	}
}

// A channel post: photo, HTML caption, scheduled.
func TestSendFileFormattedScheduled(t *testing.T) {
	c, mock := enabledMock(t, 20)
	dir := t.TempDir()
	c.SetUploadDir(dir, 1)
	writeFile(t, filepath.Join(dir, "post.jpg"), 50)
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
	if got := decode[MediaSentResponse](t, rsp.Content[0].TextContent.Text); got.ScheduledAt == "" {
		t.Fatalf("%+v", got)
	}

	// The caption limit counts the visible text, not the tags.
	text, _, _ := c.formatText("<b>"+strings.Repeat("x", maxCaptionLength)+"</b>", "html")
	if err := checkLength("caption", text, maxCaptionLength); err != nil {
		t.Fatalf("tags must not count: %v", err)
	}
}
