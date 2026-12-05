package messaging

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

const (
	defaultSearchLimit = 50
	maxSearchLimit     = 100
)

// nolint:lll
type SearchArguments struct {
	Query  string `json:"query,omitempty" jsonschema:"description=Text to search for. May be empty inside one chat when filtering by sender or media type"`
	Chat   string `json:"chat,omitempty" jsonschema:"description=Search only in this dialog (name from tg_dialogs or \"me\"). Empty: search all chats"`
	From   string `json:"from,omitempty" jsonschema:"description=Only messages from this sender (needs chat)"`
	Scope  string `json:"scope,omitempty" jsonschema:"enum=all,enum=users,enum=groups,enum=channels,description=Kind of chats for a search across all chats (default all)"`
	Topic  int    `json:"topic_id,omitempty" jsonschema:"description=Only this forum topic (needs chat; id from tg_list_topics)"`
	Type   string `json:"type,omitempty" jsonschema:"enum=any,enum=photo,enum=video,enum=photo_video,enum=document,enum=link,enum=gif,enum=voice,enum=music,enum=pinned,enum=mentions,description=Only messages with this kind of content"`
	Since  string `json:"since,omitempty" jsonschema:"description=From this time: YYYY-MM-DD\\, 'YYYY-MM-DD HH:MM'\\, RFC3339 or 30m/24h/7d/2w back from now"`
	Until  string `json:"until,omitempty" jsonschema:"description=Up to this time (same formats; a bare date includes that whole day)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"description=Results per page (default 50\\, max 100)"`
	Offset string `json:"offset,omitempty" jsonschema:"description=Continuation token from the previous page"`
}

type SearchResponse struct {
	Messages []kernel.Message `json:"messages"`
	Total    int              `json:"total,omitempty"`
	Offset   string           `json:"offset,omitempty"`
}

// nolint:lll
type SearchChatsArguments struct {
	Query string `json:"query" jsonschema:"required,description=Name or username to look for (at least 2 characters)"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max results (default 20\\, max 50)"`
}

type FoundChat struct {
	Name         string `json:"name"`
	Title        string `json:"title"`
	Type         string `json:"type"`
	Participants int    `json:"participants,omitempty"`
	Mine         bool   `json:"mine,omitempty"`
}

type SearchChatsResponse struct {
	Chats []FoundChat `json:"chats"`
}

func searchFilter(kind string) (tg.MessagesFilterClass, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "any":
		return &tg.InputMessagesFilterEmpty{}, nil
	case "photo":
		return &tg.InputMessagesFilterPhotos{}, nil
	case "video":
		return &tg.InputMessagesFilterVideo{}, nil
	case "photo_video":
		return &tg.InputMessagesFilterPhotoVideo{}, nil
	case "document":
		return &tg.InputMessagesFilterDocument{}, nil
	case "link":
		return &tg.InputMessagesFilterURL{}, nil
	case "gif":
		return &tg.InputMessagesFilterGif{}, nil
	case "voice":
		return &tg.InputMessagesFilterVoice{}, nil
	case "music":
		return &tg.InputMessagesFilterMusic{}, nil
	case "pinned":
		return &tg.InputMessagesFilterPinned{}, nil
	case "mentions":
		return &tg.InputMessagesFilterMyMentions{}, nil
	}
	return nil, fmt.Errorf("unknown type %q", kind)
}

// parseRange parses since/until; a bare date in until covers that whole day.
func parseRange(since, until string, now time.Time) (from, to time.Time, err error) {
	if from, err = kernel.ParseTimeArg(since, now); err != nil {
		return
	}
	if to, err = kernel.ParseTimeArg(until, now); err != nil {
		return
	}
	if len(strings.TrimSpace(until)) == len(time.DateOnly) && !to.IsZero() {
		to = to.AddDate(0, 0, 1).Add(-time.Second)
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		err = errors.New("until is before since")
	}
	return
}

func unixOrZero(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return int(t.Unix())
}

// Search finds messages across all chats or in one chat.
func (c *Module) Search(args SearchArguments) (*mcp.ToolResponse, error) {
	filter, err := searchFilter(args.Type)
	if err != nil {
		return nil, err
	}
	from, to, err := parseRange(args.Since, args.Until, time.Now())
	if err != nil {
		return nil, err
	}
	limit := args.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}
	if args.Chat == "" {
		if strings.TrimSpace(args.Query) == "" {
			return nil, errors.New("query is required when searching all chats")
		}
		if args.From != "" {
			return nil, errors.New("from works only together with chat")
		}
		if args.Topic != 0 {
			return nil, errors.New("topic_id works only together with chat")
		}
	}

	rsp := SearchResponse{Messages: []kernel.Message{}}
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var raw tg.MessagesMessagesClass

		if args.Chat != "" {
			peer, err := c.ResolvePeer(ctx, api, args.Chat)
			if err != nil {
				return err
			}
			req := &tg.MessagesSearchRequest{
				Peer:    peer,
				Q:       args.Query,
				Filter:  filter,
				MinDate: unixOrZero(from),
				MaxDate: unixOrZero(to),
				Limit:   limit,
			}
			if args.Topic > 0 {
				req.SetTopMsgID(args.Topic)
			}
			if args.From != "" {
				sender, err := c.ResolvePeer(ctx, api, args.From)
				if err != nil {
					return fmt.Errorf("from: %w", err)
				}
				req.SetFromID(sender)
			}
			if args.Offset != "" {
				id, err := strconv.Atoi(strings.TrimPrefix(args.Offset, "c|"))
				if err != nil {
					return fmt.Errorf("invalid offset %q", args.Offset)
				}
				req.OffsetID = id
			}
			if raw, err = api.MessagesSearch(ctx, req); err != nil {
				return fmt.Errorf("search: %w", err)
			}
		} else {
			req := &tg.MessagesSearchGlobalRequest{
				Q:          args.Query,
				Filter:     filter,
				MinDate:    unixOrZero(from),
				MaxDate:    unixOrZero(to),
				OffsetPeer: &tg.InputPeerEmpty{},
				Limit:      limit,
			}
			switch strings.ToLower(args.Scope) {
			case "", "all":
			case "users":
				req.SetUsersOnly(true)
			case "groups":
				req.SetGroupsOnly(true)
			case "channels":
				req.SetBroadcastsOnly(true)
			default:
				return fmt.Errorf("unknown scope %q", args.Scope)
			}
			if args.Offset != "" {
				parts := strings.SplitN(args.Offset, "|", 4)
				if len(parts) != 4 || parts[0] != "g" {
					return fmt.Errorf("invalid offset %q", args.Offset)
				}
				rate, err1 := strconv.Atoi(parts[1])
				id, err2 := strconv.Atoi(parts[3])
				if err1 != nil || err2 != nil {
					return fmt.Errorf("invalid offset %q", args.Offset)
				}
				peer, err := c.ResolvePeerRaw(ctx, api, parts[2])
				if err != nil {
					return fmt.Errorf("offset peer: %w", err)
				}
				req.OffsetRate, req.OffsetPeer, req.OffsetID = rate, peer, id
			}
			var err error
			if raw, err = api.MessagesSearchGlobal(ctx, req); err != nil {
				return fmt.Errorf("search: %w", err)
			}
		}

		msgs, users, chats, nextRate, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		if s, ok := raw.(*tg.MessagesMessagesSlice); ok {
			rsp.Total = s.Count
		}
		if s, ok := raw.(*tg.MessagesChannelMessages); ok {
			rsp.Total = s.Count
		}

		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}

		e := kernel.NewEntities(users, chats)
		var last *tg.Message
		for _, mc := range msgs {
			m, ok := mc.(*tg.Message)
			if !ok {
				continue
			}
			last = m
			if kind, id := kernel.PeerKindID(m.PeerID); !visible(kind, id) {
				continue
			}
			rsp.Messages = append(rsp.Messages, e.Convert(m, args.Chat == ""))
		}

		if last != nil && len(msgs) >= limit {
			if args.Chat != "" {
				rsp.Offset = "c|" + strconv.Itoa(last.ID)
			} else if name, _ := e.Describe(last.PeerID); name != "" {
				rate := nextRate
				if rate == 0 {
					rate = last.Date
				}
				rsp.Offset = fmt.Sprintf("g|%d|%s|%d", rate, name, last.ID)
			}
		}
		if rsp.Total <= len(rsp.Messages) && rsp.Offset == "" {
			rsp.Total = 0
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to search: %w", err)
	}

	return kernel.JSONResponse(rsp)
}

// SearchChats finds public chats, channels and users by name, plus matches among the user's own chats.
func (c *Module) SearchChats(args SearchChatsArguments) (*mcp.ToolResponse, error) {
	q := strings.TrimSpace(args.Query)
	if len([]rune(q)) < 2 {
		return nil, errors.New("query must be at least 2 characters")
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	rsp := SearchChatsResponse{Chats: []FoundChat{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		found, err := api.ContactsSearch(ctx, &tg.ContactsSearchRequest{Q: q, Limit: limit})
		if err != nil {
			return fmt.Errorf("search chats: %w", err)
		}
		c.Peers.Add(found.Users, found.Chats)
		e := kernel.NewEntities(found.Users, found.Chats)

		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}

		add := func(peers []tg.PeerClass, mine bool) {
			for _, p := range peers {
				if kind, id := kernel.PeerKindID(p); !visible(kind, id) {
					continue
				}
				fc := FoundChat{Mine: mine}
				fc.Name, fc.Title = e.Describe(p)
				switch v := p.(type) {
				case *tg.PeerUser:
					fc.Type = "user"
					if u, ok := e.Users[v.UserID]; ok && u.Bot {
						fc.Type = "bot"
					}
				case *tg.PeerChat:
					fc.Type = "group"
				case *tg.PeerChannel:
					fc.Type = "channel"
					if ch, ok := e.Channels[v.ChannelID]; ok {
						if ch.Megagroup {
							fc.Type = "group"
						}
						fc.Participants, _ = ch.GetParticipantsCount()
					}
				}
				if fc.Name != "" {
					rsp.Chats = append(rsp.Chats, fc)
				}
			}
		}
		add(found.MyResults, true)
		add(found.Results, false)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to search chats: %w", err)
	}

	return kernel.JSONResponse(rsp)
}
