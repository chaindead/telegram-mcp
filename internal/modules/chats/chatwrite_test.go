package chats

import (
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func TestMuteUntil(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := map[string]int{
		"":        kernel.MuteForever,
		"forever": kernel.MuteForever,
		"8h":      1_700_000_000 + 8*3600,
		"2d":      1_700_000_000 + 2*86400,
	}
	for in, want := range cases {
		if got, err := kernel.MuteUntil(in, now); err != nil || got != want {
			t.Errorf("%q: %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"soon", "10s", "400d", "-1h"} {
		if _, err := kernel.MuteUntil(bad, now); err == nil {
			t.Errorf("%q must fail", bad)
		}
	}
}

func TestMuteAndArchive(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindChat, ID: 2})
	peer := &tg.InputPeerChat{ChatID: 2}

	unmute := tg.InputPeerNotifySettings{}
	unmute.SetMuteUntil(0)
	mock.ExpectCall(&tg.AccountUpdateNotifySettingsRequest{Peer: &tg.InputNotifyPeer{Peer: peer}, Settings: unmute}).ThenTrue()
	if _, err := c.UnmuteChat(kernel.ChatArguments{Chat: "cht[2]"}); err != nil {
		t.Fatal(err)
	}

	mock.ExpectCall(&tg.FoldersEditPeerFoldersRequest{FolderPeers: []tg.InputFolderPeer{{Peer: peer, FolderID: 1}}}).ThenResult(&tg.Updates{})
	if _, err := c.ArchiveChat(kernel.ChatArguments{Chat: "cht[2]"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ArchiveChat(kernel.ChatArguments{Chat: "me"}); err == nil {
		t.Fatal("Saved Messages cannot be archived")
	}
}

func TestSubscribeRefusesInviteLinks(t *testing.T) {
	c, _ := newMockClient(t)
	for _, link := range []string{"https://t.me/+abc", "t.me/joinchat/abc", "+abc"} {
		if _, err := c.SubscribePublicChannel(SubscribeArguments{Channel: link}); err == nil || !strings.Contains(err.Error(), "invite") {
			t.Errorf("%s: %v", link, err)
		}
	}
}

func TestSubscribeIsCapped(t *testing.T) {
	c, mock := newMockClient(t)
	c.joins = kernel.NewLookupCap("channel join", 1, 1)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindChannel, ID: 3, AccessHash: 33, Username: "news"})
	mock.ExpectCall(&tg.ChannelsJoinChannelRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}}).ThenResult(&tg.Updates{})
	rsp, err := c.SubscribePublicChannel(SubscribeArguments{Channel: "@news"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[SubscribeResponse](t, rsp.Content[0].TextContent.Text); !got.Joined || got.Chat.Name != "news" {
		t.Fatalf("%+v", got)
	}
	if _, err := c.SubscribePublicChannel(SubscribeArguments{Channel: "@news"}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("second join must hit the cap, got %v", err)
	}
}

func TestMarkTopicAsRead(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindChannel, ID: 3, AccessHash: 33})
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	mock.ExpectCall(&tg.ChannelsGetForumTopicsByIDRequest{Channel: ch, Topics: []int{7}}).
		ThenResult(&tg.MessagesForumTopics{Topics: []tg.ForumTopicClass{&tg.ForumTopic{ID: 7, TopMessage: 90, UnreadCount: 3,
			Title: "t", FromID: &tg.PeerUser{UserID: 1}, NotifySettings: tg.PeerNotifySettings{}}}})
	mock.ExpectCall(&tg.MessagesReadDiscussionRequest{Peer: &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}, MsgID: 7, ReadMaxID: 90}).ThenTrue()
	if _, err := c.MarkTopicAsRead(kernel.TopicArguments{Chat: "chn[3:33]", TopicID: 7}); err != nil {
		t.Fatal(err)
	}
}

func TestTopicToolsNeedSendingAndValidate(t *testing.T) {
	c, _ := newMockClient(t)
	if _, err := c.CreateForumTopic(CreateTopicArguments{Chat: "chn[3:33]", Title: "x"}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("want disabled, got %v", err)
	}
	if _, err := c.EditForumTopic(EditTopicArguments{Chat: "chn[3:33]", TopicID: 2}); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatalf("want nothing-to-change, got %v", err)
	}
	if _, err := c.EditForumTopic(EditTopicArguments{Chat: "chn[3:33]", TopicID: 2, State: "delete"}); err == nil {
		t.Fatal("unknown state must fail")
	}
	if _, err := c.CreateForumTopic(CreateTopicArguments{Chat: "chn[3:33]", Title: strings.Repeat("a", 129)}); err == nil {
		t.Fatal("long title must fail")
	}
}

func TestCreateAndCloseTopic(t *testing.T) {
	c, mock := enabledMock(t, 20)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindChannel, ID: 3, AccessHash: 33})
	in := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}
	group := &tg.Channel{ID: 3, AccessHash: 33, Megagroup: true, Forum: true, Photo: &tg.ChatPhotoEmpty{}}
	dialogs := func() {
		mock.ExpectCall(&tg.MessagesGetPeerDialogsRequest{Peers: []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: in}}}).
			ThenResult(&tg.MessagesPeerDialogs{Chats: []tg.ChatClass{group}})
	}

	dialogs()
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.ChannelsCreateForumTopicRequest)
		if !ok || r.Title != "Plans" || r.IconEmojiID != 5 || r.RandomID == 0 {
			t.Fatalf("unexpected %#v", b)
		}
	}).ThenResult(&tg.Updates{})
	if _, err := c.CreateForumTopic(CreateTopicArguments{Chat: "chn[3:33]", Title: " Plans ", IconEmojiID: "5"}); err != nil {
		t.Fatal(err)
	}

	dialogs()
	rename := &tg.ChannelsEditForumTopicRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, TopicID: 9}
	rename.SetTitle("Done")
	closeReq := &tg.ChannelsEditForumTopicRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, TopicID: 9}
	closeReq.SetClosed(true)
	mock.ExpectCall(rename).ThenResult(&tg.Updates{})
	mock.ExpectCall(closeReq).ThenRPCErr(&tgerr.Error{Code: 400, Message: "TOPIC_NOT_MODIFIED", Type: "TOPIC_NOT_MODIFIED"})
	rsp, err := c.EditForumTopic(EditTopicArguments{Chat: "chn[3:33]", TopicID: 9, Title: "Done", State: "close"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[TopicResponse](t, rsp.Content[0].TextContent.Text); !got.Done || got.Note != "" {
		t.Fatalf("rename counts as a change: %+v", got)
	}
}
