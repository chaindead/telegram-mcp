package messaging

import (
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
)

func TestParseTimeArg(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	cases := map[string]time.Time{
		"24h":              now.Add(-24 * time.Hour),
		"7d":               now.AddDate(0, 0, -7),
		"2w":               now.AddDate(0, 0, -14),
		"30m":              now.Add(-30 * time.Minute),
		"2026-11-20":       time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local),
		"2026-11-20 09:30": time.Date(2026, 11, 20, 9, 30, 0, 0, time.Local),
	}
	for in, want := range cases {
		got, err := kernel.ParseTimeArg(in, now)
		if err != nil || !got.Equal(want) {
			t.Errorf("%q: got %v %v, want %v", in, got, err, want)
		}
	}
	if _, err := kernel.ParseTimeArg("last week", now); err == nil {
		t.Error("want error")
	}
}

func TestParseRangeUntilWholeDay(t *testing.T) {
	now := time.Now()
	from, to, err := parseRange("2026-11-01", "2026-11-30", now)
	if err != nil {
		t.Fatal(err)
	}
	if from.Day() != 1 || to.Day() != 30 || to.Hour() != 23 || to.Minute() != 59 {
		t.Fatalf("from %v to %v", from, to)
	}
	if _, _, err := parseRange("2026-11-30", "2026-11-01", now); err == nil {
		t.Fatal("until before since must fail")
	}
}

func TestConvertAndMedia(t *testing.T) {
	e := kernel.NewEntities(
		[]tg.UserClass{&tg.User{ID: 1, FirstName: "Ann", Username: "ann"}},
		[]tg.ChatClass{&tg.Channel{ID: 2, Title: "News", Username: "news"}},
	)
	m := &tg.Message{
		ID:      10,
		Date:    1_700_000_000,
		Message: "hi",
		PeerID:  &tg.PeerChannel{ChannelID: 2},
		FromID:  &tg.PeerUser{UserID: 1},
		ReplyTo: &tg.MessageReplyHeader{ReplyToMsgID: 9},
		Media:   &tg.MessageMediaPhoto{},
	}
	m.SetViews(42)

	got := e.Convert(m, true)
	if got.Chat != "news" || got.ChatTitle != "News" || got.From != "ann" || got.FromTitle != "Ann" ||
		got.ReplyTo != 9 || got.Media != "photo" || got.Views != 42 {
		t.Fatalf("%+v", got)
	}

	voice := &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true}}}}
	file := &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: "a.pdf"}}}}
	if kernel.MediaType(voice) != "voice" || kernel.MediaType(file) != "file: a.pdf" || kernel.MediaType(nil) != "" {
		t.Fatal(kernel.MediaType(voice), kernel.MediaType(file))
	}
}
