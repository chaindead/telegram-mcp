package account

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func fullUserResult(u *tg.User, f tg.UserFull) *tg.UsersUserFull {
	f.ID = u.ID
	f.Settings = tg.PeerSettings{}
	f.NotifySettings = tg.PeerNotifySettings{}
	return &tg.UsersUserFull{FullUser: f, Users: []tg.UserClass{u}}
}

func TestGetFullUserAndStatus(t *testing.T) {
	c, mock := newMockClient(t)
	ann := kerneltest.TestUser(1, 11, "Ann", "ann")
	ann.Contact, ann.Premium = true, true
	ann.Status = &tg.UserStatusOffline{WasOnline: 1_700_000_000}
	f := tg.UserFull{About: "Designer", CommonChatsCount: 4}
	f.SetBirthday(tg.Birthday{Day: 9, Month: 3})
	f.SetPersonalChannelID(7)
	mock.ExpectCall(&tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: 1, AccessHash: 11}}).ThenResult(fullUserResult(ann, f))

	rsp, err := c.GetFullUser(kernel.UserArguments{User: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[FullUserResponse](t, rsp.Content[0].TextContent.Text)
	if got.Bio != "Designer" || got.Birthday != "--03-09" || got.Status != "offline" || got.LastSeen == "" ||
		got.PersonalChannel == nil || got.PersonalChannel.ChatID != -1000000000007 || got.CommonChatsCount != 4 ||
		strings.Join(got.Flags, ",") != "contact,premium" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUser{UserID: 1, AccessHash: 11}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 1, AccessHash: 11, FirstName: "Ann", Status: &tg.UserStatusRecently{}}}})
	rsp, err = c.GetUserStatus(kernel.UserArguments{User: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[UserStatusResponse](t, rsp.Content[0].TextContent.Text); got.Status != "recently" {
		t.Fatalf("%+v", got)
	}
}

func TestGetBotInfo(t *testing.T) {
	c, mock := newMockClient(t)
	ann := kerneltest.TestUser(1, 11, "Ann", "ann")
	mock.ExpectCall(&tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: 1, AccessHash: 11}}).ThenResult(fullUserResult(ann, tg.UserFull{}))
	if _, err := c.GetBotInfo(BotInfoArguments{Bot: "usr[1:11]"}); err == nil || !strings.Contains(err.Error(), "not a bot") {
		t.Fatalf("want not-a-bot error, got %v", err)
	}

	bot := kerneltest.TestUser(2, 22, "Helper", "helperbot")
	bot.Bot = true
	f := tg.UserFull{About: "I help"}
	f.SetBotInfo(tg.BotInfo{Description: "Does things", Commands: []tg.BotCommand{{Command: "start", Description: "Start"}}})
	mock.ExpectCall(&tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: 2, AccessHash: 22}}).ThenResult(fullUserResult(bot, f))
	rsp, err := c.GetBotInfo(BotInfoArguments{Bot: "usr[2:22]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[BotInfoResponse](t, rsp.Content[0].TextContent.Text); got.Description != "Does things" || len(got.Commands) != 1 || got.About != "I help" {
		t.Fatalf("%+v", got)
	}
}

func TestGetPrivacySettings(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.GetPrivacySettings(PrivacyArguments{Keys: []string{"shoe_size"}}); err == nil {
		t.Fatal("unknown key must fail without a request")
	}
	mock.ExpectCall(&tg.AccountGetPrivacyRequest{Key: &tg.InputPrivacyKeyStatusTimestamp{}}).ThenResult(&tg.AccountPrivacyRules{
		Rules: []tg.PrivacyRuleClass{&tg.PrivacyValueAllowContacts{}, &tg.PrivacyValueDisallowUsers{Users: []int64{1}}, &tg.PrivacyValueAllowPremium{}, &tg.PrivacyValueDisallowAll{}},
		Users: []tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")},
	})
	rsp, err := c.GetPrivacySettings(PrivacyArguments{Keys: []string{"last_seen"}})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[PrivacyResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 1 || got.Results[0].Default != "contacts" || got.Results[0].DisallowUsers[0].Username != "ann" || got.Results[0].Allow[0] != "premium" {
		t.Fatalf("%+v", got)
	}
}
