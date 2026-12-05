package admin

import (
	"reflect"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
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
	return &tg.MessagesChatFull{FullChat: full, Chats: []tg.ChatClass{kerneltest.TestChannel(3, 33, "News", "news", false)}}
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
	got := kerneltest.Decode[ChannelStatsResponse](t, rsp.Content[0].TextContent.Text)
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
