package realtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/rs/zerolog/log"
)

// Events (phase 4). With TG_EVENTS=1 the server keeps its connection open,
// receives Telegram updates and records new messages in a bounded in-memory
// log. Only ids, senders and flags are kept, never message text, and nothing
// is written to disk. Broadcast channels and blocked chats are not recorded.

const (
	DefaultEventLogSize = 2000
	maxEventWait        = 50 * time.Second
	maxEventsPerCall    = 500
	eventsReconnect     = 30 * time.Second
)

// Event is one new message seen by the account.
type Event struct {
	Seq        int64  `json:"seq"`
	ChatID     int64  `json:"chat_id"`
	ChatType   string `json:"chat_type"`
	MessageID  int    `json:"message_id"`
	SenderID   int64  `json:"sender_id,omitempty"`
	SenderName string `json:"sender_name,omitempty"`
	SenderBot  bool   `json:"sender_bot,omitempty"`
	Out        bool   `json:"out,omitempty"`
	Addressed  bool   `json:"addressed,omitempty"`
	Topic      int    `json:"topic,omitempty"`
	ReplyTo    int    `json:"reply_to,omitempty"`
	Service    bool   `json:"service,omitempty"`
	Date       string `json:"date"`
}

// eventLog is a ring of recent events with a sequence number per process.
type eventLog struct {
	mu   sync.Mutex
	size int
	buf  []Event
	head int64 // seq of the newest event; 0 before the first
	boot string
	wake chan struct{}
	// onMessage is called for every recorded incoming event (bursts, phase 4.2).
	onMessage func(Event)
}

func newEventLog(size int) *eventLog {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return &eventLog{size: size, boot: hex.EncodeToString(b[:]), wake: make(chan struct{})}
}

func (l *eventLog) add(e Event) {
	l.mu.Lock()
	l.head++
	e.Seq = l.head
	if l.size > 0 {
		l.buf = append(l.buf, e)
		if len(l.buf) > l.size {
			l.buf = append(l.buf[:0:0], l.buf[len(l.buf)-l.size:]...)
		}
	}
	close(l.wake)
	l.wake = make(chan struct{})
	hook := l.onMessage
	l.mu.Unlock()
	if hook != nil {
		hook(e)
	}
}

type EventsResponse struct {
	Boot    string  `json:"boot"`
	LastSeq int64   `json:"last_seq"`
	Gap     bool    `json:"gap"`
	Reset   bool    `json:"reset,omitempty"`
	Events  []Event `json:"events"`
}

// read returns the events after afterSeq (optionally of one chat), whether
// some were lost from the ring, and the channel that closes on the next add.
func (l *eventLog) read(afterSeq int64, boot string, chatID int64, limit int) (EventsResponse, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rsp := EventsResponse{Boot: l.boot, LastSeq: l.head, Events: []Event{}}
	if (boot != "" && boot != l.boot) || afterSeq > l.head {
		rsp.Reset, rsp.Gap = true, true
		return rsp, l.wake
	}
	if len(l.buf) > 0 && afterSeq+1 < l.buf[0].Seq && afterSeq < l.head {
		rsp.Gap = true
	}
	for _, e := range l.buf {
		if e.Seq <= afterSeq || (chatID != 0 && e.ChatID != chatID) {
			continue
		}
		rsp.Events = append(rsp.Events, e)
		if len(rsp.Events) == limit {
			rsp.LastSeq = e.Seq
			break
		}
	}
	return rsp, l.wake
}

// wait blocks until there are events after afterSeq, a gap, or the timeout.
func (l *eventLog) wait(ctx context.Context, afterSeq int64, boot string, chatID int64, limit int, timeout time.Duration) EventsResponse {
	if afterSeq < 0 {
		l.mu.Lock()
		afterSeq, boot = l.head, l.boot
		l.mu.Unlock()
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		rsp, wake := l.read(afterSeq, boot, chatID, limit)
		if len(rsp.Events) > 0 || rsp.Gap {
			return rsp
		}
		select {
		case <-wake:
		case <-timer.C:
			return rsp
		case <-ctx.Done():
			return rsp
		}
	}
}

// EnableEvents turns on update handling with an event log of the given size
// (0 keeps the connection and updates but records nothing). Call before the
// first connection.
func (c *Module) EnableEvents(size int) {
	if size < 0 {
		size = DefaultEventLogSize
	}
	c.events = newEventLog(size)
	d := tg.NewUpdateDispatcher()
	d.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		c.recordMessage(ctx, e, u.Message)
		return nil
	})
	d.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewChannelMessage) error {
		c.recordMessage(ctx, e, u.Message)
		return nil
	})
	c.Updates = updates.New(updates.Config{Handler: d})
	c.bursts = newBurstTracker()
	if c.feed == nil {
		c.feed = &incomingFeed{}
	}
	c.events.onMessage = func(ev Event) {
		username := ""
		if p, ok := c.Peers.Get(kernel.PeerKindUser, ev.SenderID); ok {
			username = p.Username
		}
		c.bursts.add(ev, username)
	}
}

// KeepConnected opens the connection now and reopens it when it drops, so
// updates keep arriving while no tool is called. It returns when ctx ends.
func (c *Module) KeepConnected(ctx context.Context) {
	for {
		if _, _, err := c.Connect(); err != nil {
			log.Warn().Err(err).Msg("Events: connection failed, retrying")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(eventsReconnect):
		}
	}
}

func entitiesOf(e tg.Entities) (*kernel.Entities, []tg.UserClass, []tg.ChatClass) {
	users := make([]tg.UserClass, 0, len(e.Users))
	for _, u := range e.Users {
		users = append(users, u)
	}
	chats := make([]tg.ChatClass, 0, len(e.Chats)+len(e.Channels))
	for _, ch := range e.Chats {
		chats = append(chats, ch)
	}
	for _, ch := range e.Channels {
		chats = append(chats, ch)
	}
	return kernel.NewEntities(users, chats), users, chats
}

// recordMessage turns a new message update into an event.
func (c *Module) recordMessage(ctx context.Context, ents tg.Entities, mc tg.MessageClass) {
	if c.events == nil {
		return
	}
	var (
		peer    tg.PeerClass
		service bool
		msg     *tg.Message
		date    int
		out     bool
	)
	switch m := mc.(type) {
	case *tg.Message:
		msg, peer, date, out = m, m.PeerID, m.Date, m.Out
	case *tg.MessageService:
		peer, date, out, service = m.PeerID, m.Date, m.Out, true
		msg = &tg.Message{ID: m.ID, PeerID: m.PeerID, FromID: m.FromID, Date: m.Date, Out: m.Out, ReplyTo: m.ReplyTo}
	default:
		return
	}

	e, users, chats := entitiesOf(ents)
	kind, id := kernel.PeerKindID(peer)
	ev := Event{ChatID: kernel.MarkedID(kind, id), MessageID: msg.ID, Out: out, Service: service, Date: time.Unix(int64(date), 0).UTC().Format(time.RFC3339)}
	switch kind {
	case kernel.PeerKindUser:
		ev.ChatType = "private"
		// Saved Messages: everything there is yours.
		if u, ok := ents.Users[id]; ok && u.Self {
			ev.Out = true
		}
	case kernel.PeerKindChat:
		ev.ChatType = "group"
	case kernel.PeerKindChannel:
		ch, ok := ents.Channels[id]
		if !ok || ch.Broadcast {
			// Channel posts are not conversations; unknown channels are skipped too.
			return
		}
		ev.ChatType = "supergroup"
	default:
		return
	}

	// Blocked chats are never recorded; if the lists cannot be checked, fail closed.
	visible, err := c.VisibleFunc(ctx, c.CurrentAPI())
	if err != nil || !visible(kind, id) {
		return
	}

	conv := e.Convert(msg, false)
	ev.Topic, ev.ReplyTo = conv.TopicID, conv.ReplyTo
	if fk, fid := kernel.PeerKindID(msg.FromID); fk == kernel.PeerKindUser {
		ev.SenderID = fid
	} else if kind == kernel.PeerKindUser && !out {
		ev.SenderID = id
	}
	if u, ok := ents.Users[ev.SenderID]; ok {
		ev.SenderName, ev.SenderBot = kernel.Truncate(kernel.GetTitle(u), 64), u.Bot
	}
	ev.Addressed = !out && (kind == kernel.PeerKindUser || msg.Mentioned)
	c.Peers.Add(users, chats)
	c.events.add(ev)
}

// ---- tg_wait_for_events ----

// nolint:lll
type WaitEventsArguments struct {
	Chat     string `json:"chat,omitempty" jsonschema:"description=Only events of this chat (name\\, @username\\, alias or marked id)"`
	AfterSeq int64  `json:"after_seq,omitempty" jsonschema:"description=Last seq you have seen (0 = everything still in the log; -1 = only new ones from now)"`
	Boot     string `json:"boot,omitempty" jsonschema:"description=boot from the previous result; a different one means the server restarted (reset)"`
	Timeout  int    `json:"timeout,omitempty" jsonschema:"description=Seconds to wait when nothing is there yet (default 50\\, max 50)"`
	Limit    int    `json:"limit,omitempty" jsonschema:"description=Max events (default 100\\, max 500)"`
}

func (c *Module) WaitForEvents(args WaitEventsArguments) (*mcp.ToolResponse, error) {
	if c.events == nil {
		return nil, errors.New("events are off: start the server with TG_EVENTS=1")
	}
	timeout := time.Duration(kernel.Clamp(args.Timeout, int(maxEventWait/time.Second), int(maxEventWait/time.Second))) * time.Second
	if args.Timeout == 0 {
		timeout = maxEventWait
	}
	limit := kernel.Clamp(args.Limit, 100, maxEventsPerCall)

	var chatID int64
	if args.Chat != "" {
		err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
			p, err := c.ResolvePeer(ctx, api, args.Chat)
			if err != nil {
				return err
			}
			kind, id := kernel.InputPeerKindID(p)
			if _, self := p.(*tg.InputPeerSelf); self {
				return errors.New("Saved Messages are not part of the event log")
			}
			chatID = kernel.MarkedID(kind, id)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to resolve chat: %w", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout+time.Second)
	defer cancel()
	return kernel.JSONResponse(c.events.wait(ctx, args.AfterSeq, args.Boot, chatID, limit, timeout))
}

// ---- tg_get_messages_after ----

// nolint:lll
type MessagesAfterArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, alias\\, marked id or me"`
	AfterID int    `json:"after_id,omitempty" jsonschema:"description=Only messages with a higher id (exclusive). Empty: the latest messages"`
	Limit   int    `json:"limit,omitempty" jsonschema:"description=Max messages (default 50\\, max 100)"`
}

type MessagesAfterResponse struct {
	ChatID      int64            `json:"chat_id"`
	Messages    []kernel.Message `json:"messages"`
	HasMore     bool             `json:"has_more"`
	NextAfterID int              `json:"next_after_id,omitempty"`
}

// GetMessagesAfter returns messages newer than after_id, oldest first, so a
// caller can catch up after events or a gap.
func (c *Module) GetMessagesAfter(args MessagesAfterArguments) (*mcp.ToolResponse, error) {
	if args.AfterID < 0 {
		return nil, errors.New("after_id must not be negative")
	}
	limit := kernel.Clamp(args.Limit, 50, 100)
	rsp := MessagesAfterResponse{Messages: []kernel.Message{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		kind, id := kernel.InputPeerKindID(peer)
		rsp.ChatID = kernel.MarkedID(kind, id)
		q := kernel.HistoryQuery{Peer: peer, Limit: limit}
		if args.AfterID > 0 {
			// Page upwards from after_id: offset just above it, shifted back by limit.
			q.OffsetID, q.AddOffset, q.MinID = args.AfterID+1, -limit, args.AfterID
		}
		raw, err := kernel.FetchHistory(ctx, api, q)
		if err != nil {
			return fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)
		for i := len(msgs) - 1; i >= 0; i-- {
			if m, ok := msgs[i].(*tg.Message); ok && m.ID > args.AfterID {
				rsp.Messages = append(rsp.Messages, e.Convert(m, false))
				if m.ID > rsp.NextAfterID {
					rsp.NextAfterID = m.ID
				}
			}
		}
		rsp.HasMore = len(msgs) >= limit
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
