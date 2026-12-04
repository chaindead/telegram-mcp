package chats

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func TestInviteHash(t *testing.T) {
	good := map[string]string{
		"https://t.me/+AbCdEf123_-x":         "AbCdEf123_-x",
		"t.me/joinchat/AbCdEf12345":          "AbCdEf12345",
		"+AbCdEf12345":                       "AbCdEf12345",
		"https://telegram.me/+AbCdEf12345/ ": "AbCdEf12345",
	}
	for in, want := range good {
		if got, err := inviteHash(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"t.me/durov", "@durov", "AbCdEf12345", "t.me/+ab", "t.me/addlist/AbCdEf12345"} {
		if _, err := inviteHash(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestJoinByLink(t *testing.T) {
	c, mock := newMockClient(t)
	// Already a member: no join request.
	mock.ExpectCall(&tg.MessagesCheckChatInviteRequest{Hash: "AbCdEf12345"}).
		ThenResult(&tg.ChatInviteAlready{Chat: &tg.Channel{ID: 3, AccessHash: 33, Title: "Club", Megagroup: true, Photo: &tg.ChatPhotoEmpty{}}})
	rsp, err := c.JoinChatByLink(JoinByLinkArguments{InviteLinkArguments: InviteLinkArguments{Link: "t.me/+AbCdEf12345"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[JoinResponse](t, rsp.Content[0].TextContent.Text); got.Joined || !got.Chat.AlreadyIn || got.Chat.Title != "Club" {
		t.Fatalf("%+v", got)
	}

	// Approval needed: reported as a request, not an error.
	mock.ExpectCall(&tg.MessagesCheckChatInviteRequest{Hash: "AbCdEf12345"}).
		ThenResult(&tg.ChatInvite{Title: "Club", Megagroup: true, Channel: true, RequestNeeded: true, ParticipantsCount: 5, Photo: &tg.PhotoEmpty{}})
	mock.ExpectCall(&tg.MessagesImportChatInviteRequest{Hash: "AbCdEf12345"}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "INVITE_REQUEST_SENT", Type: "INVITE_REQUEST_SENT"})
	rsp, err = c.JoinChatByLink(JoinByLinkArguments{InviteLinkArguments: InviteLinkArguments{Link: "t.me/+AbCdEf12345"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[JoinResponse](t, rsp.Content[0].TextContent.Text); !got.Requested || got.Chat.Members != 5 || got.Chat.Type != "supergroup" {
		t.Fatalf("%+v", got)
	}
}

func TestExportInviteValidates(t *testing.T) {
	c, mock := newMockClient(t)
	for _, a := range []ExportInviteArguments{
		{Chat: "cht[2]", ExpireIn: "forever"},
		{Chat: "cht[2]", UsageLimit: -1},
		{Chat: "cht[2]", RequestNeeded: true, UsageLimit: 3},
	} {
		if _, err := c.ExportChatInvite(a); err == nil {
			t.Errorf("%+v must fail", a)
		}
	}
	req := &tg.MessagesExportChatInviteRequest{Peer: &tg.InputPeerChat{ChatID: 2}}
	req.SetUsageLimit(1)
	mock.ExpectCall(req).ThenResult(&tg.ChatInviteExported{Link: "https://t.me/+AbCdEf12345", UsageLimit: 1})
	rsp, err := c.ExportChatInvite(ExportInviteArguments{Chat: "cht[2]", UsageLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[InviteLinkResponse](t, rsp.Content[0].TextContent.Text); !strings.HasSuffix(got.Link, "AbCdEf12345") || got.UsageLimit != 1 {
		t.Fatalf("%+v", got)
	}
}
