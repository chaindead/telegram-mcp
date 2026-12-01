package tg

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_get_chats ----

// nolint:lll
type GetChatsArguments struct {
	Page     int `json:"page,omitempty" jsonschema:"description=1-based page (default 1)"`
	PageSize int `json:"page_size,omitempty" jsonschema:"description=Chats per page (default 20\\, max 100)"`
}

type GetChatsResponse struct {
	Results  []ChatRef `json:"results"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
	HasMore  bool      `json:"has_more"`
}

// GetChats lists dialogs (all folders) as id + title, paged.
func (c *Client) GetChats(args GetChatsArguments) (*mcp.ToolResponse, error) {
	page, size := args.Page, args.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	skip := (page - 1) * size

	rsp := GetChatsResponse{Results: []ChatRef{}, Page: page, PageSize: size}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		seen := 0
		return c.iterDialogs(ctx, api, nil, func(d *tg.Dialog, p *dialogPage) bool {
			if kind, id := peerKindID(d.Peer); !visible(kind, id) {
				return true
			}
			ref, ok := p.e.chatRef(d.Peer)
			if !ok {
				return true
			}
			seen++
			if seen <= skip {
				return true
			}
			if len(rsp.Results) == size {
				rsp.HasMore = true
				return false
			}
			rsp.Results = append(rsp.Results, ref)
			return true
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get chats: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_list_chats ----

// nolint:lll
type ListChatsArguments struct {
	ChatType    string `json:"chat_type,omitempty" jsonschema:"enum=user,enum=bot,enum=group,enum=channel,description=Only this kind of chat (group includes supergroups)"`
	Limit       int    `json:"limit,omitempty" jsonschema:"description=Max chats to return (default 20\\, max 200)"`
	UnreadOnly  bool   `json:"unread_only,omitempty" jsonschema:"description=Only chats with unread messages or marked unread"`
	UnmutedOnly bool   `json:"unmuted_only,omitempty" jsonschema:"description=Only chats that are not muted"`
	Archived    *bool  `json:"archived,omitempty" jsonschema:"description=true: only archived chats; false: only not archived; omit: all"`
	WithAbout   bool   `json:"with_about,omitempty" jsonschema:"description=Also fetch each chat's description (one extra request per chat; limit capped at 30)"`
}

type ListedChat struct {
	ChatRef
	Unread         int    `json:"unread"`
	UnreadMark     bool   `json:"unread_mark,omitempty"`
	UnreadMentions int    `json:"unread_mentions,omitempty"`
	Muted          bool   `json:"muted"`
	Archived       bool   `json:"archived"`
	Pinned         bool   `json:"pinned,omitempty"`
	About          string `json:"about,omitempty"`
}

type ListChatsResponse struct {
	Results []ListedChat `json:"results"`
}

func matchesChatType(ref ChatRef, want string) bool {
	switch strings.ToLower(strings.TrimSpace(want)) {
	case "":
		return true
	case "user":
		return ref.Type == "user"
	case "bot":
		return ref.Type == "bot"
	case "group":
		return ref.Type == "group" || ref.Type == "supergroup"
	case "channel":
		return ref.Type == "channel"
	}
	return false
}

func isMuted(s tg.PeerNotifySettings, now time.Time) bool {
	until, ok := s.GetMuteUntil()
	return ok && int64(until) > now.Unix()
}

// ListChats lists dialogs with filters.
func (c *Client) ListChats(args ListChatsArguments) (*mcp.ToolResponse, error) {
	switch strings.ToLower(strings.TrimSpace(args.ChatType)) {
	case "", "user", "bot", "group", "channel":
	default:
		return nil, fmt.Errorf("unknown chat_type %q (user, bot, group or channel)", args.ChatType)
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	if args.WithAbout && limit > 30 {
		limit = 30
	}

	var folder *int
	if args.Archived != nil && *args.Archived {
		one := 1
		folder = &one
	}

	rsp := ListChatsResponse{Results: []ListedChat{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		now := time.Now()
		err = c.iterDialogs(ctx, api, folder, func(d *tg.Dialog, p *dialogPage) bool {
			kind, id := peerKindID(d.Peer)
			if !visible(kind, id) {
				return true
			}
			ref, ok := p.e.chatRef(d.Peer)
			if !ok || !matchesChatType(ref, args.ChatType) {
				return true
			}
			folderID, _ := d.GetFolderID()
			archived := folderID == 1
			if args.Archived != nil && archived != *args.Archived {
				return true
			}
			muted := isMuted(d.NotifySettings, now)
			if args.UnreadOnly && d.UnreadCount == 0 && !d.UnreadMark {
				return true
			}
			if args.UnmutedOnly && muted {
				return true
			}
			rsp.Results = append(rsp.Results, ListedChat{
				ChatRef:        ref,
				Unread:         d.UnreadCount,
				UnreadMark:     d.UnreadMark,
				UnreadMentions: d.UnreadMentionsCount,
				Muted:          muted,
				Archived:       archived,
				Pinned:         d.Pinned,
			})
			return len(rsp.Results) < limit
		})
		if err != nil {
			return err
		}

		if args.WithAbout {
			for i := range rsp.Results {
				about, err := c.chatAbout(ctx, api, rsp.Results[i].ChatRef)
				if err != nil {
					rsp.Results[i].About = "<error fetching description>"
					continue
				}
				rsp.Results[i].About = truncate(about, 200)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list chats: %w", err)
	}
	return jsonResponse(rsp)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// chatAbout fetches the description (bio for users) of a listed chat.
func (c *Client) chatAbout(ctx context.Context, api *tg.Client, ref ChatRef) (string, error) {
	p, err := c.resolvePeerRaw(ctx, api, ref.Name)
	if err != nil {
		return "", err
	}
	full, _, err := c.fullInfo(ctx, api, p)
	if err != nil {
		return "", err
	}
	return full.About, nil
}

// ---- tg_get_chat / tg_get_full_chat ----

// nolint:lll
type ChatArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id (-100…) or \"me\""`
}

// FullInfo is what the full-info requests return for any chat kind.
type FullInfo struct {
	About             string `json:"about,omitempty"`
	ParticipantsCount int    `json:"participants_count,omitempty"`
	AdminsCount       int    `json:"admins_count,omitempty"`
	OnlineCount       int    `json:"online_count,omitempty"`
	LinkedChatID      int64  `json:"linked_chat_id,omitempty"`
	SlowmodeSeconds   int    `json:"slowmode_seconds,omitempty"`
	PinnedMessageID   int    `json:"pinned_message_id,omitempty"`
	CommonChatsCount  int    `json:"common_chats_count,omitempty"`
	Blocked           bool   `json:"blocked,omitempty"`
	CanViewStats      bool   `json:"can_view_stats,omitempty"`
}

// fullInfo runs channels.getFullChannel, messages.getFullChat or users.getFullUser
// and also returns the chat itself as found in the response.
func (c *Client) fullInfo(ctx context.Context, api *tg.Client, p tg.InputPeerClass) (FullInfo, ChatRef, error) {
	var (
		info FullInfo
		ref  ChatRef
	)
	switch v := p.(type) {
	case *tg.InputPeerChannel:
		res, err := api.ChannelsGetFullChannel(ctx, &tg.InputChannel{ChannelID: v.ChannelID, AccessHash: v.AccessHash})
		if err != nil {
			return info, ref, err
		}
		c.peers.Add(res.Users, res.Chats)
		full, ok := res.FullChat.(*tg.ChannelFull)
		if !ok {
			return info, ref, errors.New("unexpected full chat type")
		}
		info.About = full.About
		info.ParticipantsCount, _ = full.GetParticipantsCount()
		info.AdminsCount, _ = full.GetAdminsCount()
		info.OnlineCount, _ = full.GetOnlineCount()
		if linked, ok := full.GetLinkedChatID(); ok {
			info.LinkedChatID = markedID(PeerKindChannel, linked)
		}
		info.SlowmodeSeconds, _ = full.GetSlowmodeSeconds()
		info.PinnedMessageID, _ = full.GetPinnedMsgID()
		info.CanViewStats = full.CanViewStats
		ref, _ = newEntities(res.Users, res.Chats).chatRef(&tg.PeerChannel{ChannelID: v.ChannelID})
	case *tg.InputPeerChat:
		res, err := api.MessagesGetFullChat(ctx, v.ChatID)
		if err != nil {
			return info, ref, err
		}
		c.peers.Add(res.Users, res.Chats)
		full, ok := res.FullChat.(*tg.ChatFull)
		if !ok {
			return info, ref, errors.New("unexpected full chat type")
		}
		info.About = full.About
		if parts, ok := full.Participants.(*tg.ChatParticipants); ok {
			info.ParticipantsCount = len(parts.Participants)
		}
		info.PinnedMessageID, _ = full.GetPinnedMsgID()
		ref, _ = newEntities(res.Users, res.Chats).chatRef(&tg.PeerChat{ChatID: v.ChatID})
	default:
		u, ok := inputUser(p)
		if !ok {
			return info, ref, errors.New("unsupported chat type")
		}
		res, err := api.UsersGetFullUser(ctx, u)
		if err != nil {
			return info, ref, err
		}
		c.peers.Add(res.Users, res.Chats)
		info.About = res.FullUser.About
		info.CommonChatsCount = res.FullUser.CommonChatsCount
		info.Blocked = res.FullUser.Blocked
		info.PinnedMessageID, _ = res.FullUser.GetPinnedMsgID()
		ref, _ = newEntities(res.Users, res.Chats).chatRef(&tg.PeerUser{UserID: res.FullUser.ID})
	}
	return info, ref, nil
}

type GetChatResponse struct {
	ChatRef
	Phone             string   `json:"phone,omitempty"`
	Verified          bool     `json:"verified,omitempty"`
	HasPhoto          bool     `json:"has_photo"`
	ParticipantsCount int      `json:"participants_count,omitempty"`
	Unread            int      `json:"unread"`
	Archived          bool     `json:"archived"`
	Muted             bool     `json:"muted"`
	LastMessage       *Message `json:"last_message,omitempty"`
}

// GetChat returns one chat with its dialog state and last message.
func (c *Client) GetChat(args ChatArguments) (*mcp.ToolResponse, error) {
	var rsp GetChatResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		res, err := api.MessagesGetPeerDialogs(ctx, []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: p}})
		if err != nil {
			return fmt.Errorf("get dialog: %w", err)
		}
		c.peers.Add(res.Users, res.Chats)
		e := newEntities(res.Users, res.Chats)

		var dlg *tg.Dialog
		for _, d := range res.Dialogs {
			if v, ok := d.(*tg.Dialog); ok {
				dlg = v
				break
			}
		}
		if dlg == nil {
			return errors.New("chat not found in your dialogs")
		}

		ref, ok := e.chatRef(dlg.Peer)
		if !ok {
			return errors.New("chat details missing in response")
		}
		rsp.ChatRef = ref
		rsp.Unread = dlg.UnreadCount
		folderID, _ := dlg.GetFolderID()
		rsp.Archived = folderID == 1
		rsp.Muted = isMuted(dlg.NotifySettings, time.Now())

		switch v := dlg.Peer.(type) {
		case *tg.PeerUser:
			if u := e.users[v.UserID]; u != nil {
				rsp.Phone, rsp.Verified = u.Phone, u.Verified
				_, rsp.HasPhoto = u.Photo.(*tg.UserProfilePhoto)
			}
		case *tg.PeerChat:
			if ch := e.chats[v.ChatID]; ch != nil {
				rsp.ParticipantsCount = ch.ParticipantsCount
				_, rsp.HasPhoto = ch.Photo.(*tg.ChatPhoto)
			}
		case *tg.PeerChannel:
			if ch := e.channels[v.ChannelID]; ch != nil {
				rsp.ParticipantsCount, _ = ch.GetParticipantsCount()
				rsp.Verified = ch.Verified
				_, rsp.HasPhoto = ch.Photo.(*tg.ChatPhoto)
			}
			if rsp.ParticipantsCount == 0 {
				if full, _, err := c.fullInfo(ctx, api, p); err == nil {
					rsp.ParticipantsCount = full.ParticipantsCount
				}
			}
		}

		for _, m := range res.Messages {
			if msg, ok := m.(*tg.Message); ok && msg.ID == dlg.TopMessage {
				conv := e.convert(msg, false)
				rsp.LastMessage = &conv
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get chat: %w", err)
	}
	return jsonResponse(rsp)
}

type GetFullChatResponse struct {
	ChatRef
	FullInfo
}

// GetFullChat returns the full profile of a chat, channel or user.
func (c *Client) GetFullChat(args ChatArguments) (*mcp.ToolResponse, error) {
	var rsp GetFullChatResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		if rsp.FullInfo, rsp.ChatRef, err = c.fullInfo(ctx, api, p); err != nil {
			return err
		}
		rsp.About = truncate(rsp.About, 1024)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get full chat: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_list_topics ----

// nolint:lll
type ListTopicsArguments struct {
	Chat        string `json:"chat" jsonschema:"required,description=Forum supergroup"`
	Limit       int    `json:"limit,omitempty" jsonschema:"description=Max topics (default 100\\, max 100)"`
	OffsetTopic int    `json:"offset_topic,omitempty" jsonschema:"description=Continue after this topic id (from the previous page)"`
	Query       string `json:"query,omitempty" jsonschema:"description=Only topics whose title contains this text"`
}

type TopicInfo struct {
	ID           int    `json:"id"`
	Title        string `json:"title"`
	Unread       int    `json:"unread,omitempty"`
	Closed       bool   `json:"closed,omitempty"`
	Hidden       bool   `json:"hidden,omitempty"`
	Pinned       bool   `json:"pinned,omitempty"`
	LastActivity string `json:"last_activity,omitempty"`
}

type ListTopicsResponse struct {
	Results    []TopicInfo `json:"results"`
	Total      int         `json:"total"`
	NextOffset int         `json:"next_offset_topic,omitempty"`
}

// ListTopics lists the forum topics of a supergroup.
func (c *Client) ListTopics(args ListTopicsArguments) (*mcp.ToolResponse, error) {
	limit := args.Limit
	if limit <= 0 || limit > 100 {
		limit = 100
	}

	rsp := ListTopicsResponse{Results: []TopicInfo{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		ch, ok := inputChannel(p)
		if !ok {
			return errors.New("the chat is not a supergroup")
		}
		res, err := api.ChannelsGetForumTopics(ctx, &tg.ChannelsGetForumTopicsRequest{
			Channel:     ch,
			Q:           args.Query,
			OffsetTopic: args.OffsetTopic,
			Limit:       limit,
		})
		if err != nil {
			if tgerr.Is(err, "CHANNEL_FORUM_MISSING") {
				return errors.New("this supergroup does not have forum topics enabled")
			}
			return fmt.Errorf("get topics: %w", err)
		}
		c.peers.Add(res.Users, res.Chats)
		rsp.Total = res.Count

		dates := map[int]int{}
		for _, m := range res.Messages {
			if msg, ok := m.(*tg.Message); ok {
				dates[msg.ID] = msg.Date
			}
		}
		for _, tc := range res.Topics {
			t, ok := tc.(*tg.ForumTopic)
			if !ok {
				continue
			}
			info := TopicInfo{ID: t.ID, Title: t.Title, Unread: t.UnreadCount, Closed: t.Closed, Hidden: t.Hidden, Pinned: t.Pinned}
			if info.Title == "" {
				info.Title = "(no title)"
			}
			if d, ok := dates[t.TopMessage]; ok {
				info.LastActivity = formatTime(d)
			}
			rsp.Results = append(rsp.Results, info)
		}
		if len(res.Topics) >= limit && len(rsp.Results) > 0 {
			rsp.NextOffset = rsp.Results[len(rsp.Results)-1].ID
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list topics: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_list_forum_topic_icons ----

type TopicIcon struct {
	IconEmojiID string `json:"icon_emoji_id"`
	Emoji       string `json:"emoji,omitempty"`
}

type TopicIconsResponse struct {
	Results []TopicIcon `json:"results"`
}

// ListForumTopicIcons returns the icons usable for forum topics without Premium.
func (c *Client) ListForumTopicIcons(EmptyArguments) (*mcp.ToolResponse, error) {
	rsp := TopicIconsResponse{Results: []TopicIcon{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		res, err := api.MessagesGetStickerSet(ctx, &tg.MessagesGetStickerSetRequest{
			Stickerset: &tg.InputStickerSetEmojiDefaultTopicIcons{},
		})
		if err != nil {
			return fmt.Errorf("get topic icons: %w", err)
		}
		set, ok := res.(*tg.MessagesStickerSet)
		if !ok {
			return errors.New("unexpected sticker set response")
		}

		packEmoji := map[int64]string{}
		for _, pack := range set.Packs {
			for _, doc := range pack.Documents {
				packEmoji[doc] = pack.Emoticon
			}
		}
		for _, dc := range set.Documents {
			doc, ok := dc.(*tg.Document)
			if !ok {
				continue
			}
			icon := TopicIcon{IconEmojiID: fmt.Sprint(doc.ID), Emoji: packEmoji[doc.ID]}
			for _, a := range doc.Attributes {
				if ce, ok := a.(*tg.DocumentAttributeCustomEmoji); ok && ce.Alt != "" {
					icon.Emoji = ce.Alt
				}
			}
			rsp.Results = append(rsp.Results, icon)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list topic icons: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_resolve_username ----

// nolint:lll
type ResolveUsernameArguments struct {
	Username string `json:"username" jsonschema:"required,description=Username\\, @username or t.me link"`
}

type ResolveUsernameResponse struct {
	ChatRef
	FirstName         string `json:"first_name,omitempty"`
	LastName          string `json:"last_name,omitempty"`
	Phone             string `json:"phone,omitempty"`
	Bot               bool   `json:"bot,omitempty"`
	Verified          bool   `json:"verified,omitempty"`
	ParticipantsCount int    `json:"participants_count,omitempty"`
}

func normalizeUsername(s string) string {
	s = strings.TrimSpace(s)
	if ref, ok := parseLink(s); ok && ref.username != "" {
		s = ref.username
	}
	return strings.Trim(strings.TrimPrefix(s, "@"), "/")
}

// ResolveUsername looks up a public username on Telegram.
func (c *Client) ResolveUsername(args ResolveUsernameArguments) (*mcp.ToolResponse, error) {
	username := normalizeUsername(args.Username)
	if username == "" {
		return nil, errors.New("username is empty")
	}

	var rsp ResolveUsernameResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		if err := c.lookups.take(); err != nil {
			return err
		}
		res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
		if err != nil {
			if tgerr.Is(err, "USERNAME_NOT_OCCUPIED", "USERNAME_INVALID") {
				return fmt.Errorf("@%s does not exist", username)
			}
			return fmt.Errorf("resolve @%s: %w", username, err)
		}
		c.peers.Add(res.Users, res.Chats)

		kind, id := peerKindID(res.Peer)
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		if !visible(kind, id) {
			return errors.New("refused: this chat is in TG_BLOCKED_CHATS")
		}

		e := newEntities(res.Users, res.Chats)
		ref, ok := e.chatRef(res.Peer)
		if !ok {
			return errors.New("peer missing in response")
		}
		rsp.ChatRef = ref
		switch v := res.Peer.(type) {
		case *tg.PeerUser:
			if u := e.users[v.UserID]; u != nil {
				rsp.FirstName, rsp.LastName, rsp.Phone, rsp.Bot, rsp.Verified = u.FirstName, u.LastName, u.Phone, u.Bot, u.Verified
			}
		case *tg.PeerChannel:
			if ch := e.channels[v.ChannelID]; ch != nil {
				rsp.ParticipantsCount, _ = ch.GetParticipantsCount()
				rsp.Verified = ch.Verified
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to resolve username: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_common_chats ----

// nolint:lll
type CommonChatsArguments struct {
	User  string `json:"user" jsonschema:"required,description=User: name from tg_dialogs\\, @username or id"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max chats (default 100\\, max 100)"`
	MaxID int64  `json:"max_id,omitempty" jsonschema:"description=Continue after this chat id (next_max_id from the previous page)"`
}

type CommonChatsResponse struct {
	Results   []ChatRef `json:"results"`
	NextMaxID int64     `json:"next_max_id,omitempty"`
}

// GetCommonChats lists groups and channels shared with a user.
func (c *Client) GetCommonChats(args CommonChatsArguments) (*mcp.ToolResponse, error) {
	limit := args.Limit
	if limit <= 0 || limit > 100 {
		limit = 100
	}

	rsp := CommonChatsResponse{Results: []ChatRef{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.resolvePeer(ctx, api, args.User)
		if err != nil {
			return err
		}
		u, ok := inputUser(p)
		if !ok {
			return errors.New("common chats work only for users")
		}
		res, err := api.MessagesGetCommonChats(ctx, &tg.MessagesGetCommonChatsRequest{UserID: u, MaxID: args.MaxID, Limit: limit})
		if err != nil {
			return fmt.Errorf("get common chats: %w", err)
		}

		var chats []tg.ChatClass
		switch v := res.(type) {
		case *tg.MessagesChats:
			chats = v.Chats
		case *tg.MessagesChatsSlice:
			chats = v.Chats
		}
		c.peers.Add(nil, chats)

		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		e := newEntities(nil, chats)
		var lastID int64
		for _, cc := range chats {
			var peer tg.PeerClass
			switch v := cc.(type) {
			case *tg.Chat:
				peer, lastID = &tg.PeerChat{ChatID: v.ID}, v.ID
			case *tg.Channel:
				peer, lastID = &tg.PeerChannel{ChannelID: v.ID}, v.ID
			default:
				continue
			}
			kind, id := peerKindID(peer)
			if !visible(kind, id) {
				continue
			}
			if ref, ok := e.chatRef(peer); ok {
				rsp.Results = append(rsp.Results, ref)
			}
		}
		if len(chats) >= limit {
			rsp.NextMaxID = lastID
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get common chats: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_message_read_by ----

// nolint:lll
type MessageRefArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message id (from tg_dialog)"`
}

type ReadByEntry struct {
	UserID int64  `json:"user_id"`
	Name   string `json:"name,omitempty"`
	Title  string `json:"title,omitempty"`
	ReadAt string `json:"read_at,omitempty"`
}

type ReadByResponse struct {
	Chat      string        `json:"chat"`
	MessageID int           `json:"message_id"`
	ReadBy    []ReadByEntry `json:"read_by"`
	Count     int           `json:"count"`
}

// GetMessageReadBy lists who read an outgoing message (small groups, recent messages).
func (c *Client) GetMessageReadBy(args MessageRefArguments) (*mcp.ToolResponse, error) {
	rsp := ReadByResponse{Chat: args.Chat, MessageID: args.MessageID, ReadBy: []ReadByEntry{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		res, err := api.MessagesGetMessageReadParticipants(ctx, &tg.MessagesGetMessageReadParticipantsRequest{Peer: p, MsgID: args.MessageID})
		switch {
		case tgerr.Is(err, "MSG_TOO_OLD", "CHAT_TOO_BIG"):
			return errors.New("read receipts unavailable: the message is too old, the chat too big, or receipts are disabled")
		case tgerr.Is(err, "CHAT_ADMIN_REQUIRED"):
			return errors.New("read receipts unavailable: admin rights are required")
		case tgerr.Is(err, "PEER_ID_INVALID"):
			return errors.New("read receipts exist only for your messages in small groups, not in channels or private chats")
		case tgerr.Is(err, "USER_NOT_PARTICIPANT"):
			return errors.New("read receipts unavailable: you are not a member of this chat")
		case err != nil:
			return fmt.Errorf("get read receipts: %w", err)
		}

		for _, r := range res {
			entry := ReadByEntry{UserID: r.UserID}
			if r.Date > 0 {
				entry.ReadAt = formatTime(r.Date)
			}
			if peer, ok := c.peers.Get(PeerKindUser, r.UserID); ok {
				entry.Name, entry.Title = peer.Name(), peer.Title
			}
			rsp.ReadBy = append(rsp.ReadBy, entry)
		}
		rsp.Count = len(rsp.ReadBy)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get read receipts: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_message_link ----

// nolint:lll
type MessageLinkArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Channel or supergroup"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message id (from tg_dialog)"`
	Thread    bool   `json:"thread,omitempty" jsonschema:"description=Link that opens the message in its comment thread"`
}

type MessageLinkResponse struct {
	Link string `json:"link"`
	HTML string `json:"html,omitempty"`
}

// GetMessageLink returns the t.me link of a channel or supergroup message.
func (c *Client) GetMessageLink(args MessageLinkArguments) (*mcp.ToolResponse, error) {
	var rsp MessageLinkResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		ch, ok := inputChannel(p)
		if !ok {
			return errors.New("message links exist only for channels and supergroups")
		}
		res, err := api.ChannelsExportMessageLink(ctx, &tg.ChannelsExportMessageLinkRequest{Channel: ch, ID: args.MessageID, Thread: args.Thread})
		if err != nil {
			return fmt.Errorf("export link: %w", err)
		}
		if res.Link == "" {
			return fmt.Errorf("no link for message %d", args.MessageID)
		}
		rsp.Link, rsp.HTML = res.Link, res.HTML
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get message link: %w", err)
	}
	return jsonResponse(rsp)
}
