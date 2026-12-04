package messaging

import (
	"errors"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

func TestDeleteToolsHiddenAndNeedConfirm(t *testing.T) {
	c, _ := newMockClient(t)
	def, _ := kernel.ParseExposure("")
	exposed, _ := def.Filter(c.Tools())
	for _, tool := range exposed {
		if tool.Tier == kernel.TierDestructive {
			t.Errorf("%s must be hidden by default", tool.Name)
		}
	}
	plus, _ := kernel.ParseExposure("default+delete_message")
	exposed, unknown := plus.Filter(c.Tools())
	found := false
	for _, tool := range exposed {
		if tool.Name == "tg_delete_messages" {
			found = true
			// No request may be made without confirm.
			h := tool.Handler.(func(DeleteMessagesArguments) (*mcp.ToolResponse, error))
			if _, err := h(DeleteMessagesArguments{Chat: "me", MessageIDs: []int{1}}); !errors.Is(err, kernel.ErrNotConfirmed) {
				t.Fatalf("want ErrNotConfirmed, got %v", err)
			}
		}
	}
	if !found || len(unknown) != 0 {
		t.Fatalf("chigwell name delete_message must expose tg_delete_messages (unknown %v)", unknown)
	}
}

func TestDeleteOnlyOwnMessagesOfThisChat(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(5, 6, 7, 8)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		&tg.Message{ID: 5, PeerID: &tg.PeerChat{ChatID: 2}, Out: true},
		&tg.Message{ID: 6, PeerID: &tg.PeerChat{ChatID: 2}},
		// Same id space, other chat: must never be deleted.
		&tg.Message{ID: 8, PeerID: &tg.PeerChat{ChatID: 99}, Out: true},
	}})
	mock.ExpectCall(&tg.MessagesDeleteMessagesRequest{Revoke: true, ID: []int{5}}).ThenResult(&tg.MessagesAffectedMessages{Pts: 1, PtsCount: 1})

	rsp, err := c.DeleteMessages(DeleteMessagesArguments{Chat: "cht[2]", MessageIDs: []int{5, 6, 7, 8}})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[DeleteMessagesResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Deleted) != 1 || got.Deleted[0] != 5 || len(got.NotYours) != 1 || got.NotYours[0] != 6 || len(got.NotFound) != 2 || !got.ForEveryone {
		t.Fatalf("%+v", got)
	}
}

func TestDeleteInChannelAndOthers(t *testing.T) {
	c, mock := newMockClient(t)
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: ch, ID: kerneltest.InIDs(4, 5)}).ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{
		&tg.Message{ID: 5, PeerID: &tg.PeerChannel{ChannelID: 3}},
		&tg.Message{ID: 4, PeerID: &tg.PeerChannel{ChannelID: 3}, Out: true},
	}})
	mock.ExpectCall(&tg.ChannelsDeleteMessagesRequest{Channel: ch, ID: []int{4, 5}}).ThenResult(&tg.MessagesAffectedMessages{})
	if _, err := c.DeleteMessages(DeleteMessagesArguments{Chat: "chn[3:33]", MessageIDs: []int{4, 5}, IncludeOthers: true}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteSavedMessagesIsLocal(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(9)}).ThenResult(selfMessage(9, false, nil))
	mock.ExpectCall(&tg.MessagesDeleteMessagesRequest{ID: []int{9}}).ThenResult(&tg.MessagesAffectedMessages{})
	if _, err := c.DeleteMessages(DeleteMessagesArguments{Chat: "me", MessageIDs: []int{9}}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteHistoryRepeatsUntilDone(t *testing.T) {
	c, mock := newMockClient(t)
	req := &tg.MessagesDeleteHistoryRequest{Peer: &tg.InputPeerChat{ChatID: 2}, Revoke: false}
	mock.ExpectCall(req).ThenResult(&tg.MessagesAffectedHistory{Offset: 10})
	mock.ExpectCall(req).ThenResult(&tg.MessagesAffectedHistory{})
	rsp, err := c.DeleteChatHistory(DeleteHistoryArguments{Chat: "cht[2]", OnlyForMe: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[DeleteHistoryResponse](t, rsp.Content[0].TextContent.Text); !got.Done || got.ForEveryone {
		t.Fatalf("%+v", got)
	}
}

func TestUnpinAllSkipsWhenNothingPinned(t *testing.T) {
	c, mock := newMockClient(t)
	peer := &tg.InputPeerChat{ChatID: 2}
	search := &tg.MessagesSearchRequest{Peer: peer, Filter: &tg.InputMessagesFilterPinned{}, Limit: 1}
	mock.ExpectCall(search).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		&tg.MessageService{ID: 5, PeerID: &tg.PeerChat{ChatID: 2}, Action: &tg.MessageActionPinMessage{}}}})
	rsp, err := c.UnpinAllMessages(UnpinAllArguments{Chat: "cht[2]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[kernel.ActionResponse](t, rsp.Content[0].TextContent.Text); got.Note != "nothing was pinned" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(search).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{&tg.Message{ID: 4, PeerID: &tg.PeerChat{ChatID: 2}, Pinned: true}}})
	mock.ExpectCall(&tg.MessagesUnpinAllMessagesRequest{Peer: peer}).ThenResult(&tg.MessagesAffectedHistory{})
	if _, err := c.UnpinAllMessages(UnpinAllArguments{Chat: "cht[2]"}); err != nil {
		t.Fatal(err)
	}
}
