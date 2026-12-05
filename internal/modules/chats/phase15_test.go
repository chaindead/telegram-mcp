package chats

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestGetFolderLimits(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 9, Self: true}}})
	mock.ExpectCall(&tg.HelpGetAppConfigRequest{}).ThenResult(&tg.HelpAppConfig{Config: &tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "dialog_filters_limit_default", Value: &tg.JSONNumber{Value: 10}},
		{Key: "dialog_filters_limit_premium", Value: &tg.JSONNumber{Value: 30}},
		{Key: "dialog_filters_chats_limit_default", Value: &tg.JSONNumber{Value: 100}},
	}}})
	rsp, err := c.GetFolderLimits(kernel.EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[FolderLimitsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Premium == nil || *got.Premium || got.Folders == nil || *got.Folders != 10 || *got.ChatsPerFolder != 100 || got.PinnedPerFolder != nil {
		t.Fatalf("%+v", got)
	}
}

func TestGetFolderSnapshot(t *testing.T) {
	c, mock := newMockClient(t)
	f := &tg.DialogFilter{ID: 4, Title: tg.TextWithEntities{Text: "Work"}, Groups: true,
		IncludePeers: []tg.InputPeerClass{&tg.InputPeerSelf{}, &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}},
		PinnedPeers:  []tg.InputPeerClass{}, ExcludePeers: []tg.InputPeerClass{&tg.InputPeerChat{ChatID: 2}}}
	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(&tg.MessagesDialogFilters{Filters: []tg.DialogFilterClass{&tg.DialogFilterDefault{}, f}})
	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 9, Self: true}}})

	rsp, err := c.GetFolderSnapshot(kernel.EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[FolderSnapshotResponse](t, rsp.Content[0].TextContent.Text)
	d := got.Folders[1].Definition
	if len(got.Folders) != 2 || got.FolderOrder[1] != 4 || d.Title != "Work" || !d.Groups ||
		d.IncludeChatIDs[0] != 9 || d.IncludeChatIDs[1] != -1000000000003 || d.ExcludeChatIDs[0] != -2 {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(rsp.Content[0].TextContent.Text, "33") {
		t.Fatal("access hashes must not be in the snapshot")
	}

	c.SetChatAccess(nil, []string{"cht[2]"})
	if _, err := c.GetFolderSnapshot(kernel.EmptyArguments{}); err == nil {
		t.Fatal("snapshot must be refused with chat lists set")
	}
}

func TestGetChatlistInvite(t *testing.T) {
	for in, want := range map[string]string{"https://t.me/addlist/AbC-9_x": "AbC-9_x", "tg://addlist?slug=Q1": "Q1", "AbC": "AbC", "bad slug!": ""} {
		if got := chatlistSlug(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"cht[2]"})
	mock.ExpectCall(&tg.ChatlistsCheckChatlistInviteRequest{Slug: "AbC"}).ThenResult(&tg.ChatlistsChatlistInviteAlready{
		FilterID:     6,
		AlreadyPeers: []tg.PeerClass{&tg.PeerChannel{ChannelID: 3}},
		MissingPeers: []tg.PeerClass{&tg.PeerChat{ChatID: 2}},
		Chats:        []tg.ChatClass{kerneltest.TestChannel(3, 33, "News", "news", false), kerneltest.TestChat(2, "Team")},
	})
	rsp, err := c.GetChatlistInvite(ChatlistInviteArguments{Link: "AbC"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ChatlistInviteResponse](t, rsp.Content[0].TextContent.Text)
	if !got.AlreadyAdded || got.FolderID != 6 || len(got.AlreadyJoined) != 1 || len(got.NotJoinedYet) != 0 || got.Hidden != 1 {
		t.Fatalf("%+v", got)
	}
}
