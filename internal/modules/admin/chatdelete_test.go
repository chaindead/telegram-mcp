package admin

import (
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestDeleteChat(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Add(nil, []tg.ChatClass{
		&tg.Channel{ID: 3, AccessHash: 33, Title: "Test channel", Photo: &tg.ChatPhotoEmpty{}},
		&tg.Chat{ID: 2, Title: "Old group", Photo: &tg.ChatPhotoEmpty{}},
	})

	if _, err := c.DeleteChat(DeleteChatArguments{Chat: "chn[3:33]", ConfirmTitle: "Test"}); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("wrong title must stop it: %v", err)
	}
	mock.ExpectCall(&tg.ChannelsDeleteChannelRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}}).ThenResult(&tg.Updates{})
	if _, err := c.DeleteChat(DeleteChatArguments{Chat: "chn[3:33]", ConfirmTitle: "Test channel"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.MessagesDeleteChatRequest{ChatID: 2}).ThenTrue()
	if _, err := c.DeleteChat(DeleteChatArguments{Chat: "cht[2]", ConfirmTitle: "Old group"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteChat(DeleteChatArguments{Chat: "chn[9:99]", ConfirmTitle: "x"}); err == nil || !strings.Contains(err.Error(), "not known") {
		t.Fatalf("unknown title: %v", err)
	}
}
