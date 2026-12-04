package chats

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func dialogsRequest() *tg.MessagesGetDialogsRequest {
	return &tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: kernel.DefaultDialogsLimit}
}

// threeDialogs: a user, a basic group with 2 unread, and a muted supergroup with 5 unread.
func threeDialogs() *tg.MessagesDialogs {
	return &tg.MessagesDialogs{
		Dialogs: []tg.DialogClass{
			kerneltest.TestDialog(&tg.PeerUser{UserID: 1}, 0, 0, 0),
			kerneltest.TestDialog(&tg.PeerChat{ChatID: 2}, 2, 0, 0),
			kerneltest.TestDialog(&tg.PeerChannel{ChannelID: 3}, 5, 2_000_000_000, 0),
		},
		Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")},
		Chats: []tg.ChatClass{kerneltest.TestChat(2, "Team"), kerneltest.TestChannel(3, 33, "Forum", "forum", true)},
	}
}

func TestMarkedID(t *testing.T) {
	if kernel.MarkedID(kernel.PeerKindUser, 5) != 5 || kernel.MarkedID(kernel.PeerKindChat, 5) != -5 || kernel.MarkedID(kernel.PeerKindChannel, 5) != -1000000000005 {
		t.Fatal("marked ids")
	}
	// Marked ids round-trip through the resolver's parser.
	kind, id, ok := kernel.ParseNumericID("-1000000000005")
	if !ok || kind != kernel.PeerKindChannel || id != 5 {
		t.Fatalf("round trip: %s %d %v", kind, id, ok)
	}
}

func TestGetChatsPaging(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(dialogsRequest()).ThenResult(threeDialogs())
	mock.ExpectCall(dialogsRequest()).ThenResult(threeDialogs())

	rsp, err := c.GetChats(GetChatsArguments{PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	p1 := kerneltest.Decode[GetChatsResponse](t, rsp.Content[0].TextContent.Text)
	if len(p1.Results) != 2 || !p1.HasMore || p1.Results[0].Title != "Ann" || p1.Results[1].ChatID != -2 {
		t.Fatalf("page 1: %+v", p1)
	}

	rsp, err = c.GetChats(GetChatsArguments{Page: 2, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	p2 := kerneltest.Decode[GetChatsResponse](t, rsp.Content[0].TextContent.Text)
	if len(p2.Results) != 1 || p2.HasMore || p2.Results[0].Type != "supergroup" || p2.Results[0].ChatID != -1000000000003 {
		t.Fatalf("page 2: %+v", p2)
	}
}

func TestListChatsFilters(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"cht[2]"})

	// Unread groups: the basic group is blocked, the supergroup is unread but muted.
	mock.ExpectCall(dialogsRequest()).ThenResult(threeDialogs())
	rsp, err := c.ListChats(ListChatsArguments{ChatType: "group", UnreadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ListChatsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 1 || got.Results[0].Title != "Forum" || !got.Results[0].Muted || got.Results[0].Unread != 5 {
		t.Fatalf("unread groups: %+v", got)
	}

	mock.ExpectCall(dialogsRequest()).ThenResult(threeDialogs())
	rsp, err = c.ListChats(ListChatsArguments{UnreadOnly: true, UnmutedOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ListChatsResponse](t, rsp.Content[0].TextContent.Text); len(got.Results) != 0 {
		t.Fatalf("unread+unmuted must be empty (group blocked, supergroup muted): %+v", got)
	}

	if _, err := c.ListChats(ListChatsArguments{ChatType: "planet"}); err == nil {
		t.Fatal("unknown chat_type must fail without a request")
	}
}

func TestGetChat(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Add(nil, []tg.ChatClass{kerneltest.TestChannel(3, 33, "Forum", "forum", true)})

	ch := kerneltest.TestChannel(3, 33, "Forum", "forum", true)
	ch.SetParticipantsCount(42)
	mock.ExpectCall(&tg.MessagesGetPeerDialogsRequest{Peers: []tg.InputDialogPeerClass{
		&tg.InputDialogPeer{Peer: &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}},
	}}).ThenResult(&tg.MessagesPeerDialogs{
		Dialogs:  []tg.DialogClass{kerneltest.TestDialog(&tg.PeerChannel{ChannelID: 3}, 4, 0, 10)},
		Messages: []tg.MessageClass{&tg.Message{ID: 10, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_700_000_000, Message: "hello"}},
		Chats:    []tg.ChatClass{ch},
		State:    tg.UpdatesState{},
	})

	rsp, err := c.GetChat(kernel.ChatArguments{Chat: "@forum"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[GetChatResponse](t, rsp.Content[0].TextContent.Text)
	if got.ParticipantsCount != 42 || got.Unread != 4 || got.LastMessage == nil || got.LastMessage.Text != "hello" || got.Type != "supergroup" {
		t.Fatalf("%+v", got)
	}
}

func TestGetFullChatChannel(t *testing.T) {
	c, mock := newMockClient(t)

	full := &tg.ChannelFull{ID: 3, About: "About us", ChatPhoto: &tg.PhotoEmpty{}, NotifySettings: tg.PeerNotifySettings{}}
	full.SetParticipantsCount(1000)
	full.SetLinkedChatID(7)
	mock.ExpectCall(&tg.ChannelsGetFullChannelRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}}).
		ThenResult(&tg.MessagesChatFull{FullChat: full, Chats: []tg.ChatClass{kerneltest.TestChannel(3, 33, "News", "news", false)}})

	rsp, err := c.GetFullChat(kernel.ChatArguments{Chat: "chn[3:33]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[GetFullChatResponse](t, rsp.Content[0].TextContent.Text)
	if got.About != "About us" || got.ParticipantsCount != 1000 || got.LinkedChatID != -1000000000007 || got.Type != "channel" || got.Title != "News" {
		t.Fatalf("%+v", got)
	}
}

func TestListTopics(t *testing.T) {
	c, mock := newMockClient(t)
	req := &tg.ChannelsGetForumTopicsRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, Limit: 100}

	mock.ExpectCall(req).ThenRPCErr(&tgerr.Error{Code: 400, Message: "CHANNEL_FORUM_MISSING", Type: "CHANNEL_FORUM_MISSING"})
	if _, err := c.ListTopics(ListTopicsArguments{Chat: "chn[3:33]"}); err == nil || !strings.Contains(err.Error(), "forum topics enabled") {
		t.Fatalf("want friendly forum error, got %v", err)
	}

	topic := &tg.ForumTopic{ID: 5, Title: "Releases", TopMessage: 9, UnreadCount: 2, FromID: &tg.PeerUser{UserID: 1}, NotifySettings: tg.PeerNotifySettings{}}
	mock.ExpectCall(req).ThenResult(&tg.MessagesForumTopics{
		Count:    1,
		Topics:   []tg.ForumTopicClass{topic},
		Messages: []tg.MessageClass{&tg.Message{ID: 9, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_700_000_000}},
	})
	rsp, err := c.ListTopics(ListTopicsArguments{Chat: "chn[3:33]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ListTopicsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Total != 1 || len(got.Results) != 1 || got.Results[0].Title != "Releases" || got.Results[0].Unread != 2 || got.Results[0].LastActivity == "" {
		t.Fatalf("%+v", got)
	}

	if _, err := c.ListTopics(ListTopicsArguments{Chat: "cht[2]"}); err == nil {
		t.Fatal("a basic group has no topics: must fail without a request")
	}
}

func TestResolveUsernameTool(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.ContactsResolveUsernameRequest{Username: "news"}).ThenResult(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerChannel{ChannelID: 3},
		Chats: []tg.ChatClass{kerneltest.TestChannel(3, 33, "News", "news", false)},
	})

	rsp, err := c.ResolveUsername(ResolveUsernameArguments{Username: "https://t.me/news/12"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ResolveUsernameResponse](t, rsp.Content[0].TextContent.Text)
	if got.ChatID != -1000000000003 || got.Type != "channel" || got.Username != "news" {
		t.Fatalf("%+v", got)
	}

	if _, err := c.ResolveUsername(ResolveUsernameArguments{Username: " @ "}); err == nil {
		t.Fatal("empty username must fail without a request")
	}
}

func TestResolveUsernameBlocked(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"chn[3:33]"})
	mock.ExpectCall(&tg.ContactsResolveUsernameRequest{Username: "news"}).ThenResult(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerChannel{ChannelID: 3},
		Chats: []tg.ChatClass{kerneltest.TestChannel(3, 33, "News", "news", false)},
	})
	if _, err := c.ResolveUsername(ResolveUsernameArguments{Username: "news"}); err == nil || !strings.Contains(err.Error(), "TG_BLOCKED_CHATS") {
		t.Fatalf("blocked chat must be refused, got %v", err)
	}
}

func TestReadByAndLinkErrors(t *testing.T) {
	c, mock := newMockClient(t)

	mock.ExpectCall(&tg.MessagesGetMessageReadParticipantsRequest{Peer: &tg.InputPeerChat{ChatID: 2}, MsgID: 7}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "MSG_TOO_OLD", Type: "MSG_TOO_OLD"})
	if _, err := c.GetMessageReadBy(kernel.MessageRefArguments{Chat: "cht[2]", MessageID: 7}); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Fatalf("want friendly too-old error, got %v", err)
	}

	mock.ExpectCall(&tg.MessagesGetMessageReadParticipantsRequest{Peer: &tg.InputPeerChat{ChatID: 2}, MsgID: 8}).
		ThenResult(&tg.ReadParticipantDateVector{Elems: []tg.ReadParticipantDate{{UserID: 1, Date: 1_700_000_000}}})
	rsp, err := c.GetMessageReadBy(kernel.MessageRefArguments{Chat: "cht[2]", MessageID: 8})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ReadByResponse](t, rsp.Content[0].TextContent.Text); got.Count != 1 || got.ReadBy[0].ReadAt == "" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.MessagesGetMessageReadParticipantsRequest{Peer: &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}, MsgID: 9}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "PEER_ID_INVALID", Type: "PEER_ID_INVALID"})
	if _, err := c.GetMessageReadBy(kernel.MessageRefArguments{Chat: "chn[3:33]", MessageID: 9}); err == nil || !strings.Contains(err.Error(), "small groups") {
		t.Fatalf("want friendly channel error, got %v", err)
	}

	if _, err := c.GetMessageLink(MessageLinkArguments{Chat: "cht[2]", MessageID: 1}); err == nil {
		t.Fatal("basic groups have no message links: must fail without a request")
	}
	mock.ExpectCall(&tg.ChannelsExportMessageLinkRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, ID: 5}).
		ThenResult(&tg.ExportedMessageLink{Link: "https://t.me/news/5"})
	rsp, err = c.GetMessageLink(MessageLinkArguments{Chat: "chn[3:33]", MessageID: 5})
	if err != nil || !strings.Contains(rsp.Content[0].TextContent.Text, "t.me/news/5") {
		t.Fatalf("%v %v", rsp, err)
	}
}

func TestExposureAliases(t *testing.T) {
	e, err := kernel.ParseExposure("read-only-search_public_chats-get_me")
	if err != nil {
		t.Fatal(err)
	}
	if e.Allows("tg_search_chats", kernel.TierRead) || e.Allows("tg_me", kernel.TierRead) || !e.Allows("tg_get_chat", kernel.TierRead) {
		t.Fatal("chigwell names must map to the equivalent tools")
	}
}
