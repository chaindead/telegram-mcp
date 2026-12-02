package tg

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

// fillGraphs sets every nil graph field so the mock result can be encoded.
func fillGraphs(v any) {
	rv := reflect.ValueOf(v).Elem()
	for i := 0; i < rv.NumField(); i++ {
		f := rv.Field(i)
		if f.Type() == reflect.TypeOf((*tg.StatsGraphClass)(nil)).Elem() && f.IsNil() {
			f.Set(reflect.ValueOf(tg.StatsGraphClass(&tg.StatsGraphError{Error: "not enough data"})))
		}
	}
}

func TestDecodeGraph(t *testing.T) {
	g := decodeGraph(`{"columns":[["x",1700000000000,1700086400000],["y0",5,7.5],["y1",1,null]],"types":{"x":"x","y0":"line","y1":"line"},"names":{"y0":"Joined","y1":"Left"}}`)
	if g.Type != "line" || len(g.X) != 2 || g.X[0] != "2023-11-14" || len(g.Series) != 2 || g.Series[0].Name != "Joined" {
		t.Fatalf("%+v", g)
	}
	if g.Series[0].Values[0] != int64(5) || g.Series[0].Values[1] != 7.5 || g.Series[1].Values[1] != nil {
		t.Fatalf("values: %+v", g.Series)
	}
	if decodeGraph("not json").Error == "" {
		t.Fatal("bad data must give an error")
	}
}

func channelFull(canView bool) *tg.MessagesChatFull {
	full := &tg.ChannelFull{ID: 3, ChatPhoto: &tg.PhotoEmpty{}, NotifySettings: tg.PeerNotifySettings{}, CanViewStats: canView}
	return &tg.MessagesChatFull{FullChat: full, Chats: []tg.ChatClass{testChannel(3, 33, "News", "news", false)}}
}

func TestGetChannelStats(t *testing.T) {
	c, mock := newMockClient(t)
	ch := &tg.InputChannel{ChannelID: 3, AccessHash: 33}

	// Without access no stats request is made.
	mock.ExpectCall(&tg.ChannelsGetFullChannelRequest{Channel: ch}).ThenResult(channelFull(false))
	if _, err := c.GetChannelStats(ChannelStatsArguments{Chat: "chn[3:33]"}); err == nil || !strings.Contains(err.Error(), "admin access") {
		t.Fatalf("want access refusal, got %v", err)
	}

	stats := &tg.StatsBroadcastStats{
		Period:               tg.StatsDateRangeDays{MinDate: 1_700_000_000, MaxDate: 1_702_000_000},
		Followers:            tg.StatsAbsValueAndPrev{Current: 1200, Previous: 1000},
		EnabledNotifications: tg.StatsPercentValue{Part: 300, Total: 1200},
		GrowthGraph:          &tg.StatsGraphAsync{Token: "tok"},
		RecentPostsInteractions: []tg.PostInteractionCountersClass{
			&tg.PostInteractionCountersMessage{MsgID: 9, Views: 500, Forwards: 3, Reactions: 12},
		},
	}
	fillGraphs(stats)
	mock.ExpectCall(&tg.ChannelsGetFullChannelRequest{Channel: ch}).ThenResult(channelFull(true))
	mock.ExpectCall(&tg.StatsGetBroadcastStatsRequest{Channel: ch}).ThenResult(stats)
	mock.ExpectCall(&tg.StatsLoadAsyncGraphRequest{Token: "tok"}).ThenResult(&tg.StatsGraph{
		JSON: tg.DataJSON{Data: `{"columns":[["x",1700000000000],["y0",3]],"types":{"x":"x","y0":"line"},"names":{"y0":"Total"}}`},
	})

	rsp, err := c.GetChannelStats(ChannelStatsArguments{Chat: "chn[3:33]", Graphs: []string{"growth", "followers_graph"}})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[ChannelStatsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Values["followers"]["current"] != 1200 || got.Notifications["percent"] != 25 || len(got.RecentPosts) != 1 {
		t.Fatalf("%+v", got)
	}
	if g := got.Graphs["growth"]; len(g.Series) != 1 || g.Series[0].Name != "Total" {
		t.Fatalf("async graph: %+v", g)
	}
	if got.Graphs["followers"].Error == "" || len(got.AvailableGraphs) < 10 {
		t.Fatalf("graph error or names: %+v", got)
	}

	mock.ExpectCall(&tg.ChannelsGetFullChannelRequest{Channel: ch}).ThenResult(channelFull(true))
	mock.ExpectCall(&tg.StatsGetBroadcastStatsRequest{Channel: ch}).ThenResult(stats)
	if _, err := c.GetChannelStats(ChannelStatsArguments{Chat: "chn[3:33]", Graphs: []string{"weekdays"}}); err == nil || !strings.Contains(err.Error(), "available") {
		t.Fatalf("unknown graph must list the available ones, got %v", err)
	}
	if _, err := c.GetMessageStats(MessageStatsArguments{Chat: "chn[3:33]"}); err == nil {
		t.Fatal("missing message_id must fail without a request")
	}
}

func fullUserResult(u *tg.User, f tg.UserFull) *tg.UsersUserFull {
	f.ID = u.ID
	f.Settings = tg.PeerSettings{}
	f.NotifySettings = tg.PeerNotifySettings{}
	return &tg.UsersUserFull{FullUser: f, Users: []tg.UserClass{u}}
}

func TestGetFullUserAndStatus(t *testing.T) {
	c, mock := newMockClient(t)
	ann := testUser(1, 11, "Ann", "ann")
	ann.Contact, ann.Premium = true, true
	ann.Status = &tg.UserStatusOffline{WasOnline: 1_700_000_000}
	f := tg.UserFull{About: "Designer", CommonChatsCount: 4}
	f.SetBirthday(tg.Birthday{Day: 9, Month: 3})
	f.SetPersonalChannelID(7)
	mock.ExpectCall(&tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: 1, AccessHash: 11}}).ThenResult(fullUserResult(ann, f))

	rsp, err := c.GetFullUser(UserArguments{User: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[FullUserResponse](t, rsp.Content[0].TextContent.Text)
	if got.Bio != "Designer" || got.Birthday != "--03-09" || got.Status != "offline" || got.LastSeen == "" ||
		got.PersonalChannel == nil || got.PersonalChannel.ChatID != -1000000000007 || got.CommonChatsCount != 4 ||
		strings.Join(got.Flags, ",") != "contact,premium" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUser{UserID: 1, AccessHash: 11}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 1, AccessHash: 11, FirstName: "Ann", Status: &tg.UserStatusRecently{}}}})
	rsp, err = c.GetUserStatus(UserArguments{User: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[UserStatusResponse](t, rsp.Content[0].TextContent.Text); got.Status != "recently" {
		t.Fatalf("%+v", got)
	}
}

func TestGetBotInfo(t *testing.T) {
	c, mock := newMockClient(t)
	ann := testUser(1, 11, "Ann", "ann")
	mock.ExpectCall(&tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: 1, AccessHash: 11}}).ThenResult(fullUserResult(ann, tg.UserFull{}))
	if _, err := c.GetBotInfo(BotInfoArguments{Bot: "usr[1:11]"}); err == nil || !strings.Contains(err.Error(), "not a bot") {
		t.Fatalf("want not-a-bot error, got %v", err)
	}

	bot := testUser(2, 22, "Helper", "helperbot")
	bot.Bot = true
	f := tg.UserFull{About: "I help"}
	f.SetBotInfo(tg.BotInfo{Description: "Does things", Commands: []tg.BotCommand{{Command: "start", Description: "Start"}}})
	mock.ExpectCall(&tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: 2, AccessHash: 22}}).ThenResult(fullUserResult(bot, f))
	rsp, err := c.GetBotInfo(BotInfoArguments{Bot: "usr[2:22]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[BotInfoResponse](t, rsp.Content[0].TextContent.Text); got.Description != "Does things" || len(got.Commands) != 1 || got.About != "I help" {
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
		Users: []tg.UserClass{testUser(1, 11, "Ann", "ann")},
	})
	rsp, err := c.GetPrivacySettings(PrivacyArguments{Keys: []string{"last_seen"}})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[PrivacyResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 1 || got.Results[0].Default != "contacts" || got.Results[0].DisallowUsers[0].Username != "ann" || got.Results[0].Allow[0] != "premium" {
		t.Fatalf("%+v", got)
	}
}

func TestEmojiPack(t *testing.T) {
	for in, want := range map[string]string{"https://t.me/addemoji/Cats_1": "Cats_1", "tg://addemoji?set=Dogs": "Dogs", "Plain_9": "Plain_9", "not a name!": ""} {
		if got := packShortName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}

	c, mock := newMockClient(t)
	if _, err := c.GetCustomEmojiPack(EmojiPackArguments{Pack: "??"}); err == nil {
		t.Fatal("bad pack name must fail without a request")
	}
	doc := &tg.Document{ID: 77, MimeType: "video/webm", Thumbs: nil, Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeCustomEmoji{Alt: "🐱", Free: true, Stickerset: &tg.InputStickerSetEmpty{}}}}
	mock.ExpectCall(&tg.MessagesGetStickerSetRequest{Stickerset: &tg.InputStickerSetShortName{ShortName: "Cats_1"}}).ThenResult(&tg.MessagesStickerSet{
		Set:       tg.StickerSet{ID: 5, Title: "Cats", ShortName: "Cats_1", Count: 1, Emojis: true},
		Documents: []tg.DocumentClass{doc},
	})
	rsp, err := c.GetCustomEmojiPack(EmojiPackArguments{Pack: "t.me/addemoji/Cats_1"})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[EmojiPackResponse](t, rsp.Content[0].TextContent.Text)
	if got.Pack.URL != "https://t.me/addemoji/Cats_1" || len(got.Emojis) != 1 || got.Emojis[0].Alt != "🐱" || got.Emojis[0].Format != "video" || got.Emojis[0].DocumentID != "77" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.MessagesGetEmojiStickersRequest{}).ThenResult(&tg.MessagesAllStickers{Sets: []tg.StickerSet{{ID: 5, Title: "Cats", ShortName: "Cats_1", Emojis: true}}})
	rsp, err = c.GetCustomEmojiPacks(EmojiPacksArguments{})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[EmojiPacksResponse](t, rsp.Content[0].TextContent.Text); got.Source != "installed" || len(got.Results) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestGetFolderLimits(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 9, Self: true}}})
	mock.ExpectCall(&tg.HelpGetAppConfigRequest{}).ThenResult(&tg.HelpAppConfig{Config: &tg.JSONObject{Value: []tg.JSONObjectValue{
		{Key: "dialog_filters_limit_default", Value: &tg.JSONNumber{Value: 10}},
		{Key: "dialog_filters_limit_premium", Value: &tg.JSONNumber{Value: 30}},
		{Key: "dialog_filters_chats_limit_default", Value: &tg.JSONNumber{Value: 100}},
	}}})
	rsp, err := c.GetFolderLimits(EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[FolderLimitsResponse](t, rsp.Content[0].TextContent.Text)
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

	rsp, err := c.GetFolderSnapshot(EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[FolderSnapshotResponse](t, rsp.Content[0].TextContent.Text)
	d := got.Folders[1].Definition
	if len(got.Folders) != 2 || got.FolderOrder[1] != 4 || d.Title != "Work" || !d.Groups ||
		d.IncludeChatIDs[0] != 9 || d.IncludeChatIDs[1] != -1000000000003 || d.ExcludeChatIDs[0] != -2 {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(rsp.Content[0].TextContent.Text, "33") {
		t.Fatal("access hashes must not be in the snapshot")
	}

	c.SetChatAccess(nil, []string{"cht[2]"})
	if _, err := c.GetFolderSnapshot(EmptyArguments{}); err == nil {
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
		Chats:        []tg.ChatClass{testChannel(3, 33, "News", "news", false), testChat(2, "Team")},
	})
	rsp, err := c.GetChatlistInvite(ChatlistInviteArguments{Link: "AbC"})
	if err != nil {
		t.Fatal(err)
	}
	got := decode[ChatlistInviteResponse](t, rsp.Content[0].TextContent.Text)
	if !got.AlreadyAdded || got.FolderID != 6 || len(got.AlreadyJoined) != 1 || len(got.NotJoinedYet) != 0 || got.Hidden != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestPhase15Aliases(t *testing.T) {
	e, _ := ParseExposure("read-only-list_folders")
	if e.Allows("tg_folders", TierRead) {
		t.Fatal("list_folders must map to tg_folders")
	}
}
