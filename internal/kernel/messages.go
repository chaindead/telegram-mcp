package kernel

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/tg"
)

// Message is the full message shape used by search and export.
type Message struct {
	ID        int    `json:"id"`
	Date      string `json:"date"`
	ChatID    int64  `json:"chat_id,omitempty"`
	Chat      string `json:"chat,omitempty"`
	ChatTitle string `json:"chat_title,omitempty"`
	From      string `json:"from,omitempty"`
	FromTitle string `json:"from_title,omitempty"`
	FromID    int64  `json:"from_id,omitempty"`
	TopicID   int    `json:"topic_id,omitempty"`
	Text      string `json:"text,omitempty"`
	ReplyTo   int    `json:"reply_to,omitempty"`
	Forwarded string `json:"forwarded_from,omitempty"`
	Media     string `json:"media,omitempty"`
	Views     int    `json:"views,omitempty"`
	Forwards  int    `json:"forwards,omitempty"`
	Edited    string `json:"edited,omitempty"`
	Out       bool   `json:"out,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
	Buttons   bool   `json:"has_buttons,omitempty"`

	Reactions []ReactionTotal `json:"reactions,omitempty"`

	Ts int `json:"-"`
}

// ReactionTotal is how many times one reaction was put on a message.
type ReactionTotal struct {
	Reaction string `json:"reaction"`
	Count    int    `json:"count"`
	Mine     bool   `json:"mine,omitempty"`
}

// ReactionString renders a reaction: the emoji, "custom:<document id>" or "paid".
func ReactionString(r tg.ReactionClass) string {
	switch v := r.(type) {
	case *tg.ReactionEmoji:
		return v.Emoticon
	case *tg.ReactionCustomEmoji:
		return "custom:" + strconv.FormatInt(v.DocumentID, 10)
	case *tg.ReactionPaid:
		return "paid"
	}
	return ""
}

func ReactionTotals(m *tg.Message) []ReactionTotal {
	r, ok := m.GetReactions()
	if !ok {
		return nil
	}
	var out []ReactionTotal
	for _, rc := range r.Results {
		out = append(out, ReactionTotal{Reaction: ReactionString(rc.Reaction), Count: rc.Count, Mine: rc.ChosenOrder > 0})
	}
	return out
}

// Entities indexes users and chats from an API response by id.
type Entities struct {
	Users    map[int64]*tg.User
	Chats    map[int64]*tg.Chat
	Channels map[int64]*tg.Channel
}

func NewEntities(users []tg.UserClass, chats []tg.ChatClass) *Entities {
	e := &Entities{
		Users:    make(map[int64]*tg.User),
		Chats:    make(map[int64]*tg.Chat),
		Channels: make(map[int64]*tg.Channel),
	}
	for _, u := range users {
		if v, ok := u.(*tg.User); ok {
			e.Users[v.ID] = v
		}
	}
	for _, c := range chats {
		switch v := c.(type) {
		case *tg.Chat:
			e.Chats[v.ID] = v
		case *tg.Channel:
			e.Channels[v.ID] = v
		}
	}
	return e
}

// Describe returns the tool name and display title of a peer.
func (e *Entities) Describe(p tg.PeerClass) (name, title string) {
	switch v := p.(type) {
	case *tg.PeerUser:
		if u, ok := e.Users[v.UserID]; ok {
			return GetUsername(u), GetTitle(u)
		}
	case *tg.PeerChat:
		if c, ok := e.Chats[v.ChatID]; ok {
			return GetUsername(c), c.Title
		}
		return fmt.Sprintf("cht[%d]", v.ChatID), ""
	case *tg.PeerChannel:
		if c, ok := e.Channels[v.ChannelID]; ok {
			return GetUsername(c), c.Title
		}
	}
	return "", ""
}

// inputPeer returns an InputPeer with access hash for a peer in the response.
func (e *Entities) inputPeer(p tg.PeerClass) tg.InputPeerClass {
	switch v := p.(type) {
	case *tg.PeerUser:
		if u, ok := e.Users[v.UserID]; ok {
			return &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
		}
	case *tg.PeerChat:
		return &tg.InputPeerChat{ChatID: v.ChatID}
	case *tg.PeerChannel:
		if c, ok := e.Channels[v.ChannelID]; ok {
			return &tg.InputPeerChannel{ChannelID: c.ID, AccessHash: c.AccessHash}
		}
	}
	return &tg.InputPeerEmpty{}
}

func FormatTime(unix int) string {
	return time.Unix(int64(unix), 0).Format(time.DateTime)
}

// Convert builds a Message; withChat adds the chat the message belongs to
// (needed for results spanning several chats).
func (e *Entities) Convert(m *tg.Message, withChat bool) Message {
	kind, id := PeerKindID(m.PeerID)
	out := Message{
		ID:        m.ID,
		Date:      FormatTime(m.Date),
		ChatID:    MarkedID(kind, id),
		Text:      m.Message,
		Out:       m.Out,
		Pinned:    m.Pinned,
		Reactions: ReactionTotals(m),
		Ts:        m.Date,
	}
	switch m.ReplyMarkup.(type) {
	case *tg.ReplyInlineMarkup, *tg.ReplyKeyboardMarkup:
		out.Buttons = true
	}

	if withChat {
		out.Chat, out.ChatTitle = e.Describe(m.PeerID)
	}

	from := m.FromID
	if from == nil {
		from = m.PeerID
	}
	out.From, out.FromTitle = e.Describe(from)
	fromKind, fromID := PeerKindID(from)
	out.FromID = MarkedID(fromKind, fromID)
	if m.PostAuthor != "" {
		out.FromTitle = m.PostAuthor
	}

	if r, ok := m.ReplyTo.(*tg.MessageReplyHeader); ok {
		out.ReplyTo = r.ReplyToMsgID
		// In forums the header also carries the topic: reply_to_top_id when
		// the message answers another one, reply_to_msg_id otherwise.
		if r.ForumTopic {
			if r.ReplyToTopID != 0 {
				out.TopicID = r.ReplyToTopID
			} else {
				out.TopicID, out.ReplyTo = r.ReplyToMsgID, 0
			}
		}
	}

	if fwd, ok := m.GetFwdFrom(); ok {
		switch {
		case fwd.FromName != "":
			out.Forwarded = fwd.FromName
		case fwd.FromID != nil:
			name, title := e.Describe(fwd.FromID)
			out.Forwarded = title
			if out.Forwarded == "" {
				out.Forwarded = name
			}
		}
		if out.Forwarded == "" {
			out.Forwarded = "hidden"
		}
	}

	out.Media = MediaType(m.Media)
	out.Views, _ = m.GetViews()
	out.Forwards, _ = m.GetForwards()
	if d, ok := m.GetEditDate(); ok {
		out.Edited = FormatTime(d)
	}

	return out
}

func MediaType(m tg.MessageMediaClass) string {
	switch v := m.(type) {
	case nil, *tg.MessageMediaEmpty:
		return ""
	case *tg.MessageMediaPhoto:
		return "photo"
	case *tg.MessageMediaWebPage:
		return "link"
	case *tg.MessageMediaPoll:
		return "poll"
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive, *tg.MessageMediaVenue:
		return "location"
	case *tg.MessageMediaContact:
		return "contact"
	case *tg.MessageMediaDice:
		return "dice"
	case *tg.MessageMediaStory:
		return "story"
	case *tg.MessageMediaDocument:
		doc, ok := v.Document.(*tg.Document)
		if !ok {
			return "file"
		}
		kind, name := "file", ""
		for _, a := range doc.Attributes {
			switch attr := a.(type) {
			case *tg.DocumentAttributeVideo:
				if attr.RoundMessage {
					kind = "video_message"
				} else if kind == "file" {
					kind = "video"
				}
			case *tg.DocumentAttributeAudio:
				if attr.Voice {
					kind = "voice"
				} else {
					kind = "audio"
				}
			case *tg.DocumentAttributeSticker:
				kind = "sticker"
			case *tg.DocumentAttributeAnimated:
				kind = "gif"
			case *tg.DocumentAttributeFilename:
				name = attr.FileName
			}
		}
		if kind == "file" && name != "" {
			return "file: " + name
		}
		return kind
	default:
		return "other"
	}
}

// ParseTimeArg accepts "YYYY-MM-DD", "YYYY-MM-DD HH:MM", RFC3339 or a
// duration back from now: "30m", "24h", "7d", "2w".
func ParseTimeArg(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}

	if n := len(s); n >= 2 {
		if v, err := strconv.Atoi(s[:n-1]); err == nil && v >= 0 {
			switch s[n-1] {
			case 'm':
				return now.Add(-time.Duration(v) * time.Minute), nil
			case 'h':
				return now.Add(-time.Duration(v) * time.Hour), nil
			case 'd':
				return now.AddDate(0, 0, -v), nil
			case 'w':
				return now.AddDate(0, 0, -7*v), nil
			}
		}
	}

	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04", time.DateOnly} {
		var (
			t   time.Time
			err error
		)
		if layout == time.RFC3339 {
			t, err = time.Parse(layout, s)
		} else {
			t, err = time.ParseInLocation(layout, s, time.Local)
		}
		if err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("invalid time %q: use YYYY-MM-DD, \"YYYY-MM-DD HH:MM\", RFC3339 or 30m/24h/7d/2w", s)
}

// MessagesOf unpacks any messages.Messages variant.
func MessagesOf(raw tg.MessagesMessagesClass) (msgs []tg.MessageClass, users []tg.UserClass, chats []tg.ChatClass, nextRate int, err error) {
	switch v := raw.(type) {
	case *tg.MessagesMessages:
		return v.Messages, v.Users, v.Chats, 0, nil
	case *tg.MessagesMessagesSlice:
		return v.Messages, v.Users, v.Chats, v.NextRate, nil
	case *tg.MessagesChannelMessages:
		return v.Messages, v.Users, v.Chats, 0, nil
	case *tg.MessagesMessagesNotModified:
		return nil, nil, nil, 0, nil
	default:
		return nil, nil, nil, 0, fmt.Errorf("unexpected messages type %T", raw)
	}
}
