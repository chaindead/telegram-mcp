package admin

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestRestrictUser(t *testing.T) {
	c, mock := newMockClient(t)
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	up := &tg.InputPeerUser{UserID: 7, AccessHash: 70}

	mock.ExpectCall(&tg.ChannelsEditBannedRequest{Channel: ch, Participant: up, BannedRights: tg.ChatBannedRights{SendMedia: true, EmbedLinks: true}}).ThenResult(&tg.Updates{})
	rsp, err := c.RestrictUser(RestrictArguments{Chat: "chn[3:33]", User: "usr[7:70]", Deny: []string{"send_media", "embed_links"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[MemberResponse](t, rsp.Content[0].TextContent.Text); !got.Done || !strings.Contains(got.Note, "until lifted") {
		t.Fatalf("%+v", got)
	}

	// Empty deny lifts the restrictions.
	mock.ExpectCall(&tg.ChannelsEditBannedRequest{Channel: ch, Participant: up, BannedRights: tg.ChatBannedRights{}}).ThenResult(&tg.Updates{})
	if _, err := c.RestrictUser(RestrictArguments{Chat: "chn[3:33]", User: "usr[7:70]"}); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []RestrictArguments{
		{Chat: "chn[3:33]", User: "usr[7:70]", Deny: []string{"view_messages"}},
		{Chat: "chn[3:33]", User: "usr[7:70]", Deny: []string{"fly"}},
		{Chat: "chn[3:33]", User: "usr[7:70]", For: "1h"},
	} {
		if _, err := c.RestrictUser(bad); err == nil {
			t.Errorf("%+v: want error", bad)
		}
	}
}

func TestDeleteMemberMessages(t *testing.T) {
	c, mock := newMockClient(t)
	req := &tg.ChannelsDeleteParticipantHistoryRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, Participant: &tg.InputPeerUser{UserID: 7, AccessHash: 70}}
	mock.ExpectCall(req).ThenResult(&tg.MessagesAffectedHistory{Pts: 1, PtsCount: 100, Offset: 5})
	mock.ExpectCall(req).ThenResult(&tg.MessagesAffectedHistory{Pts: 2, PtsCount: 3, Offset: 0})
	if _, err := c.DeleteMemberMessages(DeleteMemberMessagesArguments{Chat: "chn[3:33]", User: "usr[7:70]"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteMemberMessages(DeleteMemberMessagesArguments{Chat: "cht[2]", User: "usr[7:70]"}); err == nil {
		t.Fatal("basic group must be refused")
	}
}
