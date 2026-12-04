package admin

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func TestSnake(t *testing.T) {
	for in, want := range map[string]string{"ViewMessages": "view_messages", "ChangeTitle": "change_title", "SendGifs": "send_gifs", "PrevValue": "prev_value", "ToggleNoForwards": "toggle_no_forwards"} {
		if got := kernel.Snake(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func basicGroupFull() *tg.MessagesChatFull {
	bot := kerneltest.TestUser(3, 33, "Helper", "helperbot")
	bot.Bot = true
	ann := kerneltest.TestUser(1, 11, "Ann", "ann")
	ann.Contact = true
	return &tg.MessagesChatFull{
		FullChat: &tg.ChatFull{ID: 2, NotifySettings: tg.PeerNotifySettings{}, Participants: &tg.ChatParticipants{ChatID: 2, Participants: []tg.ChatParticipantClass{
			&tg.ChatParticipantCreator{UserID: 9},
			&tg.ChatParticipantAdmin{UserID: 1, Date: 1_700_000_000},
			&tg.ChatParticipant{UserID: 3, Date: 1_700_000_100},
		}}},
		Users: []tg.UserClass{ann, bot, &tg.User{ID: 9, AccessHash: 99, FirstName: "Me", Self: true}},
		Chats: []tg.ChatClass{kerneltest.TestChat(2, "Team")},
	}
}

func TestGetParticipantsBasicGroup(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesGetFullChatRequest{ChatID: 2}).ThenResult(basicGroupFull())
	rsp, err := c.GetParticipants(ParticipantsArguments{Chat: "cht[2]", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ParticipantsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Total != 3 || len(got.Results) != 2 || !got.HasMore || got.Results[0].Role != "creator" || got.Results[1].Role != "admin" {
		t.Fatalf("%+v", got)
	}

	for filter, want := range map[string]string{"bots": "Helper", "contacts": "Ann", "admins": ""} {
		mock.ExpectCall(&tg.MessagesGetFullChatRequest{ChatID: 2}).ThenResult(basicGroupFull())
		rsp, err := c.GetParticipants(ParticipantsArguments{Chat: "cht[2]", Filter: filter})
		if err != nil {
			t.Fatal(err)
		}
		got := kerneltest.Decode[ParticipantsResponse](t, rsp.Content[0].TextContent.Text)
		if want != "" && (got.Total != 1 || got.Results[0].User.Title != want) {
			t.Fatalf("%s: %+v", filter, got)
		}
		if filter == "admins" && got.Total != 2 {
			t.Fatalf("admins: %+v", got)
		}
	}
	if _, err := c.GetBannedUsers(BannedUsersArguments{Chat: "cht[2]"}); err == nil {
		t.Fatal("basic groups have no ban list: must fail without a request")
	}
}

func TestGetParticipantsChannel(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"usr[2:22]"})
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}

	admin := &tg.ChannelParticipantAdmin{UserID: 1, Rank: "mod", Date: 1_700_000_000}
	admin.AdminRights.DeleteMessages = true
	banned := &tg.ChannelParticipantBanned{Peer: &tg.PeerUser{UserID: 4}, Date: 1_700_000_000}
	banned.BannedRights.ViewMessages = true
	mock.ExpectCall(&tg.ChannelsGetParticipantsRequest{Channel: ch, Filter: &tg.ChannelParticipantsSearch{Q: "a"}, Limit: 100}).
		ThenResult(&tg.ChannelsChannelParticipants{
			Count:        10,
			Participants: []tg.ChannelParticipantClass{admin, &tg.ChannelParticipant{UserID: 2}, banned},
			Users:        []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann"), kerneltest.TestUser(2, 22, "Bob", "bob"), kerneltest.TestUser(4, 44, "Spam", "spam")},
		})
	rsp, err := c.GetParticipants(ParticipantsArguments{Chat: "chn[3:33]", Query: "a"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ParticipantsResponse](t, rsp.Content[0].TextContent.Text)
	// The blocked member is hidden.
	if got.Total != 10 || !got.HasMore || len(got.Results) != 2 {
		t.Fatalf("%+v", got)
	}
	if a := got.Results[0]; a.Role != "admin" || a.Rank != "mod" || !a.AdminRights["delete_messages"] || a.AdminRights["ban_users"] {
		t.Fatalf("admin: %+v", a)
	}
	if b := got.Results[1]; b.Role != "banned" || b.BannedRights["view_messages"] != true {
		t.Fatalf("banned: %+v", b)
	}

	mock.ExpectCall(&tg.ChannelsGetParticipantsRequest{Channel: ch, Filter: &tg.ChannelParticipantsKicked{}, Limit: 100}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "CHAT_ADMIN_REQUIRED", Type: "CHAT_ADMIN_REQUIRED"})
	if _, err := c.GetBannedUsers(BannedUsersArguments{Chat: "chn[3:33]"}); err == nil || !strings.Contains(err.Error(), "admin rights") {
		t.Fatalf("want friendly admin error, got %v", err)
	}
	if _, err := c.GetParticipants(ParticipantsArguments{Chat: "chn[3:33]", Filter: "vips"}); err == nil {
		t.Fatal("unknown filter must fail without a request")
	}
}

func TestGetMemberAdminStatus(t *testing.T) {
	c, mock := newMockClient(t)
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}

	mock.ExpectCall(&tg.ChannelsGetParticipantRequest{Channel: ch, Participant: &tg.InputPeerSelf{}}).ThenResult(&tg.ChannelsChannelParticipant{
		Participant: &tg.ChannelParticipantCreator{UserID: 9, Rank: "owner"},
		Users:       []tg.UserClass{&tg.User{ID: 9, Self: true, FirstName: "Me"}},
	})
	rsp, err := c.GetMemberAdminStatus(MemberStatusArguments{Chat: "chn[3:33]", User: "me"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[kernel.Participant](t, rsp.Content[0].TextContent.Text); got.Role != "creator" || got.Rank != "owner" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.ChannelsGetParticipantRequest{Channel: ch, Participant: &tg.InputPeerUser{UserID: 1, AccessHash: 11}}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "USER_NOT_PARTICIPANT", Type: "USER_NOT_PARTICIPANT"})
	rsp, err = c.GetMemberAdminStatus(MemberStatusArguments{Chat: "chn[3:33]", User: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[kernel.Participant](t, rsp.Content[0].TextContent.Text); got.Role != "not-participant" {
		t.Fatalf("%+v", got)
	}

	// Basic group: "me" is found through the self flag.
	mock.ExpectCall(&tg.MessagesGetFullChatRequest{ChatID: 2}).ThenResult(basicGroupFull())
	rsp, err = c.GetMemberAdminStatus(MemberStatusArguments{Chat: "cht[2]", User: "me"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[kernel.Participant](t, rsp.Content[0].TextContent.Text); got.Role != "creator" || got.User.ChatID != 9 {
		t.Fatalf("%+v", got)
	}
}

func TestGetRecentActions(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.GetRecentActions(RecentActionsArguments{Chat: "cht[2]"}); err == nil {
		t.Fatal("basic groups have no admin log: must fail without a request")
	}

	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	mock.ExpectCall(&tg.ChannelsGetAdminLogRequest{Channel: ch, Limit: 2}).ThenResult(&tg.ChannelsAdminLogResults{
		Events: []tg.ChannelAdminLogEvent{
			{ID: 50, Date: 1_700_000_000, UserID: 1, Action: &tg.ChannelAdminLogEventActionChangeTitle{PrevValue: "Old", NewValue: "New"}},
			{ID: 49, Date: 1_699_000_000, UserID: 1, Action: &tg.ChannelAdminLogEventActionDeleteMessage{
				Message: &tg.Message{ID: 7, PeerID: &tg.PeerChannel{ChannelID: 3}, Date: 1_699_000_000, Message: "spam link"}}},
		},
		Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")},
	})
	rsp, err := c.GetRecentActions(RecentActionsArguments{Chat: "chn[3:33]", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[RecentActionsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 2 || got.NextMaxID != 49 {
		t.Fatalf("%+v", got)
	}
	if e := got.Results[0]; e.Action != "change_title" || e.Details["prev_value"] != "Old" || e.Details["new_value"] != "New" || e.Admin.Username != "ann" {
		t.Fatalf("%+v", e)
	}
	msg, _ := got.Results[1].Details["message"].(map[string]any)
	if got.Results[1].Action != "delete_message" || msg["text"] != "spam link" {
		t.Fatalf("%+v", got.Results[1])
	}
}
