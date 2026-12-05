package admin

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func TestEditChatSettings(t *testing.T) {
	c, mock := newMockClient(t)
	peer := &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	yes, no := true, false

	mock.ExpectCall(&tg.MessagesToggleNoForwardsRequest{Peer: peer, Enabled: true}).ThenResult(&tg.Updates{})
	// history_for_new_members=false hides the history.
	mock.ExpectCall(&tg.ChannelsTogglePreHistoryHiddenRequest{Channel: ch, Enabled: true}).ThenRPCErr(&tgerr.Error{Code: 400, Type: "CHAT_NOT_MODIFIED"})
	mock.ExpectCall(&tg.ChannelsToggleAntiSpamRequest{Channel: ch, Enabled: true}).ThenRPCErr(&tgerr.Error{Code: 400, Type: "CHAT_NOT_ENOUGH_RIGHTS"})
	mock.ExpectCall(&tg.MessagesSetHistoryTTLRequest{Peer: peer, Period: 7 * 86400}).ThenResult(&tg.Updates{})
	mock.ExpectCall(&tg.MessagesSetChatAvailableReactionsRequest{Peer: peer, AvailableReactions: &tg.ChatReactionsSome{
		Reactions: []tg.ReactionClass{&tg.ReactionEmoji{Emoticon: "👍"}, &tg.ReactionEmoji{Emoticon: "🔥"}}}}).ThenResult(&tg.Updates{})

	rsp, err := c.EditChatSettings(ChatSettingsArguments{
		Chat: "chn[3:33]", ProtectedContent: &yes, HistoryForNewMembers: &no, AntiSpam: &yes,
		AutoDelete: "7d", Reactions: []string{"👍", "🔥"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ChatSettingsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 5 {
		t.Fatalf("%+v", got)
	}
	byName := map[string]SettingResult{}
	for _, r := range got.Results {
		byName[r.Setting] = r
	}
	if !byName["protected_content"].Done || byName["history_for_new_members"].Note == "" || byName["anti_spam"].Error == "" || !byName["reactions"].Done {
		t.Fatalf("%+v", got.Results)
	}

	// Supergroup-only settings on a basic group fail per setting, not as a whole.
	rsp, err = c.EditChatSettings(ChatSettingsArguments{Chat: "cht[2]", JoinRequests: &yes})
	if err != nil {
		t.Fatal(err)
	}
	got = kerneltest.Decode[ChatSettingsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Results[0].Done || !strings.Contains(got.Results[0].Error, "supergroups") {
		t.Fatalf("%+v", got.Results)
	}
}

func TestChatSettingsValidation(t *testing.T) {
	for _, s := range []string{"12h", "2y", "x", "0d"} {
		if _, err := autoDeleteSeconds(s); err == nil {
			t.Errorf("auto_delete %q must fail", s)
		}
	}
	if n, _ := autoDeleteSeconds("1m"); n != 31*86400 {
		t.Fatal("1m is a month")
	}
	if n, err := autoDeleteSeconds("off"); err != nil || n != 0 {
		t.Fatal("off")
	}
	if _, err := chatReactions([]string{"all", "👍"}, false); err == nil {
		t.Fatal("all mixed with emoji")
	}
	if r, _ := chatReactions([]string{"ALL"}, true); !r.(*tg.ChatReactionsAll).AllowCustom {
		t.Fatal("all with custom")
	}
	c, _ := newMockClient(t)
	if _, err := c.EditChatSettings(ChatSettingsArguments{Chat: "chn[3:33]"}); err == nil {
		t.Fatal("no settings")
	}
}

func TestSetChatUsernameAndDiscussion(t *testing.T) {
	c, mock := newMockClient(t)
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}
	mock.ExpectCall(&tg.ChannelsCheckUsernameRequest{Channel: ch, Username: "boostin_news"}).ThenTrue()
	mock.ExpectCall(&tg.ChannelsUpdateUsernameRequest{Channel: ch, Username: "boostin_news"}).ThenTrue()
	if _, err := c.SetChatUsername(ChatUsernameArguments{Chat: "chn[3:33]", Username: "@boostin_news"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.ChannelsCheckUsernameRequest{Channel: ch, Username: "taken"}).ThenFalse()
	if _, err := c.SetChatUsername(ChatUsernameArguments{Chat: "chn[3:33]", Username: "taken"}); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Fatalf("taken: %v", err)
	}

	mock.ExpectCall(&tg.ChannelsSetDiscussionGroupRequest{Broadcast: ch, Group: &tg.InputChannel{ChannelID: 4, AccessHash: 44}}).ThenTrue()
	if _, err := c.SetDiscussionGroup(DiscussionGroupArguments{Channel: "chn[3:33]", Group: "chn[4:44]"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.ChannelsSetDiscussionGroupRequest{Broadcast: ch, Group: &tg.InputChannelEmpty{}}).ThenTrue()
	if _, err := c.SetDiscussionGroup(DiscussionGroupArguments{Channel: "chn[3:33]"}); err != nil {
		t.Fatal(err)
	}
}
