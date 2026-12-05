package messaging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestGetMessagesByIDDropsOtherChats(t *testing.T) {
	c, mock := newMockClient(t)
	// Ids of private chats are shared by the whole account: message 6 belongs
	// to another user and must not be returned.
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(5, 6)}).ThenResult(&tg.MessagesMessages{
		Messages: []tg.MessageClass{kerneltest.UserMsg(5, 1, "mine"), kerneltest.UserMsg(6, 2, "someone else's")},
		Users:    []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann"), kerneltest.TestUser(2, 22, "Bob", "bob")},
	})

	rsp, err := c.GetMessages(GetMessagesArguments{Chat: "usr[1:11]", MessageIDs: []int{5, 6}})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessagesPage](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 1 || got.Results[0].ID != 5 || len(got.NotFound) != 1 || got.NotFound[0] != 6 {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(rsp.Content[0].TextContent.Text, "someone else") {
		t.Fatal("message of another chat leaked")
	}
}

func TestGetMessagesPage(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesGetHistoryRequest{Peer: &tg.InputPeerChat{ChatID: 2}, AddOffset: 10, Limit: 10}).
		ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
			&tg.Message{ID: 30, PeerID: &tg.PeerChat{ChatID: 2}, FromID: &tg.PeerUser{UserID: 1}, Date: 1_700_000_000, Message: "x"},
		}})

	rsp, err := c.GetMessages(GetMessagesArguments{Chat: "cht[2]", Page: 2, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessagesPage](t, rsp.Content[0].TextContent.Text)
	if got.Page != 2 || got.HasMore || len(got.Results) != 1 || got.Results[0].ChatID != -2 || got.Results[0].FromID != 1 {
		t.Fatalf("%+v", got)
	}

	if _, err := c.GetMessages(GetMessagesArguments{Chat: "cht[2]", MessageIDs: make([]int, 101)}); err == nil {
		t.Fatal("more than 100 ids must fail without a request")
	}
}

func TestGetHistoryTopicPaging(t *testing.T) {
	c, mock := newMockClient(t)
	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}

	var page []tg.MessageClass
	for id := 200; id > 100; id-- {
		m := &tg.Message{ID: id, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_700_000_000 + id,
			ReplyTo: &tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 5}}
		page = append(page, m)
	}
	mock.ExpectCall(&tg.MessagesGetRepliesRequest{Peer: peer, MsgID: 5, Limit: 100}).
		ThenResult(&tg.MessagesChannelMessages{Messages: page, Chats: []tg.ChatClass{kerneltest.TestChannel(3, 33, "Forum", "forum", true)}})

	rsp, err := c.GetHistoryRecords(GetHistoryArguments{Chat: "chn[3:33]", TopicID: 5, Limit: 30})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessagesPage](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 30 || got.NextOffsetID != 171 {
		t.Fatalf("got %d results, next %d", len(got.Results), got.NextOffsetID)
	}
	// In a forum the header names the topic; it is not a reply.
	if r := got.Results[0]; r.TopicID != 5 || r.ReplyTo != 0 {
		t.Fatalf("topic fields: %+v", r)
	}
}

func TestListMessagesSearchAndPeriod(t *testing.T) {
	c, mock := newMockClient(t)
	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}

	req := &tg.MessagesSearchRequest{Peer: peer, Q: "deploy", Filter: &tg.InputMessagesFilterEmpty{}, Limit: 20}
	req.SetTopMsgID(5)
	mock.ExpectCall(req).ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{
		&tg.Message{ID: 9, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_700_000_000, Message: "deploy done"},
	}})
	rsp, err := c.ListMessages(ListMessagesArguments{Chat: "chn[3:33]", Query: "deploy", TopicID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[MessagesPage](t, rsp.Content[0].TextContent.Text); len(got.Results) != 1 || got.NextOffsetID != 0 {
		t.Fatalf("%+v", got)
	}

	// Without a query the history is walked back and stops at since.
	mock.ExpectCall(&tg.MessagesGetHistoryRequest{Peer: peer, Limit: 100}).ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{
		&tg.Message{ID: 3, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 2_000_000_000},
		&tg.Message{ID: 2, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_000_000_000},
	}})
	rsp, err = c.ListMessages(ListMessagesArguments{Chat: "chn[3:33]", Since: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[MessagesPage](t, rsp.Content[0].TextContent.Text); len(got.Results) != 1 || got.Results[0].ID != 3 {
		t.Fatalf("%+v", got)
	}

	if _, err := c.ListMessages(ListMessagesArguments{Chat: "chn[3:33]", Since: "yesterday-ish"}); err == nil {
		t.Fatal("bad date must fail without a request")
	}
}

func TestGetMessageContext(t *testing.T) {
	c, mock := newMockClient(t)
	chat := &tg.InputPeerChat{ChatID: 2}
	msg := func(id, replyTo int) *tg.Message {
		m := &tg.Message{ID: id, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000 + id}
		if replyTo > 0 {
			m.ReplyTo = &tg.MessageReplyHeader{ReplyToMsgID: replyTo}
		}
		return m
	}
	mock.ExpectCall(&tg.MessagesGetHistoryRequest{Peer: chat, OffsetID: 50, AddOffset: -3, Limit: 6}).
		ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{msg(53, 0), msg(52, 0), msg(51, 0), msg(50, 10), msg(49, 0), msg(48, 0)}})
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(10)}).
		ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{msg(10, 0)}})

	rsp, err := c.GetMessageContext(MessageContextArguments{Chat: "cht[2]", MessageID: 50, ContextSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessageContextResponse](t, rsp.Content[0].TextContent.Text)
	ids := []int{}
	for _, r := range got.Results {
		ids = append(ids, r.ID)
	}
	if len(ids) != 5 || ids[0] != 48 || ids[4] != 52 || !got.Results[2].IsTarget || len(got.Replied) != 1 || got.Replied[0].ID != 10 {
		t.Fatalf("ids %v, %+v", ids, got)
	}
}

func TestGetMessageReactionsHiddenList(t *testing.T) {
	c, mock := newMockClient(t)
	m := &tg.Message{ID: 7, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_700_000_000}
	m.SetReactions(tg.MessageReactions{Results: []tg.ReactionCount{{Reaction: &tg.ReactionEmoji{Emoticon: "👍"}, Count: 12}}})
	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, ID: kerneltest.InIDs(7)}).
		ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{m}})

	// can_see_list is false: no list request is made.
	rsp, err := c.GetMessageReactions(MessageReactionsArguments{Chat: "chn[3:33]", MessageID: 7})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessageReactionsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Totals) != 1 || got.Totals[0].Reaction != "👍" || got.Totals[0].Count != 12 || got.Note == "" || len(got.Reactors) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestGetMessageReactionsList(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"usr[2:22]"})
	m := &tg.Message{ID: 7, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000}
	m.SetReactions(tg.MessageReactions{CanSeeList: true, Results: []tg.ReactionCount{{Reaction: &tg.ReactionCustomEmoji{DocumentID: 99}, Count: 2}}})
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(7)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{m}})
	mock.ExpectCall(&tg.MessagesGetMessageReactionsListRequest{Peer: &tg.InputPeerChat{ChatID: 2}, ID: 7, Limit: 50}).
		ThenResult(&tg.MessagesMessageReactionsList{
			Count: 2,
			Reactions: []tg.MessagePeerReaction{
				{PeerID: &tg.PeerUser{UserID: 1}, Reaction: &tg.ReactionCustomEmoji{DocumentID: 99}, Date: 1_700_000_100},
				{PeerID: &tg.PeerUser{UserID: 2}, Reaction: &tg.ReactionCustomEmoji{DocumentID: 99}, Date: 1_700_000_200},
			},
			Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann"), kerneltest.TestUser(2, 22, "Bob", "bob")},
		})

	rsp, err := c.GetMessageReactions(MessageReactionsArguments{Chat: "cht[2]", MessageID: 7})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessageReactionsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Reactors) != 1 || got.Reactors[0].Peer.Username != "ann" || got.Reactors[0].Reaction != "custom:99" {
		t.Fatalf("blocked reactor must be hidden: %+v", got)
	}
}

func TestGetDraftsHidesBlocked(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"cht[2]"})
	mock.ExpectCall(&tg.MessagesGetAllDraftsRequest{}).ThenResult(&tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateDraftMessage{Peer: &tg.PeerUser{UserID: 1}, Draft: &tg.DraftMessage{Message: "hi Ann", Date: 1_700_000_000}},
			&tg.UpdateDraftMessage{Peer: &tg.PeerChat{ChatID: 2}, Draft: &tg.DraftMessage{Message: "secret", Date: 1_700_000_000}},
		},
		Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")},
		Chats: []tg.ChatClass{kerneltest.TestChat(2, "Team")},
	})

	rsp, err := c.GetDrafts(kernel.EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[DraftsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Count != 1 || got.Results[0].Text != "hi Ann" || got.Results[0].Chat.ChatID != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestListInlineButtons(t *testing.T) {
	c, mock := newMockClient(t)
	bot := &tg.InputPeerUser{UserID: 1, AccessHash: 11}
	m := kerneltest.UserMsg(4, 1, "choose")
	m.ReplyMarkup = &tg.ReplyInlineMarkup{Rows: []tg.KeyboardButtonRow{
		{Buttons: []tg.KeyboardButtonClass{&tg.KeyboardButtonCallback{Text: "Pay", Data: []byte("x"), RequiresPassword: true}}},
		{Buttons: []tg.KeyboardButtonClass{&tg.KeyboardButtonURL{Text: "Site", URL: "https://example.com"}, &tg.KeyboardButtonCopy{Text: "Code", CopyText: "123"}}},
	}}
	mock.ExpectCall(&tg.MessagesGetHistoryRequest{Peer: bot, Limit: 20}).
		ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{kerneltest.UserMsg(5, 1, "plain"), m}})

	rsp, err := c.ListInlineButtons(InlineButtonsArguments{Chat: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[InlineButtonsResponse](t, rsp.Content[0].TextContent.Text)
	if got.MessageID != 4 || got.Keyboard != "inline" || len(got.Results) != 3 {
		t.Fatalf("%+v", got)
	}
	if b := got.Results[0]; b.Kind != "callback" || !b.RequiresPassword {
		t.Fatalf("%+v", b)
	}
	if b := got.Results[2]; b.Kind != "copy" || b.Row != 1 || b.Col != 1 || b.Index != 2 || b.CopyText != "123" {
		t.Fatalf("%+v", b)
	}

	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(5)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{kerneltest.UserMsg(5, 1, "plain")}})
	if _, err := c.ListInlineButtons(InlineButtonsArguments{Chat: "usr[1:11]", MessageID: 5}); err == nil || !strings.Contains(err.Error(), "no buttons") {
		t.Fatalf("want no-buttons error, got %v", err)
	}
}

func TestListCalls(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesSearchRequest{Peer: &tg.InputPeerEmpty{}, Filter: &tg.InputMessagesFilterPhoneCalls{}, Limit: 50}).
		ThenResult(&tg.MessagesMessages{
			Messages: []tg.MessageClass{
				&tg.MessageService{ID: 9, Out: true, PeerID: &tg.PeerUser{UserID: 1}, Date: 1_700_000_000,
					Action: &tg.MessageActionPhoneCall{Duration: 65, Reason: &tg.PhoneCallDiscardReasonHangup{}}},
				&tg.MessageService{ID: 8, PeerID: &tg.PeerUser{UserID: 1}, Date: 1_699_000_000,
					Action: &tg.MessageActionPhoneCall{Video: true, Reason: &tg.PhoneCallDiscardReasonMissed{}}},
			},
			Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")},
		})

	rsp, err := c.ListCalls(ListCallsArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ListCallsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 2 || got.Results[0].Direction != "outgoing" || got.Results[0].Duration != 65 ||
		got.Results[1].EndReason != "missed" || !got.Results[1].Video || got.Results[0].Peer.Username != "ann" {
		t.Fatalf("%+v", got)
	}

	if _, err := c.ListCalls(ListCallsArguments{Chat: "cht[2]"}); err == nil {
		t.Fatal("calls with a group must fail without a request")
	}
}

func TestGetSendAs(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.GetSendAs(kernel.ChatArguments{Chat: "cht[2]"}); err == nil {
		t.Fatal("basic group must fail without a request")
	}

	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}
	mock.ExpectCall(&tg.ChannelsGetSendAsRequest{Peer: peer}).ThenResult(&tg.ChannelsSendAsPeers{
		Peers: []tg.SendAsPeer{{Peer: &tg.PeerUser{UserID: 1}}, {Peer: &tg.PeerChannel{ChannelID: 4}, PremiumRequired: true}},
		Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")},
		Chats: []tg.ChatClass{kerneltest.TestChannel(4, 44, "My channel", "mine", false)},
	})
	rsp, err := c.GetSendAs(kernel.ChatArguments{Chat: "chn[3:33]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[SendAsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 2 || got.Results[1].Peer.ChatID != -1000000000004 || !got.Results[1].PremiumRequired {
		t.Fatalf("%+v", got)
	}
}

func TestExportUnreadMessages(t *testing.T) {
	c, mock := newMockClient(t)
	dir := t.TempDir()
	c.SetExportDir(dir)
	c.SetChatAccess(nil, []string{"cht[2]"})

	ann := &tg.InputPeerUser{UserID: 1, AccessHash: 11}
	d := kerneltest.TestDialog(&tg.PeerUser{UserID: 1}, 2, 0, 12)
	d.ReadInboxMaxID = 9
	mock.ExpectCall(&tg.MessagesGetPeerDialogsRequest{Peers: []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: ann}}}).
		ThenResult(&tg.MessagesPeerDialogs{Dialogs: []tg.DialogClass{d}, Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")}, State: tg.UpdatesState{}})
	out := kerneltest.UserMsg(11, 1, "my reply")
	out.Out = true
	mock.ExpectCall(&tg.MessagesGetHistoryRequest{Peer: ann, Limit: 100, MinID: 9}).
		ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{kerneltest.UserMsg(12, 1, "second"), out, kerneltest.UserMsg(10, 1, "first")}})

	// The blocked chat is refused before any request; nothing is marked read
	// (the mock fails on any unexpected request).
	rsp, err := c.ExportUnreadMessages(ExportUnreadArguments{Chats: []string{"usr[1:11]", "cht[2]"}, File: "u.json"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ExportUnreadResponse](t, rsp.Content[0].TextContent.Text)
	if got.Chats != 2 || got.Messages != 2 || len(got.Errors) != 1 || !strings.Contains(got.Errors[0], "TG_BLOCKED_CHATS") {
		t.Fatalf("%+v", got)
	}

	data, err := os.ReadFile(filepath.Join(dir, "u.json"))
	if err != nil {
		t.Fatal(err)
	}
	file := kerneltest.Decode[unreadFile](t, string(data))
	msgs := file.Chats[1].Messages
	if file.Chats[1].Unread != 2 || len(msgs) != 2 || msgs[0].Text != "first" || msgs[1].Text != "second" {
		t.Fatalf("%+v", file.Chats)
	}

	if _, err := c.ExportUnreadMessages(ExportUnreadArguments{Chats: []string{"me"}, File: "../x.json"}); err == nil {
		t.Fatal("file outside the export folder must be refused")
	}
}

func TestMessageToolAliases(t *testing.T) {
	e, err := kernel.ParseExposure("read-only-search_messages")
	if err != nil {
		t.Fatal(err)
	}
	if e.Allows("tg_search", kernel.TierRead) || !e.Allows("tg_get_history", kernel.TierRead) || e.Allows("tg_export_unread_messages", kernel.TierWrite) {
		t.Fatal("aliases or tiers")
	}
	e, _ = kernel.ParseExposure("read-only+export_chat_history")
	if !e.Allows("tg_export", kernel.TierWrite) {
		t.Fatal("export_chat_history must map to tg_export")
	}
}
