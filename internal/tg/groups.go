package tg

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

const maxParticipantsPage = 200

// Participant is one member of a group or channel.
type Participant struct {
	User         ChatRef         `json:"user"`
	Role         string          `json:"role"`
	Rank         string          `json:"rank,omitempty"`
	JoinedAt     string          `json:"joined_at,omitempty"`
	InviterID    int64           `json:"inviter_id,omitempty"`
	AdminRights  map[string]bool `json:"admin_rights,omitempty"`
	BannedRights map[string]any  `json:"banned_rights,omitempty"`
}

// snake converts a Go field name to snake_case: ViewMessages -> view_messages.
func snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(rs[i-1]) || (i+1 < len(rs) && unicode.IsLower(rs[i+1]))) {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// boolFields lists the true/false flags of a rights struct.
func boolFields(v any) map[string]bool {
	out := map[string]bool{}
	rv := reflect.Indirect(reflect.ValueOf(v))
	for i := 0; i < rv.NumField(); i++ {
		if f := rv.Field(i); f.Kind() == reflect.Bool {
			out[snake(rv.Type().Field(i).Name)] = f.Bool()
		}
	}
	return out
}

func bannedRights(r tg.ChatBannedRights) map[string]any {
	out := map[string]any{}
	for k, v := range boolFields(&r) {
		out[k] = v
	}
	if r.UntilDate > 0 && r.UntilDate < 2_000_000_000 {
		out["until"] = formatTime(r.UntilDate)
	}
	return out
}

func (e *entities) userRef(id int64) ChatRef {
	if ref, ok := e.chatRef(&tg.PeerUser{UserID: id}); ok {
		return ref
	}
	return ChatRef{ChatID: id, Type: "user"}
}

func dateOrEmpty(d int) string {
	if d <= 0 {
		return ""
	}
	return formatTime(d)
}

// channelParticipant converts a supergroup or channel participant.
func (e *entities) channelParticipant(p tg.ChannelParticipantClass) (Participant, int64) {
	switch v := p.(type) {
	case *tg.ChannelParticipant:
		return Participant{User: e.userRef(v.UserID), Role: "member", JoinedAt: dateOrEmpty(v.Date)}, v.UserID
	case *tg.ChannelParticipantSelf:
		return Participant{User: e.userRef(v.UserID), Role: "member", JoinedAt: dateOrEmpty(v.Date), InviterID: v.InviterID}, v.UserID
	case *tg.ChannelParticipantCreator:
		return Participant{User: e.userRef(v.UserID), Role: "creator", Rank: v.Rank, AdminRights: boolFields(&v.AdminRights)}, v.UserID
	case *tg.ChannelParticipantAdmin:
		return Participant{User: e.userRef(v.UserID), Role: "admin", Rank: v.Rank, JoinedAt: dateOrEmpty(v.Date), InviterID: v.InviterID, AdminRights: boolFields(&v.AdminRights)}, v.UserID
	case *tg.ChannelParticipantBanned:
		kind, id := peerKindID(v.Peer)
		ref, ok := e.chatRef(v.Peer)
		if !ok {
			ref = ChatRef{ChatID: markedID(kind, id)}
		}
		role := "restricted"
		if v.BannedRights.ViewMessages {
			role = "banned"
		} else if v.Left {
			role = "left"
		}
		return Participant{User: ref, Role: role, JoinedAt: dateOrEmpty(v.Date), BannedRights: bannedRights(v.BannedRights)}, id
	case *tg.ChannelParticipantLeft:
		kind, id := peerKindID(v.Peer)
		ref, ok := e.chatRef(v.Peer)
		if !ok {
			ref = ChatRef{ChatID: markedID(kind, id)}
		}
		return Participant{User: ref, Role: "left"}, id
	}
	return Participant{Role: "unknown"}, 0
}

func (e *entities) chatParticipant(p tg.ChatParticipantClass) Participant {
	switch v := p.(type) {
	case *tg.ChatParticipantCreator:
		return Participant{User: e.userRef(v.UserID), Role: "creator"}
	case *tg.ChatParticipantAdmin:
		return Participant{User: e.userRef(v.UserID), Role: "admin", JoinedAt: dateOrEmpty(v.Date), InviterID: v.InviterID}
	case *tg.ChatParticipant:
		return Participant{User: e.userRef(v.UserID), Role: "member", JoinedAt: dateOrEmpty(v.Date), InviterID: v.InviterID}
	}
	return Participant{Role: "unknown"}
}

// basicGroupParticipants reads the member list of a basic group.
func (c *Client) basicGroupParticipants(ctx context.Context, api *tg.Client, chatID int64) ([]Participant, *entities, error) {
	full, err := api.MessagesGetFullChat(ctx, chatID)
	if err != nil {
		return nil, nil, fmt.Errorf("get full chat: %w", err)
	}
	c.peers.Add(full.Users, full.Chats)
	cf, ok := full.FullChat.(*tg.ChatFull)
	if !ok {
		return nil, nil, errors.New("unexpected chat type")
	}
	parts, ok := cf.Participants.(*tg.ChatParticipants)
	if !ok {
		return nil, nil, errors.New("the member list of this group is hidden from you")
	}
	e := newEntities(full.Users, full.Chats)
	out := make([]Participant, 0, len(parts.Participants))
	for _, p := range parts.Participants {
		out = append(out, e.chatParticipant(p))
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

func matchParticipant(p Participant, q string) bool {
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
	Results []Participant `json:"results"`
	Total   int           `json:"total"`
	HasMore bool          `json:"has_more,omitempty"`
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
func basicKeep(filter string, p Participant, e *entities) bool {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "admins":
		return p.Role == "admin" || p.Role == "creator"
	case "bots":
		return p.User.Type == "bot"
	case "contacts":
		u, ok := e.users[p.User.ChatID]
		return ok && u.Contact
	case "banned", "restricted":
		return false
	}
	return true
}

// GetParticipants lists the members of a group or channel, paged.
func (c *Client) GetParticipants(args ParticipantsArguments) (*mcp.ToolResponse, error) {
	filter, err := participantsFilter(args.Filter, args.Query)
	if err != nil {
		return nil, err
	}
	limit := clamp(args.Limit, 100, maxParticipantsPage)
	offset := max(args.Offset, 0)

	rsp := ParticipantsResponse{Results: []Participant{}}
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}

		switch p := peer.(type) {
		case *tg.InputPeerChat:
			all, e, err := c.basicGroupParticipants(ctx, api, p.ChatID)
			if err != nil {
				return err
			}
			var kept []Participant
			for _, pt := range all {
				if basicKeep(args.Filter, pt, e) && matchParticipant(pt, args.Query) && visible(PeerKindUser, pt.User.ChatID) {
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
			c.peers.Add(res.Users, res.Chats)
			e := newEntities(res.Users, res.Chats)
			for _, pc := range res.Participants {
				pt, _ := e.channelParticipant(pc)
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
	return jsonResponse(rsp)
}

// peerKindIDFromRef recovers kind and raw id from a marked ChatRef id.
func peerKindIDFromRef(r ChatRef) (string, int64) {
	switch {
	case r.ChatID <= -markedChannelBase:
		return PeerKindChannel, -r.ChatID - markedChannelBase
	case r.ChatID < 0:
		return PeerKindChat, -r.ChatID
	}
	return PeerKindUser, r.ChatID
}

type ChatArgumentsPaged struct {
	Chat   string `json:"chat" jsonschema:"required,description=Group or channel: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Offset int    `json:"offset,omitempty" jsonschema:"description=Skip this many entries"`
	Limit  int    `json:"limit,omitempty" jsonschema:"description=Entries per page (default 100\\, max 200)"`
}

// GetAdmins lists the creator and admins of a group or channel.
func (c *Client) GetAdmins(args ChatArgumentsPaged) (*mcp.ToolResponse, error) {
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
func (c *Client) GetBannedUsers(args BannedUsersArguments) (*mcp.ToolResponse, error) {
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
func (c *Client) GetMemberAdminStatus(args MemberStatusArguments) (*mcp.ToolResponse, error) {
	var rsp Participant
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		user, err := c.resolvePeer(ctx, api, args.User)
		if err != nil {
			return fmt.Errorf("user: %w", err)
		}

		switch p := peer.(type) {
		case *tg.InputPeerChat:
			all, e, err := c.basicGroupParticipants(ctx, api, p.ChatID)
			if err != nil {
				return err
			}
			_, uid := inputPeerKindID(user)
			if _, self := user.(*tg.InputPeerSelf); self {
				for id, u := range e.users {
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
			rsp = Participant{Role: "not-participant"}
			return nil
		case *tg.InputPeerChannel:
			ch := &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}
			res, err := api.ChannelsGetParticipant(ctx, &tg.ChannelsGetParticipantRequest{Channel: ch, Participant: user})
			if tgerr.Is(err, "USER_NOT_PARTICIPANT", "PARTICIPANT_ID_INVALID") {
				rsp = Participant{Role: "not-participant"}
				return nil
			}
			if err != nil {
				return fmt.Errorf("get participant: %w", participantsError(err))
			}
			c.peers.Add(res.Users, res.Chats)
			rsp, _ = newEntities(res.Users, res.Chats).channelParticipant(res.Participant)
			return nil
		}
		return errors.New("membership exists only in groups and channels")
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get member status: %w", err)
	}
	return jsonResponse(rsp)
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
	Admin   ChatRef        `json:"admin"`
	Action  string         `json:"action"`
	Details map[string]any `json:"details,omitempty"`
}

type RecentActionsResponse struct {
	Results   []AdminEvent `json:"results"`
	NextMaxID int64        `json:"next_max_id,omitempty"`
}

const actionPrefix = "channelAdminLogEventAction"

// eventDetails turns an admin log action into plain JSON values.
func (e *entities) eventDetails(a tg.ChannelAdminLogEventActionClass) map[string]any {
	out := map[string]any{}
	rv := reflect.Indirect(reflect.ValueOf(a))
	if rv.Kind() != reflect.Struct {
		return nil
	}
	for i := 0; i < rv.NumField(); i++ {
		name, f := rv.Type().Field(i).Name, rv.Field(i)
		if name == "Flags" || !f.CanInterface() {
			continue
		}
		if v := e.detailValue(f.Interface()); v != nil {
			out[snake(name)] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (e *entities) detailValue(v any) any {
	switch x := v.(type) {
	case string:
		if x == "" {
			return nil
		}
		return truncate(x, 300)
	case bool:
		return x
	case int, int64:
		return x
	case tg.MessageClass:
		if m, ok := x.(*tg.Message); ok {
			out := map[string]any{"id": m.ID, "date": formatTime(m.Date)}
			if m.Message != "" {
				out["text"] = truncate(m.Message, 300)
			}
			if t := mediaType(m.Media); t != "" {
				out["media"] = t
			}
			return out
		}
		return map[string]any{"id": x.GetID()}
	case tg.ChannelParticipantClass:
		pt, _ := e.channelParticipant(x)
		return map[string]any{"user": pt.User, "role": pt.Role}
	case tg.PeerClass:
		ref, ok := e.chatRef(x)
		if !ok {
			kind, id := peerKindID(x)
			return markedID(kind, id)
		}
		return ref
	case tg.ChatBannedRights:
		return bannedRights(x)
	case tg.ChatAdminRights:
		return boolFields(&x)
	case tg.ReactionClass:
		return reactionString(x)
	case tg.ChatReactionsClass:
		return x.TypeName()
	case []string:
		if len(x) == 0 {
			return nil
		}
		return x
	}
	return nil
}

// GetRecentActions lists recent admin log events of a supergroup or channel; needs admin rights.
func (c *Client) GetRecentActions(args RecentActionsArguments) (*mcp.ToolResponse, error) {
	limit := clamp(args.Limit, 20, 100)
	rsp := RecentActionsResponse{Results: []AdminEvent{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		ch, ok := inputChannel(peer)
		if !ok {
			return errors.New("the admin log exists only in supergroups and channels")
		}
		res, err := api.ChannelsGetAdminLog(ctx, &tg.ChannelsGetAdminLogRequest{Channel: ch, Q: args.Query, MaxID: args.MaxID, Limit: limit})
		if err != nil {
			return fmt.Errorf("get admin log: %w", participantsError(err))
		}
		c.peers.Add(res.Users, res.Chats)
		e := newEntities(res.Users, res.Chats)
		for _, ev := range res.Events {
			action := snake(strings.TrimPrefix(ev.Action.TypeName(), actionPrefix))
			rsp.Results = append(rsp.Results, AdminEvent{
				ID: ev.ID, Date: formatTime(ev.Date), Admin: e.userRef(ev.UserID),
				Action: action, Details: e.eventDetails(ev.Action),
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
	return jsonResponse(rsp)
}
