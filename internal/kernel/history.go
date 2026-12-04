// Reading message history and finding the messages a call produced.

package kernel

import (
	"context"
	"errors"
	"fmt"

	"github.com/gotd/td/tg"
)

// Clamp returns v, or def when v <= 0, capped at max.
func Clamp(v, def, max int) int {
	if v <= 0 {
		v = def
	}
	if v > max {
		v = max
	}
	return v
}

// HistoryQuery is one page request of a chat, or of one forum topic.
type HistoryQuery struct {
	Peer       tg.InputPeerClass
	Topic      int
	OffsetID   int
	OffsetDate int
	AddOffset  int
	Limit      int
	MinID      int
}

func FetchHistory(ctx context.Context, api *tg.Client, q HistoryQuery) (tg.MessagesMessagesClass, error) {
	if q.Topic > 0 {
		return api.MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{
			Peer: q.Peer, MsgID: q.Topic, OffsetID: q.OffsetID, OffsetDate: q.OffsetDate,
			AddOffset: q.AddOffset, Limit: q.Limit, MinID: q.MinID,
		})
	}
	return api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer: q.Peer, OffsetID: q.OffsetID, OffsetDate: q.OffsetDate,
		AddOffset: q.AddOffset, Limit: q.Limit, MinID: q.MinID,
	})
}

// GetMessagesByID fetches messages by id. For users and basic groups message
// ids are shared by all of the account's chats, so the result is checked
// against the requested chat: a message from another chat is never returned.
func GetMessagesByID(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, ids []int) ([]*tg.Message, *Entities, error) {
	in := make([]tg.InputMessageClass, len(ids))
	for i, id := range ids {
		in[i] = &tg.InputMessageID{ID: id}
	}

	var (
		raw tg.MessagesMessagesClass
		err error
	)
	if ch, ok := InputChannel(peer); ok {
		raw, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{Channel: ch, ID: in})
	} else {
		raw, err = api.MessagesGetMessages(ctx, in)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get messages: %w", err)
	}
	msgs, users, chats, _, err := MessagesOf(raw)
	if err != nil {
		return nil, nil, err
	}
	e := NewEntities(users, chats)

	wantKind, wantID := InputPeerKindID(peer)
	_, self := peer.(*tg.InputPeerSelf)
	var out []*tg.Message
	for _, mc := range msgs {
		m, ok := mc.(*tg.Message)
		if !ok {
			continue
		}
		kind, id := PeerKindID(m.PeerID)
		if self {
			if u, ok := e.Users[id]; !ok || kind != PeerKindUser || !u.Self {
				continue
			}
		} else if kind != wantKind || id != wantID {
			continue
		}
		out = append(out, m)
	}
	return out, e, nil
}

// Destructive message tools (phase 3.1). All of them need confirm=true, are
// hidden unless TG_EXPOSED_TOOLS exposes them, and are audit logged.

const MaxHistoryRounds = 50

type ActionResponse struct {
	Done      bool   `json:"done"`
	Chat      string `json:"chat"`
	MessageID int    `json:"message_id,omitempty"`
	Note      string `json:"note,omitempty"`
}

// SentMessageIDs returns the new ids for the given random ids, in order
// (0 where the update did not say).
func SentMessageIDs(u tg.UpdatesClass, randomIDs []int64) []int {
	var list []tg.UpdateClass
	switch v := u.(type) {
	case *tg.Updates:
		list = v.Updates
	case *tg.UpdatesCombined:
		list = v.Updates
	}
	byRandom := map[int64]int{}
	for _, up := range list {
		if m, ok := up.(*tg.UpdateMessageID); ok {
			byRandom[m.RandomID] = m.ID
		}
	}
	out := make([]int, len(randomIDs))
	for i, r := range randomIDs {
		out[i] = byRandom[r]
	}
	return out
}

// OwnMessage fetches a message and refuses it unless this account wrote it.
func OwnMessage(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, id int) (*tg.Message, error) {
	msgs, _, err := GetMessagesByID(ctx, api, peer, []int{id})
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, fmt.Errorf("message %d not found in this chat", id)
	}
	// Saved Messages are not marked outgoing, but they are all yours.
	if _, self := peer.(*tg.InputPeerSelf); !self && !msgs[0].Out {
		return nil, errors.New("refused: only your own messages can be edited")
	}
	return msgs[0], nil
}
