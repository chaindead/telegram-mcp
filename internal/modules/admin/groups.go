package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

const maxParticipantsPage = 200

// basicGroupParticipants reads the member list of a basic group.
func (c *Module) basicGroupParticipants(ctx context.Context, api *tg.Client, chatID int64) ([]kernel.Participant, *kernel.Entities, error) {
	full, err := api.MessagesGetFullChat(ctx, chatID)
	if err != nil {
		return nil, nil, fmt.Errorf("get full chat: %w", err)
	}
	c.Peers.Add(full.Users, full.Chats)
	cf, ok := full.FullChat.(*tg.ChatFull)
	if !ok {
		return nil, nil, errors.New("unexpected chat type")
	}
	parts, ok := cf.Participants.(*tg.ChatParticipants)
	if !ok {
		return nil, nil, errors.New("the member list of this group is hidden from you")
	}
	e := kernel.NewEntities(full.Users, full.Chats)
	out := make([]kernel.Participant, 0, len(parts.Participants))
	for _, p := range parts.Participants {
		out = append(out, e.ChatParticipant(p))
	}
	return out, e, nil
}

func participantsError(err error) error {
	switch {
	case tgerr.Is(err, "CHAT_ADMIN_REQUIRED"):
		return errors.New("admin rights are required to see this list (channel subscribers are visible to admins only)")
	case tgerr.Is(err, "CHANNEL_PRIVATE"):
		return errors.New("you are not a member of this chat")
	}
	return err
}

func matchParticipant(p kernel.Participant, q string) bool {
	q = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(q), "@"))
	return q == "" || strings.Contains(strings.ToLower(p.User.Title), q) || strings.Contains(strings.ToLower(p.User.Username), q)
}

// ---- tg_get_participants / tg_get_admins / tg_get_banned_users ----

// nolint:lll
type ParticipantsArguments struct {
	Chat   string `json:"chat" jsonschema:"required,description=Group or channel: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Filter string `json:"filter,omitempty" jsonschema:"enum=all,enum=recent,enum=admins,enum=bots,enum=contacts,enum=banned,enum=restricted,description=Which members (default all; banned/restricted need admin rights)"`
	Query  string `json:"query,omitempty" jsonschema:"description=Only members whose name or username contains this"`
	Offset int    `json:"offset,omitempty" jsonschema:"description=Skip this many members"`
	Limit  int    `json:"limit,omitempty" jsonschema:"description=Members per page (default 100\\, max 200)"`
}

type ParticipantsResponse struct {
	Results []kernel.Participant `json:"results"`
	Total   int                  `json:"total"`
	HasMore bool                 `json:"has_more,omitempty"`
}

func participantsFilter(filter, q string) (tg.ChannelParticipantsFilterClass, error) {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "", "all":
		return &tg.ChannelParticipantsSearch{Q: q}, nil
	case "recent":
		return &tg.ChannelParticipantsRecent{}, nil
	case "admins":
		return &tg.ChannelParticipantsAdmins{}, nil
	case "bots":
		return &tg.ChannelParticipantsBots{}, nil
	case "contacts":
		return &tg.ChannelParticipantsContacts{Q: q}, nil
	case "banned":
		return &tg.ChannelParticipantsKicked{Q: q}, nil
	case "restricted":
		return &tg.ChannelParticipantsBanned{Q: q}, nil
	}
	return nil, fmt.Errorf("unknown filter %q", filter)
}

// basicKeep applies a filter to a basic group member locally.
func basicKeep(filter string, p kernel.Participant, e *kernel.Entities) bool {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "admins":
		return p.Role == "admin" || p.Role == "creator"
	case "bots":
		return p.User.Type == "bot"
	case "contacts":
		u, ok := e.Users[p.User.ChatID]
		return ok && u.Contact
	case "banned", "restricted":
		return false
	}
	return true
}

// GetParticipants lists the members of a group or channel, paged.
func (c *Module) GetParticipants(args ParticipantsArguments) (*mcp.ToolResponse, error) {
	filter, err := participantsFilter(args.Filter, args.Query)
	if err != nil {
		return nil, err
	}
	limit := kernel.Clamp(args.Limit, 100, maxParticipantsPage)
	offset := max(args.Offset, 0)

	rsp := ParticipantsResponse{Results: []kernel.Participant{}}
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}

		switch p := peer.(type) {
		case *tg.InputPeerChat:
			all, e, err := c.basicGroupParticipants(ctx, api, p.ChatID)
			if err != nil {
				return err
			}
			var kept []kernel.Participant
			for _, pt := range all {
				if basicKeep(args.Filter, pt, e) && matchParticipant(pt, args.Query) && visible(kernel.PeerKindUser, pt.User.ChatID) {
					kept = append(kept, pt)
				}
			}
			rsp.Total = len(kept)
			start := min(offset, len(kept))
			end := min(start+limit, len(kept))
			rsp.Results = append(rsp.Results, kept[start:end]...)
			rsp.HasMore = end < len(kept)
			return nil
		case *tg.InputPeerChannel:
			ch := &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}
			raw, err := api.ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{Channel: ch, Filter: filter, Offset: offset, Limit: limit})
			if err != nil {
				return fmt.Errorf("get participants: %w", participantsError(err))
			}
			res, ok := raw.(*tg.ChannelsChannelParticipants)
			if !ok {
				return nil
			}
			c.Peers.Add(res.Users, res.Chats)
			e := kernel.NewEntities(res.Users, res.Chats)
			for _, pc := range res.Participants {
				pt, _ := e.ChannelParticipant(pc)
				if kind, id := peerKindIDFromRef(pt.User); !visible(kind, id) {
					continue
				}
				rsp.Results = append(rsp.Results, pt)
			}
			rsp.Total = res.Count
			rsp.HasMore = offset+len(res.Participants) < res.Count && len(res.Participants) > 0
			return nil
		}
		return errors.New("members exist only in groups and channels")
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get participants: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// peerKindIDFromRef recovers kind and raw id from a marked ChatRef id.
func peerKindIDFromRef(r kernel.ChatRef) (string, int64) {
	switch {
	case r.ChatID <= -kernel.MarkedChannelBase:
		return kernel.PeerKindChannel, -r.ChatID - kernel.MarkedChannelBase
	case r.ChatID < 0:
		return kernel.PeerKindChat, -r.ChatID
	}
	return kernel.PeerKindUser, r.ChatID
}

type ChatArgumentsPaged struct {
	Chat   string `json:"chat" jsonschema:"required,description=Group or channel: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Offset int    `json:"offset,omitempty" jsonschema:"description=Skip this many entries"`
	Limit  int    `json:"limit,omitempty" jsonschema:"description=Entries per page (default 100\\, max 200)"`
}

// GetAdmins lists the creator and admins of a group or channel.
func (c *Module) GetAdmins(args ChatArgumentsPaged) (*mcp.ToolResponse, error) {
	return c.GetParticipants(ParticipantsArguments{Chat: args.Chat, Filter: "admins", Offset: args.Offset, Limit: args.Limit})
}

// nolint:lll
type BannedUsersArguments struct {
	Chat       string `json:"chat" jsonschema:"required,description=Supergroup or channel: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Restricted bool   `json:"restricted,omitempty" jsonschema:"description=List restricted members (limited rights) instead of banned ones"`
	Offset     int    `json:"offset,omitempty" jsonschema:"description=Skip this many entries"`
	Limit      int    `json:"limit,omitempty" jsonschema:"description=Entries per page (default 100\\, max 200)"`
}

// GetBannedUsers lists banned (or restricted) members; needs admin rights.
func (c *Module) GetBannedUsers(args BannedUsersArguments) (*mcp.ToolResponse, error) {
	filter := "banned"
	if args.Restricted {
		filter = "restricted"
	}
	if strings.HasPrefix(strings.TrimSpace(args.Chat), "cht[") {
		return nil, errors.New("basic groups have no ban list")
	}
	return c.GetParticipants(ParticipantsArguments{Chat: args.Chat, Filter: filter, Offset: args.Offset, Limit: args.Limit})
}

// ---- tg_get_member_admin_status ----

type MemberStatusArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Group or channel: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	User string `json:"user" jsonschema:"required,description=Member: name from tg_dialogs\\, @username\\, user id or me"`
}

// GetMemberAdminStatus returns one member's role, rank and rights.
func (c *Module) GetMemberAdminStatus(args MemberStatusArguments) (*mcp.ToolResponse, error) {
	var rsp kernel.Participant
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		user, err := c.ResolvePeer(ctx, api, args.User)
		if err != nil {
			return fmt.Errorf("user: %w", err)
		}

		switch p := peer.(type) {
		case *tg.InputPeerChat:
			all, e, err := c.basicGroupParticipants(ctx, api, p.ChatID)
			if err != nil {
				return err
			}
			_, uid := kernel.InputPeerKindID(user)
			if _, self := user.(*tg.InputPeerSelf); self {
				for id, u := range e.Users {
					if u.Self {
						uid = id
					}
				}
			}
			for _, pt := range all {
				if pt.User.ChatID == uid {
					rsp = pt
					return nil
				}
			}
			rsp = kernel.Participant{Role: "not-participant"}
			return nil
		case *tg.InputPeerChannel:
			ch := &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}
			res, err := api.ChannelsGetParticipant(ctx, &tg.ChannelsGetParticipantRequest{Channel: ch, Participant: user})
			if tgerr.Is(err, "USER_NOT_PARTICIPANT", "PARTICIPANT_ID_INVALID") {
				rsp = kernel.Participant{Role: "not-participant"}
				return nil
			}
			if err != nil {
				return fmt.Errorf("get participant: %w", participantsError(err))
			}
			c.Peers.Add(res.Users, res.Chats)
			rsp, _ = kernel.NewEntities(res.Users, res.Chats).ChannelParticipant(res.Participant)
			return nil
		}
		return errors.New("membership exists only in groups and channels")
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get member status: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_recent_actions ----

// nolint:lll
type RecentActionsArguments struct {
	Chat  string `json:"chat" jsonschema:"required,description=Supergroup or channel: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Query string `json:"query,omitempty" jsonschema:"description=Only events matching this text"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max events (default 20\\, max 100)"`
	MaxID int64  `json:"max_id,omitempty" jsonschema:"description=Only events older than this event id (next_max_id of the previous call)"`
}

type AdminEvent struct {
	ID      int64          `json:"id"`
	Date    string         `json:"date"`
	Admin   kernel.ChatRef `json:"admin"`
	Action  string         `json:"action"`
	Details map[string]any `json:"details,omitempty"`
}

type RecentActionsResponse struct {
	Results   []AdminEvent `json:"results"`
	NextMaxID int64        `json:"next_max_id,omitempty"`
}

const actionPrefix = "channelAdminLogEventAction"

// GetRecentActions lists recent admin log events of a supergroup or channel; needs admin rights.
func (c *Module) GetRecentActions(args RecentActionsArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 20, 100)
	rsp := RecentActionsResponse{Results: []AdminEvent{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		ch, ok := kernel.InputChannel(peer)
		if !ok {
			return errors.New("the admin log exists only in supergroups and channels")
		}
		res, err := api.ChannelsGetAdminLog(ctx, &tg.ChannelsGetAdminLogRequest{Channel: ch, Q: args.Query, MaxID: args.MaxID, Limit: limit})
		if err != nil {
			return fmt.Errorf("get admin log: %w", participantsError(err))
		}
		c.Peers.Add(res.Users, res.Chats)
		e := kernel.NewEntities(res.Users, res.Chats)
		for _, ev := range res.Events {
			action := kernel.Snake(strings.TrimPrefix(ev.Action.TypeName(), actionPrefix))
			rsp.Results = append(rsp.Results, AdminEvent{
				ID: ev.ID, Date: kernel.FormatTime(ev.Date), Admin: e.UserRef(ev.UserID),
				Action: action, Details: e.EventDetails(ev.Action),
			})
		}
		if len(res.Events) == limit {
			rsp.NextMaxID = res.Events[len(res.Events)-1].ID
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get recent actions: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
