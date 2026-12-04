package admin

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func newChannel(id int64, title string) *tg.Channel {
	return &tg.Channel{ID: id, AccessHash: id * 10, Title: title, Megagroup: true, Photo: &tg.ChatPhotoEmpty{}}
}

func TestCreateGroupValidates(t *testing.T) {
	c, _ := newMockClient(t)
	bad := []CreateGroupArguments{
		{Title: ""},
		{Title: "x", BasicGroup: true},
		{Title: "x", BasicGroup: true, Users: []string{"a"}, Forum: true},
		{Title: "x", About: strings.Repeat("a", 256)},
		{Title: "x", Users: make([]string, 51)},
	}
	for i, a := range bad {
		if _, err := c.CreateGroup(a); err == nil {
			t.Errorf("case %d must fail before any request", i)
		}
	}
}

func TestCreateSupergroup(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.ChannelsCreateChannelRequest{Megagroup: true, Forum: true, Title: "Team", About: "notes"}).
		ThenResult(&tg.Updates{Chats: []tg.ChatClass{newChannel(9, "Team")}})
	rsp, err := c.CreateGroup(CreateGroupArguments{Title: " Team ", About: "notes", Forum: true})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ChatChangeResponse](t, rsp.Content[0].TextContent.Text)
	if !got.Done || got.Chat.ChatID != kernel.MarkedID(kernel.PeerKindChannel, 9) || got.Chat.Title != "Team" {
		t.Fatalf("%+v", got)
	}
	// The new group is cached, so its marked id works right away.
	if _, ok := c.Peers.Get(kernel.PeerKindChannel, 9); !ok {
		t.Fatal("new group must be cached")
	}
}

func TestLeaveChat(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesDeleteChatUserRequest{ChatID: 2, UserID: &tg.InputUserSelf{}}).ThenResult(&tg.Updates{})
	if _, err := c.LeaveChat(LeaveChatArguments{ChatArguments: kernel.ChatArguments{Chat: "cht[2]"}}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.ChannelsLeaveChannelRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}}).ThenResult(&tg.Updates{})
	if _, err := c.LeaveChat(LeaveChatArguments{ChatArguments: kernel.ChatArguments{Chat: "chn[3:33]"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LeaveChat(LeaveChatArguments{ChatArguments: kernel.ChatArguments{Chat: "me"}}); err == nil {
		t.Fatal("Saved Messages cannot be left")
	}
}

func TestUpgradeGroup(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesMigrateChatRequest{ChatID: 2}).ThenResult(&tg.Updates{Chats: []tg.ChatClass{
		&tg.Chat{ID: 2, Title: "Old", Photo: &tg.ChatPhotoEmpty{}}, newChannel(9, "Old")}})
	rsp, err := c.UpgradeGroup(LeaveChatArguments{ChatArguments: kernel.ChatArguments{Chat: "cht[2]"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ChatChangeResponse](t, rsp.Content[0].TextContent.Text); got.Chat.ChatID != kernel.MarkedID(kernel.PeerKindChannel, 9) {
		t.Fatalf("%+v", got)
	}
	if _, err := c.UpgradeGroup(LeaveChatArguments{ChatArguments: kernel.ChatArguments{Chat: "chn[3:33]"}}); err == nil {
		t.Fatal("a supergroup cannot be upgraded")
	}
}

func TestEditTitleNotModified(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.ChannelsEditTitleRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, Title: "Same"}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "CHAT_NOT_MODIFIED", Type: "CHAT_NOT_MODIFIED"})
	rsp, err := c.EditChatTitle(EditTitleArguments{Chat: "chn[3:33]", Title: "Same"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ChatChangeResponse](t, rsp.Content[0].TextContent.Text); !got.Done || got.Note == "" || got.Chat.ChatID != kernel.MarkedID(kernel.PeerKindChannel, 3) {
		t.Fatalf("%+v", got)
	}
}

func TestChatPhotoAndTopicChecks(t *testing.T) {
	c, dir := uploadClient(t)
	kerneltest.WriteFile(t, filepath.Join(dir, "a.gif"), 10)
	if _, err := c.EditChatPhoto(EditChatPhotoArguments{Chat: "cht[2]", File: "a.gif"}); err == nil {
		t.Fatal("gif chat photo must fail")
	}
	if _, err := c.DeleteForumTopic(DeleteTopicArguments{TopicArguments: kernel.TopicArguments{Chat: "chn[3:33]", TopicID: 1}}); err == nil {
		t.Fatal("General topic must not be deleted")
	}
}

func TestCreateInternalErrorWarnsAboutDuplicates(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.ChannelsCreateChannelRequest{Broadcast: true, Title: "News"}).
		ThenRPCErr(&tgerr.Error{Code: 500, Message: "RPC_CALL_FAIL", Type: "RPC_CALL_FAIL"})
	if _, err := c.CreateChannel(CreateChannelArguments{Title: "News"}); err == nil || !strings.Contains(err.Error(), "check tg_list_chats") {
		t.Fatalf("got %v", err)
	}
}
