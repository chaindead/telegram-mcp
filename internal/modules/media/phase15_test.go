package media

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestEmojiPack(t *testing.T) {
	for in, want := range map[string]string{"https://t.me/addemoji/Cats_1": "Cats_1", "tg://addemoji?set=Dogs": "Dogs", "Plain_9": "Plain_9", "not a name!": ""} {
		if got := packShortName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}

	c, mock := newMockClient(t)
	if _, err := c.GetCustomEmojiPack(EmojiPackArguments{Pack: "??"}); err == nil {
		t.Fatal("bad pack name must fail without a request")
	}
	doc := &tg.Document{ID: 77, MimeType: "video/webm", Thumbs: nil, Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeCustomEmoji{Alt: "🐱", Free: true, Stickerset: &tg.InputStickerSetEmpty{}}}}
	mock.ExpectCall(&tg.MessagesGetStickerSetRequest{Stickerset: &tg.InputStickerSetShortName{ShortName: "Cats_1"}}).ThenResult(&tg.MessagesStickerSet{
		Set:       tg.StickerSet{ID: 5, Title: "Cats", ShortName: "Cats_1", Count: 1, Emojis: true},
		Documents: []tg.DocumentClass{doc},
	})
	rsp, err := c.GetCustomEmojiPack(EmojiPackArguments{Pack: "t.me/addemoji/Cats_1"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[EmojiPackResponse](t, rsp.Content[0].TextContent.Text)
	if got.Pack.URL != "https://t.me/addemoji/Cats_1" || len(got.Emojis) != 1 || got.Emojis[0].Alt != "🐱" || got.Emojis[0].Format != "video" || got.Emojis[0].DocumentID != "77" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.MessagesGetEmojiStickersRequest{}).ThenResult(&tg.MessagesAllStickers{Sets: []tg.StickerSet{{ID: 5, Title: "Cats", ShortName: "Cats_1", Emojis: true}}})
	rsp, err = c.GetCustomEmojiPacks(EmojiPacksArguments{})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[EmojiPacksResponse](t, rsp.Content[0].TextContent.Text); got.Source != "installed" || len(got.Results) != 1 {
		t.Fatalf("%+v", got)
	}
}
