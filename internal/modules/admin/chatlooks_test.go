package admin

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func TestEditChatAppearance(t *testing.T) {
	c, mock := newMockClient(t)
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	color := 5

	colorReq := &tg.ChannelsUpdateColorRequest{Channel: ch}
	colorReq.SetColor(5)
	colorReq.SetBackgroundEmojiID(777)
	mock.ExpectCall(colorReq).ThenRPCErr(&tgerr.Error{Code: 400, Type: "BOOSTS_REQUIRED"})
	mock.ExpectCall(&tg.ChannelsSetStickersRequest{Channel: ch, Stickerset: &tg.InputStickerSetShortName{ShortName: "Animals"}}).ThenTrue()
	mock.ExpectCall(&tg.ChannelsUpdateEmojiStatusRequest{Channel: ch, EmojiStatus: &tg.EmojiStatusEmpty{}}).ThenResult(&tg.Updates{})
	mock.ExpectCall(&tg.MessagesSetChatThemeRequest{Peer: &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}, Emoticon: "🏠"}).ThenResult(&tg.Updates{})

	rsp, err := c.EditChatAppearance(ChatAppearanceArguments{
		Chat: "chn[3:33]", Color: &color, BackgroundEmojiID: "777",
		StickerSet: "https://t.me/addstickers/Animals", EmojiStatus: "none", Theme: "🏠",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ChatSettingsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 4 || got.Results[0].Done || got.Results[0].Error == "" || !got.Results[1].Done || !got.Results[3].Done {
		t.Fatalf("%+v", got.Results)
	}

	bad := 30
	for _, a := range []ChatAppearanceArguments{
		{Chat: "chn[3:33]"},
		{Chat: "chn[3:33]", Color: &bad},
		{Chat: "chn[3:33]", EmojiStatus: "smile"},
	} {
		if _, err := c.EditChatAppearance(a); err == nil {
			t.Errorf("%+v: want error", a)
		}
	}
}
