package admin

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
)

func TestSetBoolFields(t *testing.T) {
	var r tg.ChatAdminRights
	if err := setBoolFields(&r, defaultAdminRights); err != nil {
		t.Fatal(err)
	}
	if !r.BanUsers || !r.ManageTopics || r.AddAdmins || r.PostMessages {
		t.Fatalf("default rights: %+v", r)
	}
	var b tg.ChatBannedRights
	if err := setBoolFields(&b, []string{"send_media", "Send_Polls"}); err != nil || !b.SendMedia || !b.SendPolls {
		t.Fatalf("%+v %v", b, err)
	}
	if err := setBoolFields(&b, []string{"fly"}); err == nil || !strings.Contains(err.Error(), "send_media") {
		t.Fatalf("unknown right must list the known ones: %v", err)
	}
}

func TestPromoteAndDemote(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	user := &tg.InputUser{UserID: 7, AccessHash: 70}

	var rights tg.ChatAdminRights
	_ = setBoolFields(&rights, defaultAdminRights)
	mock.ExpectCall(&tg.ChannelsEditAdminRequest{Channel: ch, UserID: user, AdminRights: rights, Rank: "mod"}).ThenResult(&tg.Updates{})
	if _, err := c.PromoteAdmin(PromoteArguments{Chat: "chn[3:33]", User: "@anna_k", Title: "mod"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.ChannelsEditAdminRequest{Channel: ch, UserID: user}).ThenResult(&tg.Updates{})
	if _, err := c.DemoteAdmin(MemberArguments{Chat: "chn[3:33]", User: "@anna_k"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.MessagesEditChatAdminRequest{ChatID: 2, UserID: user, IsAdmin: true}).ThenTrue()
	if _, err := c.PromoteAdmin(PromoteArguments{Chat: "cht[2]", User: "@anna_k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EditAdminRights(PromoteArguments{Chat: "chn[3:33]", User: "@anna_k"}); err == nil {
		t.Fatal("edit without rights must fail")
	}
	if _, err := c.PromoteAdmin(PromoteArguments{Chat: "chn[3:33]", User: "me"}); err == nil {
		t.Fatal("promoting yourself must fail")
	}
}

func TestBanAndRemove(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	up := &tg.InputPeerUser{UserID: 7, AccessHash: 70}

	mock.ExpectCall(&tg.ChannelsEditBannedRequest{Channel: ch, Participant: up, BannedRights: tg.ChatBannedRights{ViewMessages: true}}).ThenResult(&tg.Updates{})
	if _, err := c.BanUser(BanArguments{Chat: "chn[3:33]", User: "anna_k"}); err != nil {
		t.Fatal(err)
	}
	// Remove from a supergroup = ban then unban.
	mock.ExpectCall(&tg.ChannelsEditBannedRequest{Channel: ch, Participant: up, BannedRights: tg.ChatBannedRights{ViewMessages: true}}).ThenResult(&tg.Updates{})
	mock.ExpectCall(&tg.ChannelsEditBannedRequest{Channel: ch, Participant: up, BannedRights: tg.ChatBannedRights{}}).ThenResult(&tg.Updates{})
	if _, err := c.RemoveUser(MemberArguments{Chat: "chn[3:33]", User: "anna_k"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.MessagesDeleteChatUserRequest{ChatID: 2, UserID: &tg.InputUser{UserID: 7, AccessHash: 70}}).ThenResult(&tg.Updates{})
	if _, err := c.RemoveUser(MemberArguments{Chat: "cht[2]", User: "anna_k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.BanUser(BanArguments{Chat: "cht[2]", User: "anna_k"}); err == nil || !strings.Contains(err.Error(), "basic groups") {
		t.Fatalf("basic group ban: %v", err)
	}
	if _, err := c.BanUser(BanArguments{Chat: "chn[3:33]", User: "anna_k", For: "soon"}); err == nil {
		t.Fatal("bad duration must fail")
	}
}

func TestPermissionsAndSlowMode(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.SetDefaultChatPermissions(DefaultPermissionsArguments{Chat: "cht[2]", Deny: []string{"view_messages"}}); err == nil {
		t.Fatal("view_messages must not be deniable")
	}
	mock.ExpectCall(&tg.MessagesEditChatDefaultBannedRightsRequest{Peer: &tg.InputPeerChat{ChatID: 2}, BannedRights: tg.ChatBannedRights{SendPolls: true}}).ThenResult(&tg.Updates{})
	if _, err := c.SetDefaultChatPermissions(DefaultPermissionsArguments{Chat: "cht[2]", Deny: []string{"send_polls"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ToggleSlowMode(SlowModeArguments{Chat: "chn[3:33]", Seconds: 5}); err == nil {
		t.Fatal("5 seconds is not a slow mode value")
	}
	mock.ExpectCall(&tg.ChannelsToggleSlowModeRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, Seconds: 30}).ThenResult(&tg.Updates{})
	if _, err := c.ToggleSlowMode(SlowModeArguments{Chat: "chn[3:33]", Seconds: 30}); err != nil {
		t.Fatal(err)
	}
}

func TestInviteLimits(t *testing.T) {
	c, _ := newMockClient(t)
	if _, err := c.InviteToGroup(InviteArguments{Chat: "cht[2]", Users: make([]string, 21)}); err == nil {
		t.Fatal("more than 20 users must fail")
	}
	if _, err := c.InviteToGroup(InviteArguments{Chat: "cht[2]", Users: []string{"me"}}); err == nil {
		t.Fatal("inviting yourself must fail")
	}
}
