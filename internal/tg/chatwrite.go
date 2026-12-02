package tg

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Chat and topic write tools (phase 2.3). Mute, archive and read only change
// this account's own view; joining is capped; topic changes are visible to
// the group and go through the send policy.

const (
	archiveFolderID = 1
	muteForever     = math.MaxInt32
	maxTopicTitle   = 128
	joinsPerHour    = 5
)

// ---- tg_mute_chat / tg_unmute_chat ----

// nolint:lll
type MuteArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	For  string `json:"for,omitempty" jsonschema:"description=How long: e.g. 1h\\, 8h\\, 2d\\, 7d; empty or forever mutes until unmuted"`
}

// muteUntil turns "8h", "2d" or "forever" into a unix time.
func muteUntil(s string, now time.Time) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "forever" {
		return muteForever, nil
	}
	var d time.Duration
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil {
			return 0, fmt.Errorf("for %q: use e.g. 1h, 8h, 2d or forever", s)
		}
		d = time.Duration(n) * 24 * time.Hour
	} else {
		var err error
		if d, err = time.ParseDuration(s); err != nil {
			return 0, fmt.Errorf("for %q: use e.g. 1h, 8h, 2d or forever", s)
		}
	}
	if d < time.Minute || d > 366*24*time.Hour {
		return 0, errors.New("for: between 1 minute and 1 year, or forever")
	}
	return int(now.Add(d).Unix()), nil
}

type MuteResponse struct {
	Done       bool   `json:"done"`
	Chat       string `json:"chat"`
	MutedUntil string `json:"muted_until,omitempty"`
}

func (c *Client) setMute(chat string, until int) (*mcp.ToolResponse, error) {
	rsp := MuteResponse{Chat: chat}
	switch {
	case until == muteForever:
		rsp.MutedUntil = "forever"
	case until > 0:
		rsp.MutedUntil = formatTime(until)
	}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolveTarget(ctx, api, chat, TierWrite)
		if err != nil {
			return err
		}
		settings := tg.InputPeerNotifySettings{}
		settings.SetMuteUntil(until)
		ok, err := api.AccountUpdateNotifySettings(ctx, &tg.AccountUpdateNotifySettingsRequest{
			Peer: &tg.InputNotifyPeer{Peer: peer}, Settings: settings,
		})
		if err != nil {
			return fmt.Errorf("notify settings: %w", err)
		}
		rsp.Done = ok
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to change notifications: %w", err)
	}
	return jsonResponse(rsp)
}

func (c *Client) MuteChat(args MuteArguments) (*mcp.ToolResponse, error) {
	until, err := muteUntil(args.For, time.Now())
	if err != nil {
		return nil, err
	}
	return c.setMute(args.Chat, until)
}

func (c *Client) UnmuteChat(args ChatArguments) (*mcp.ToolResponse, error) {
	return c.setMute(args.Chat, 0)
}

// ---- tg_archive_chat / tg_unarchive_chat ----

func (c *Client) setFolder(chat string, folder int) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: chat}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolveTarget(ctx, api, chat, TierWrite)
		if err != nil {
			return err
		}
		if _, self := peer.(*tg.InputPeerSelf); self {
			return errors.New("Saved Messages cannot be archived")
		}
		if _, err := api.FoldersEditPeerFolders(ctx, []tg.InputFolderPeer{{Peer: peer, FolderID: folder}}); err != nil {
			return fmt.Errorf("move chat: %w", err)
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to move chat: %w", err)
	}
	return jsonResponse(rsp)
}

func (c *Client) ArchiveChat(args ChatArguments) (*mcp.ToolResponse, error) {
	return c.setFolder(args.Chat, archiveFolderID)
}

func (c *Client) UnarchiveChat(args ChatArguments) (*mcp.ToolResponse, error) {
	return c.setFolder(args.Chat, 0)
}

// ---- tg_subscribe_public_channel ----

// nolint:lll
type SubscribeArguments struct {
	Channel string `json:"channel" jsonschema:"required,description=Public channel or supergroup: @username or t.me/username link (invite links are not accepted)"`
}

type SubscribeResponse struct {
	Joined bool    `json:"joined"`
	Chat   ChatRef `json:"chat"`
}

func (c *Client) SubscribePublicChannel(args SubscribeArguments) (*mcp.ToolResponse, error) {
	name := strings.TrimSpace(args.Channel)
	if strings.Contains(name, "joinchat") || strings.Contains(name, "/+") || strings.HasPrefix(name, "+") {
		return nil, errors.New("invite links are not accepted: give the public @username")
	}
	var rsp SubscribeResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolveTarget(ctx, api, name, TierWrite)
		if err != nil {
			return err
		}
		ch, ok := inputChannel(peer)
		if !ok {
			return errors.New("this is not a channel or supergroup")
		}
		if err := c.joins.take(); err != nil {
			return err
		}
		if _, err := api.ChannelsJoinChannel(ctx, ch); err != nil {
			return fmt.Errorf("join: %w", err)
		}
		rsp.Joined = true
		name, title := c.describeInputPeer(peer)
		rsp.Chat = ChatRef{ChatID: markedID(PeerKindChannel, ch.ChannelID), Name: name, Title: title, Type: "channel"}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to join: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_mark_topic_as_read ----

// nolint:lll
type TopicArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Forum supergroup: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	TopicID int    `json:"topic_id" jsonschema:"required,description=Topic id (from tg_list_topics)"`
}

// forumTopic fetches one topic of a forum.
func forumTopic(ctx context.Context, api *tg.Client, ch tg.InputChannelClass, id int) (*tg.ForumTopic, error) {
	res, err := api.ChannelsGetForumTopicsByID(ctx, &tg.ChannelsGetForumTopicsByIDRequest{Channel: ch, Topics: []int{id}})
	if err != nil {
		return nil, fmt.Errorf("get topic: %w", err)
	}
	for _, tc := range res.Topics {
		if t, ok := tc.(*tg.ForumTopic); ok && t.ID == id {
			return t, nil
		}
	}
	return nil, fmt.Errorf("topic %d not found", id)
}

func (c *Client) MarkTopicAsRead(args TopicArguments) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: args.Chat}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolveTarget(ctx, api, args.Chat, TierWrite)
		if err != nil {
			return err
		}
		ch, ok := inputChannel(peer)
		if !ok {
			return errors.New("topics exist only in supergroups")
		}
		t, err := forumTopic(ctx, api, ch, args.TopicID)
		if err != nil {
			return err
		}
		if t.UnreadCount == 0 {
			rsp.Note = "nothing unread"
		}
		if _, err := api.MessagesReadDiscussion(ctx, &tg.MessagesReadDiscussionRequest{Peer: peer, MsgID: args.TopicID, ReadMaxID: t.TopMessage}); err != nil {
			return fmt.Errorf("read topic: %w", err)
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to mark topic read: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_create_forum_topic / tg_edit_forum_topic / tg_enable_forum_topics ----

func checkTopicTitle(title string) error {
	if t := strings.TrimSpace(title); t == "" || utf8.RuneCountInString(t) > maxTopicTitle {
		return fmt.Errorf("title: 1 to %d characters", maxTopicTitle)
	}
	return nil
}

// nolint:lll
type CreateTopicArguments struct {
	Chat        string `json:"chat" jsonschema:"required,description=Forum supergroup: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Title       string `json:"title" jsonschema:"required,description=Topic title (up to 128 characters)"`
	IconEmojiID string `json:"icon_emoji_id,omitempty" jsonschema:"description=Icon id from tg_list_forum_topic_icons"`
}

type TopicResponse struct {
	Done    bool   `json:"done"`
	Chat    string `json:"chat"`
	TopicID int    `json:"topic_id,omitempty"`
	Note    string `json:"note,omitempty"`
}

func parseEmojiID(s string) (int64, error) {
	if s = strings.TrimSpace(s); s == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("icon_emoji_id %q is not a number", s)
	}
	return id, nil
}

func (c *Client) CreateForumTopic(args CreateTopicArguments) (*mcp.ToolResponse, error) {
	if err := checkTopicTitle(args.Title); err != nil {
		return nil, err
	}
	icon, err := parseEmojiID(args.IconEmojiID)
	if err != nil {
		return nil, err
	}
	rsp := TopicResponse{Chat: args.Chat}
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, textHash("topic:"+args.Title), false, func(peer tg.InputPeerClass) (int, error) {
			ch, ok := inputChannel(peer)
			if !ok {
				return 0, errors.New("topics exist only in supergroups")
			}
			rid, err := randomID()
			if err != nil {
				return 0, err
			}
			req := &tg.ChannelsCreateForumTopicRequest{Channel: ch, Title: strings.TrimSpace(args.Title), RandomID: rid}
			if icon != 0 {
				req.SetIconEmojiID(icon)
			}
			updates, err := api.ChannelsCreateForumTopic(ctx, req)
			if err != nil {
				return 0, fmt.Errorf("create topic: %w", err)
			}
			rsp.Done = true
			// A topic's id is the id of the service message that created it.
			rsp.TopicID = sentMessageID(updates, rid)
			return rsp.TopicID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create topic: %w", err)
	}
	return jsonResponse(rsp)
}

// nolint:lll
type EditTopicArguments struct {
	Chat        string `json:"chat" jsonschema:"required,description=Forum supergroup: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	TopicID     int    `json:"topic_id" jsonschema:"required,description=Topic id (from tg_list_topics)"`
	Title       string `json:"title,omitempty" jsonschema:"description=New title (empty keeps it)"`
	IconEmojiID string `json:"icon_emoji_id,omitempty" jsonschema:"description=New icon id from tg_list_forum_topic_icons"`
	State       string `json:"state,omitempty" jsonschema:"enum=close,enum=reopen,description=Close the topic for new messages or reopen it"`
}

func (c *Client) EditForumTopic(args EditTopicArguments) (*mcp.ToolResponse, error) {
	if args.Title != "" {
		if err := checkTopicTitle(args.Title); err != nil {
			return nil, err
		}
	}
	icon, err := parseEmojiID(args.IconEmojiID)
	if err != nil {
		return nil, err
	}
	state := strings.ToLower(strings.TrimSpace(args.State))
	if state != "" && state != "close" && state != "reopen" {
		return nil, fmt.Errorf("state %q: use close or reopen", args.State)
	}
	if args.Title == "" && icon == 0 && state == "" {
		return nil, errors.New("nothing to change: give title, icon_emoji_id or state")
	}

	rsp := TopicResponse{Chat: args.Chat, TopicID: args.TopicID}
	key := textHash(fmt.Sprintf("topic-edit:%d:%s:%d:%s", args.TopicID, args.Title, icon, state))
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			ch, ok := inputChannel(peer)
			if !ok {
				return 0, errors.New("topics exist only in supergroups")
			}
			// Telegram wants closing or reopening in its own request.
			var reqs []*tg.ChannelsEditForumTopicRequest
			if args.Title != "" || icon != 0 {
				req := &tg.ChannelsEditForumTopicRequest{Channel: ch, TopicID: args.TopicID}
				if args.Title != "" {
					req.SetTitle(strings.TrimSpace(args.Title))
				}
				if icon != 0 {
					req.SetIconEmojiID(icon)
				}
				reqs = append(reqs, req)
			}
			if state != "" {
				req := &tg.ChannelsEditForumTopicRequest{Channel: ch, TopicID: args.TopicID}
				req.SetClosed(state == "close")
				reqs = append(reqs, req)
			}
			changed := false
			for _, req := range reqs {
				if _, err := api.ChannelsEditForumTopic(ctx, req); err != nil {
					if tgerr.Is(err, "TOPIC_NOT_MODIFIED") {
						continue
					}
					return 0, fmt.Errorf("edit topic: %w", err)
				}
				changed = true
			}
			rsp.Done = true
			if !changed {
				rsp.Note = "already like that: nothing changed"
			}
			return args.TopicID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to edit topic: %w", err)
	}
	return jsonResponse(rsp)
}

// nolint:lll
type ForumToggleArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Supergroup you administer: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Disable bool   `json:"disable,omitempty" jsonschema:"description=Turn topics off instead of on"`
}

func (c *Client) EnableForumTopics(args ForumToggleArguments) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: args.Chat}
	key := textHash(fmt.Sprintf("forum:%s:%v", args.Chat, args.Disable))
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			ch, ok := inputChannel(peer)
			if !ok {
				return 0, errors.New("topics exist only in supergroups (a basic group must be upgraded first)")
			}
			if _, err := api.ChannelsToggleForum(ctx, &tg.ChannelsToggleForumRequest{Channel: ch, Enabled: !args.Disable}); err != nil {
				return 0, fmt.Errorf("toggle topics: %w", err)
			}
			rsp.Done = true
			return 0, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to change topics: %w", err)
	}
	return jsonResponse(rsp)
}
