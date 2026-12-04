package chats

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
)

func TestDialogsHideBlockedChats(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"chn[2:22]"})

	mock.ExpectCall(&tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: kernel.DefaultDialogsLimit}).
		ThenResult(&tg.MessagesDialogs{
			Dialogs: []tg.DialogClass{
				&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 1}, NotifySettings: tg.PeerNotifySettings{}},
				&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 2}, NotifySettings: tg.PeerNotifySettings{}},
			},
			Chats: []tg.ChatClass{
				&tg.Channel{ID: 1, AccessHash: 11, Title: "Visible", Photo: &tg.ChatPhotoEmpty{}},
				&tg.Channel{ID: 2, AccessHash: 22, Title: "Hidden", Photo: &tg.ChatPhotoEmpty{}},
			},
		})

	rsp, err := c.GetDialogs(DialogsArguments{})
	if err != nil {
		t.Fatal(err)
	}
	text := rsp.Content[0].TextContent.Text
	if !strings.Contains(text, "Visible") || strings.Contains(text, "Hidden") {
		t.Fatalf("blocked chat must not be listed: %s", text)
	}
}
