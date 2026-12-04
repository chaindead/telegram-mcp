package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Graph is a decoded statistics graph: a time axis and named series.
type Graph struct {
	Type   string        `json:"type,omitempty"`
	X      []any         `json:"x,omitempty"`
	Series []GraphSeries `json:"series,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type GraphSeries struct {
	Name   string `json:"name"`
	Values []any  `json:"values"`
}

// decodeGraph turns Telegram's chart JSON into a Graph.
func decodeGraph(data string) Graph {
	var raw struct {
		Columns [][]any           `json:"columns"`
		Types   map[string]string `json:"types"`
		Names   map[string]string `json:"names"`
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return Graph{Error: "graph data could not be read"}
	}
	var g Graph
	for _, col := range raw.Columns {
		if len(col) == 0 {
			continue
		}
		key, _ := col[0].(string)
		vals := make([]any, 0, len(col)-1)
		for _, v := range col[1:] {
			f, ok := v.(float64)
			switch {
			case !ok || math.IsNaN(f) || math.IsInf(f, 0):
				vals = append(vals, nil)
			case raw.Types[key] == "x" && f >= 1e11:
				vals = append(vals, time.UnixMilli(int64(f)).UTC().Format(time.DateOnly))
			case f == math.Trunc(f):
				vals = append(vals, int64(f))
			default:
				vals = append(vals, f)
			}
		}
		if raw.Types[key] == "x" {
			g.X = vals
			continue
		}
		if g.Type == "" {
			g.Type = raw.Types[key]
		}
		name := raw.Names[key]
		if name == "" {
			name = key
		}
		g.Series = append(g.Series, GraphSeries{Name: name, Values: vals})
	}
	return g
}

// loadGraph decodes a graph, fetching it first when Telegram sends it later (async).
func loadGraph(ctx context.Context, api *tg.Client, gc tg.StatsGraphClass) Graph {
	if a, ok := gc.(*tg.StatsGraphAsync); ok {
		loaded, err := api.StatsLoadAsyncGraph(ctx, &tg.StatsLoadAsyncGraphRequest{Token: a.Token})
		if err != nil {
			return Graph{Error: kernel.Truncate(err.Error(), 200)}
		}
		gc = loaded
	}
	switch v := gc.(type) {
	case *tg.StatsGraph:
		return decodeGraph(v.JSON.Data)
	case *tg.StatsGraphError:
		return Graph{Error: kernel.Truncate(v.Error, 200)}
	}
	return Graph{Error: "no data"}
}

// statsGraphs lists the graph fields of a stats struct by name (growth, followers...).
func statsGraphs(v any) map[string]tg.StatsGraphClass {
	out := map[string]tg.StatsGraphClass{}
	rv := reflect.Indirect(reflect.ValueOf(v))
	for i := 0; i < rv.NumField(); i++ {
		name := rv.Type().Field(i).Name
		if !strings.HasSuffix(name, "Graph") {
			continue
		}
		if g, ok := rv.Field(i).Interface().(tg.StatsGraphClass); ok && g != nil {
			out[kernel.Snake(strings.TrimSuffix(name, "Graph"))] = g
		}
	}
	return out
}

// statsValues lists the "current vs previous period" numbers of a stats struct.
func statsValues(v any) map[string]map[string]float64 {
	out := map[string]map[string]float64{}
	rv := reflect.Indirect(reflect.ValueOf(v))
	for i := 0; i < rv.NumField(); i++ {
		if av, ok := rv.Field(i).Interface().(tg.StatsAbsValueAndPrev); ok {
			out[kernel.Snake(rv.Type().Field(i).Name)] = map[string]float64{"current": av.Current, "previous": av.Previous}
		}
	}
	return out
}

func statsAccessError(err error) error {
	if tgerr.Is(err, "CHAT_ADMIN_REQUIRED", "BROADCAST_REQUIRED", "MEGAGROUP_REQUIRED") {
		return errors.New("this account cannot view statistics here: they need admin access, and Telegram offers them only for large enough channels and supergroups")
	}
	return err
}

// statsChannel checks that statistics can be viewed for a channel or supergroup.
func (c *Module) statsChannel(ctx context.Context, api *tg.Client, ref string) (*tg.InputChannel, *tg.Channel, error) {
	peer, err := c.ResolvePeer(ctx, api, ref)
	if err != nil {
		return nil, nil, err
	}
	ch, ok := kernel.InputChannel(peer)
	if !ok {
		return nil, nil, errors.New("statistics are only available for channels and supergroups")
	}
	full, err := api.ChannelsGetFullChannel(ctx, ch)
	if err != nil {
		return nil, nil, fmt.Errorf("get full channel: %w", err)
	}
	c.Peers.Add(full.Users, full.Chats)
	cf, ok := full.FullChat.(*tg.ChannelFull)
	if !ok || !cf.CanViewStats {
		return nil, nil, statsAccessError(&tgerr.Error{Type: "CHAT_ADMIN_REQUIRED"})
	}
	channel, ok := kernel.NewEntities(nil, full.Chats).Channels[ch.ChannelID]
	if !ok {
		return nil, nil, errors.New("channel not found in the response")
	}
	return ch, channel, nil
}

// ---- tg_get_channel_stats ----

// nolint:lll
type ChannelStatsArguments struct {
	Chat   string   `json:"chat" jsonschema:"required,description=Channel or supergroup you administer"`
	Graphs []string `json:"graphs,omitempty" jsonschema:"description=Graphs to include by name (e.g. growth\\, followers\\, members\\, mute\\, interactions\\, messages\\, top_hours\\, languages). Empty: growth\\, followers/members\\, interactions/messages. Use [\"none\"] for numbers only"`
}

type ChannelStatsResponse struct {
	Chat            kernel.ChatRef                `json:"chat"`
	PeriodFrom      string                        `json:"period_from"`
	PeriodTo        string                        `json:"period_to"`
	Values          map[string]map[string]float64 `json:"values"`
	Notifications   map[string]float64            `json:"enabled_notifications,omitempty"`
	Graphs          map[string]Graph              `json:"graphs,omitempty"`
	AvailableGraphs []string                      `json:"available_graphs"`
	RecentPosts     []map[string]int              `json:"recent_posts,omitempty"`
	TopPosters      []map[string]any              `json:"top_posters,omitempty"`
	TopAdmins       []map[string]any              `json:"top_admins,omitempty"`
	TopInviters     []map[string]any              `json:"top_inviters,omitempty"`
}

var defaultGraphs = []string{"growth", "followers", "members", "interactions", "messages"}

// GetChannelStats returns statistics of a channel or supergroup (admins of large enough chats only).
func (c *Module) GetChannelStats(args ChannelStatsArguments) (*mcp.ToolResponse, error) {
	var rsp ChannelStatsResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		ch, channel, err := c.statsChannel(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		rsp.Chat, _ = kernel.NewEntities(nil, []tg.ChatClass{channel}).ChatRef(&tg.PeerChannel{ChannelID: channel.ID})

		var (
			stats  any
			period tg.StatsDateRangeDays
		)
		if channel.Broadcast {
			s, err := api.StatsGetBroadcastStats(ctx, &tg.StatsGetBroadcastStatsRequest{Channel: ch})
			if err != nil {
				return fmt.Errorf("get stats: %w", statsAccessError(err))
			}
			stats, period = s, s.Period
			if s.EnabledNotifications.Total > 0 {
				rsp.Notifications = map[string]float64{"part": s.EnabledNotifications.Part, "total": s.EnabledNotifications.Total,
					"percent": math.Round(s.EnabledNotifications.Part/s.EnabledNotifications.Total*10000) / 100}
			}
			for _, ri := range s.RecentPostsInteractions {
				if m, ok := ri.(*tg.PostInteractionCountersMessage); ok {
					rsp.RecentPosts = append(rsp.RecentPosts, map[string]int{"message_id": m.MsgID, "views": m.Views, "forwards": m.Forwards, "reactions": m.Reactions})
				}
			}
		} else {
			s, err := api.StatsGetMegagroupStats(ctx, &tg.StatsGetMegagroupStatsRequest{Channel: ch})
			if err != nil {
				return fmt.Errorf("get stats: %w", statsAccessError(err))
			}
			stats, period = s, s.Period
			c.Peers.Add(s.Users, nil)
			e := kernel.NewEntities(s.Users, nil)
			for _, p := range s.TopPosters {
				rsp.TopPosters = append(rsp.TopPosters, map[string]any{"user": e.UserRef(p.UserID), "messages": p.Messages, "avg_chars": p.AvgChars})
			}
			for _, a := range s.TopAdmins {
				rsp.TopAdmins = append(rsp.TopAdmins, map[string]any{"user": e.UserRef(a.UserID), "deleted": a.Deleted, "kicked": a.Kicked, "banned": a.Banned})
			}
			for _, in := range s.TopInviters {
				rsp.TopInviters = append(rsp.TopInviters, map[string]any{"user": e.UserRef(in.UserID), "invitations": in.Invitations})
			}
		}
		rsp.PeriodFrom, rsp.PeriodTo = kernel.FormatTime(period.MinDate), kernel.FormatTime(period.MaxDate)
		rsp.Values = statsValues(stats)

		graphs := statsGraphs(stats)
		for name := range graphs {
			rsp.AvailableGraphs = append(rsp.AvailableGraphs, name)
		}
		sort.Strings(rsp.AvailableGraphs)

		want := args.Graphs
		if len(want) == 0 {
			want = defaultGraphs
		}
		explicit := len(args.Graphs) > 0
		var unknown []string
		for _, name := range want {
			name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), "_graph")
			if name == "none" {
				continue
			}
			g, ok := graphs[name]
			if !ok {
				if explicit {
					unknown = append(unknown, name)
				}
				continue
			}
			if rsp.Graphs == nil {
				rsp.Graphs = map[string]Graph{}
			}
			rsp.Graphs[name] = loadGraph(ctx, api, g)
		}
		if len(unknown) > 0 {
			return fmt.Errorf("no graph %s here; available: %s", strings.Join(unknown, ", "), strings.Join(rsp.AvailableGraphs, ", "))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_message_stats ----

type MessageStatsArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Channel you administer"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Channel post id"`
}

type MessageStatsResponse struct {
	MessageID int              `json:"message_id"`
	Graphs    map[string]Graph `json:"graphs"`
}

// GetMessageStats returns view and reaction graphs of one channel post.
func (c *Module) GetMessageStats(args MessageStatsArguments) (*mcp.ToolResponse, error) {
	if args.MessageID <= 0 {
		return nil, errors.New("message_id must be a positive integer")
	}
	rsp := MessageStatsResponse{MessageID: args.MessageID, Graphs: map[string]Graph{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		ch, channel, err := c.statsChannel(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		if !channel.Broadcast {
			return errors.New("message statistics are only available for channel posts")
		}
		s, err := api.StatsGetMessageStats(ctx, &tg.StatsGetMessageStatsRequest{Channel: ch, MsgID: args.MessageID})
		if err != nil {
			return fmt.Errorf("get message stats: %w", statsAccessError(err))
		}
		for name, g := range statsGraphs(s) {
			rsp.Graphs[name] = loadGraph(ctx, api, g)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get message stats: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
