package admin

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestListInviteLinks(t *testing.T) {
	c, mock := newMockClient(t)
	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}
	inv := &tg.ChatInviteExported{Link: "https://t.me/+abc", AdminID: 7, Date: 1_700_000_000, Usage: 4, Title: "ads"}
	inv.SetUsageLimit(10)
	inv.SetRequested(2)
	mock.ExpectCall(&tg.MessagesGetExportedChatInvitesRequest{Peer: peer, AdminID: &tg.InputUserSelf{}, Limit: 50}).
		ThenResult(&tg.MessagesExportedChatInvites{Count: 1, Invites: []tg.ExportedChatInviteClass{inv},
			Users: []tg.UserClass{&tg.User{ID: 7, AccessHash: 70, FirstName: "Ann"}}})

	rsp, err := c.ListInviteLinks(ListInviteLinksArguments{Chat: "chn[3:33]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[InviteLinksResponse](t, rsp.Content[0].TextContent.Text)
	if got.Total != 1 || got.Results[0].Joined != 4 || got.Results[0].UsageLimit != 10 || got.Results[0].Pending != 2 || got.Results[0].Creator == nil {
		t.Fatalf("%+v", got)
	}

	if _, err := c.ListInviteLinks(ListInviteLinksArguments{Chat: "me"}); err == nil {
		t.Fatal("Saved Messages has no invite links")
	}
}

func TestRevokePrimaryLink(t *testing.T) {
	c, mock := newMockClient(t)
	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}
	newInv := &tg.ChatInviteExported{Link: "https://t.me/+new", Permanent: true}
	mock.ExpectCall(&tg.MessagesEditExportedChatInviteRequest{Peer: peer, Link: "https://t.me/+old", Revoked: true}).
		ThenResult(&tg.MessagesExportedChatInviteReplaced{
			Invite:    &tg.ChatInviteExported{Link: "https://t.me/+old", Revoked: true},
			NewInvite: newInv,
		})

	rsp, err := c.RevokeInviteLink(InviteLinkActionArguments{Chat: "chn[3:33]", Link: "https://t.me/+old"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[InviteChangeResponse](t, rsp.Content[0].TextContent.Text)
	if !got.Done || got.NewLink == nil || got.NewLink.Link != "https://t.me/+new" || got.Note == "" {
		t.Fatalf("%+v", got)
	}
}

func TestEditInviteLinkValidation(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.EditInviteLink(EditInviteLinkArguments{Chat: "chn[3:33]", Link: "x"}); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatalf("empty edit: %v", err)
	}
	ten, yes := 10, true
	if _, err := c.EditInviteLink(EditInviteLinkArguments{Chat: "chn[3:33]", Link: "x", UsageLimit: &ten, RequestNeeded: &yes}); err == nil || !strings.Contains(err.Error(), "approval") {
		t.Fatalf("limit with approval: %v", err)
	}
	limit := 0
	req := &tg.MessagesEditExportedChatInviteRequest{Peer: &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}, Link: "https://t.me/+abc"}
	req.SetExpireDate(0)
	req.SetUsageLimit(0)
	mock.ExpectCall(req).ThenResult(&tg.MessagesExportedChatInvite{Invite: &tg.ChatInviteExported{Link: "https://t.me/+abc"}})
	if _, err := c.EditInviteLink(EditInviteLinkArguments{Chat: "chn[3:33]", Link: "https://t.me/+abc", ExpireIn: "never", UsageLimit: &limit}); err != nil {
		t.Fatal(err)
	}
}

func TestJoinRequests(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}

	list := &tg.MessagesGetChatInviteImportersRequest{Peer: peer, Requested: true, OffsetUser: &tg.InputUserEmpty{}, Limit: 50}
	mock.ExpectCall(list).ThenResult(&tg.MessagesChatInviteImporters{Count: 1,
		Importers: []tg.ChatInviteImporter{{Requested: true, UserID: 7, Date: 1_700_000_000, About: "hi, I'm from the ad"}},
		Users:     []tg.UserClass{&tg.User{ID: 7, AccessHash: 70, FirstName: "Anna"}}})
	rsp, err := c.ListJoinRequests(InviteMembersArguments{Chat: "chn[3:33]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[InviteMembersResponse](t, rsp.Content[0].TextContent.Text)
	if got.Total != 1 || got.Results[0].User.ChatID != 7 || got.Note == "" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.MessagesHideChatJoinRequestRequest{Peer: peer, UserID: &tg.InputUser{UserID: 7, AccessHash: 70}, Approved: true}).ThenResult(&tg.Updates{})
	if _, err := c.ApproveJoinRequest(JoinRequestArguments{Chat: "chn[3:33]", User: "usr[7:70]"}); err != nil {
		t.Fatal(err)
	}

	all := &tg.MessagesHideAllChatJoinRequestsRequest{Peer: peer}
	all.SetLink("https://t.me/+abc")
	mock.ExpectCall(all).ThenResult(&tg.Updates{})
	if _, err := c.DeclineJoinRequest(JoinRequestArguments{Chat: "chn[3:33]", All: true, Link: "https://t.me/+abc"}); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []JoinRequestArguments{
		{Chat: "chn[3:33]"},
		{Chat: "chn[3:33]", User: "anna_k", All: true},
		{Chat: "chn[3:33]", User: "anna_k", Link: "x"},
	} {
		if _, err := c.ApproveJoinRequest(bad); err == nil {
			t.Errorf("%+v: want error", bad)
		}
	}

	if _, err := c.GetInviteLinkMembers(InviteMembersArguments{Chat: "chn[3:33]"}); err == nil {
		t.Fatal("members of a link need the link")
	}
}
