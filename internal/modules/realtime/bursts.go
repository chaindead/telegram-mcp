package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/rs/zerolog/log"
)

// Bursts and the incoming feed (phase 4.2). Incoming private messages from
// people (not bots, not yourself) are grouped per chat into a "burst" until
// the chat has been quiet for a while ("settled"). Only counts, ids and the
// sender's name are kept, never text.

const (
	defaultSettle = 6 * time.Second
	maxSettleWait = 50 * time.Second
)

type burst struct {
	ChatID   int64
	Name     string
	Username string
	Count    int
	FirstID  int
	LastID   int
	first    time.Time
	last     time.Time
}

type burstTracker struct {
	mu      sync.Mutex
	pending map[int64]*burst
	wake    chan struct{}
	now     func() time.Time
}

func newBurstTracker() *burstTracker {
	return &burstTracker{pending: map[int64]*burst{}, wake: make(chan struct{}), now: time.Now}
}

func (b *burstTracker) add(ev Event, username string) {
	if ev.ChatType != "private" || ev.Out || ev.SenderBot || ev.Service {
		return
	}
	b.mu.Lock()
	now := b.now()
	p, ok := b.pending[ev.ChatID]
	if !ok {
		p = &burst{ChatID: ev.ChatID, FirstID: ev.MessageID, LastID: ev.MessageID, first: now}
		b.pending[ev.ChatID] = p
	}
	p.Count++
	p.last = now
	p.Name, p.Username = ev.SenderName, username
	// Updates can arrive out of order: keep the id range.
	if ev.MessageID < p.FirstID {
		p.FirstID = ev.MessageID
	}
	if ev.MessageID > p.LastID {
		p.LastID = ev.MessageID
	}
	close(b.wake)
	b.wake = make(chan struct{})
	b.mu.Unlock()
}

type PendingChat struct {
	ChatID        int64  `json:"chat_id"`
	Name          string `json:"name,omitempty"`
	Username      string `json:"username,omitempty"`
	Count         int    `json:"count"`
	LastMessageID int    `json:"last_message_id"`
}

// peek lists pending chats (all, or one) without taking them.
func (b *burstTracker) peek(chatID int64) ([]PendingChat, <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []PendingChat{}
	for _, p := range b.pending {
		if chatID == 0 || p.ChatID == chatID {
			out = append(out, PendingChat{ChatID: p.ChatID, Name: p.Name, Username: p.Username, Count: p.Count, LastMessageID: p.LastID})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ChatID < out[j].ChatID })
	return out, b.wake
}

// popSettled takes the burst that has been quiet for settle the longest.
// Otherwise it says how long until the soonest one settles (0 = none pending).
func (b *burstTracker) popSettled(chatID int64, settle time.Duration) (*burst, time.Duration, <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	var ready *burst
	var soonest time.Duration
	for _, p := range b.pending {
		if chatID != 0 && p.ChatID != chatID {
			continue
		}
		quiet := now.Sub(p.last)
		if quiet >= settle {
			if ready == nil || p.last.Before(ready.last) {
				ready = p
			}
			continue
		}
		if left := settle - quiet; soonest == 0 || left < soonest {
			soonest = left
		}
	}
	if ready != nil {
		delete(b.pending, ready.ChatID)
	}
	return ready, soonest, b.wake
}

// waitSettled blocks until a burst settles or maxWait passes.
func (b *burstTracker) waitSettled(ctx context.Context, chatID int64, settle, maxWait time.Duration) *burst {
	deadline := time.NewTimer(maxWait)
	defer deadline.Stop()
	for {
		ready, soonest, wake := b.popSettled(chatID, settle)
		if ready != nil {
			return ready
		}
		var (
			tick  <-chan time.Time
			timer *time.Timer
		)
		if soonest > 0 {
			timer = time.NewTimer(soonest)
			tick = timer.C
		}
		select {
		case <-wake:
		case <-tick:
		case <-deadline.C:
			return nil
		case <-ctx.Done():
			return nil
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

type BurstSummary struct {
	Event          bool    `json:"event"`
	ChatID         int64   `json:"chat_id,omitempty"`
	Name           string  `json:"name,omitempty"`
	Username       string  `json:"username,omitempty"`
	MessageCount   int     `json:"message_count,omitempty"`
	FirstMessageID int     `json:"first_message_id,omitempty"`
	LastMessageID  int     `json:"last_message_id,omitempty"`
	BurstSeconds   float64 `json:"burst_seconds,omitempty"`
	Reason         string  `json:"reason,omitempty"`
}

func summary(p *burst) BurstSummary {
	return BurstSummary{Event: true, ChatID: p.ChatID, Name: p.Name, Username: p.Username, MessageCount: p.Count,
		FirstMessageID: p.FirstID, LastMessageID: p.LastID, BurstSeconds: p.last.Sub(p.first).Round(100 * time.Millisecond).Seconds()}
}

// eventChat resolves an optional chat argument to a marked id.
func (c *Module) eventChat(chat string) (int64, error) {
	if chat == "" {
		return 0, nil
	}
	var id int64
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, err := c.ResolvePeer(ctx, api, chat)
		if err != nil {
			return err
		}
		kind, pid := kernel.InputPeerKindID(p)
		id = kernel.MarkedID(kind, pid)
		return nil
	})
	return id, err
}

// ---- tg_wait_for_new_message ----

// nolint:lll
type WaitNewMessageArguments struct {
	Chat    string `json:"chat,omitempty" jsonschema:"description=Only this private chat (name\\, @username\\, alias or id)"`
	Timeout int    `json:"timeout,omitempty" jsonschema:"description=Seconds to wait (default 50\\, max 50)"`
}

type NewMessageResponse struct {
	Event   bool          `json:"event"`
	Pending []PendingChat `json:"pending_chats,omitempty"`
	Reason  string        `json:"reason,omitempty"`
}

func (c *Module) WaitForNewMessage(args WaitNewMessageArguments) (*mcp.ToolResponse, error) {
	if c.bursts == nil {
		return nil, errors.New("events are off: start the server with TG_EVENTS=1")
	}
	chatID, err := c.eventChat(args.Chat)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve chat: %w", err)
	}
	timeout := time.Duration(kernel.Clamp(args.Timeout, 50, 50)) * time.Second
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		pending, wake := c.bursts.peek(chatID)
		if len(pending) > 0 {
			return kernel.JSONResponse(NewMessageResponse{Event: true, Pending: pending})
		}
		select {
		case <-wake:
		case <-deadline.C:
			return kernel.JSONResponse(NewMessageResponse{Reason: "timeout"})
		}
	}
}

// ---- tg_wait_for_settled_message ----

// nolint:lll
type WaitSettledArguments struct {
	Chat      string `json:"chat,omitempty" jsonschema:"description=Only this private chat (name\\, @username\\, alias or id)"`
	SettleMS  int    `json:"settle_ms,omitempty" jsonschema:"description=Quiet time after the last message before the burst counts as finished (default 6000)"`
	MaxWaitMS int    `json:"max_wait_ms,omitempty" jsonschema:"description=Longest wait in milliseconds (default and max 50000)"`
}

func (c *Module) WaitForSettledMessage(args WaitSettledArguments) (*mcp.ToolResponse, error) {
	if c.bursts == nil {
		return nil, errors.New("events are off: start the server with TG_EVENTS=1")
	}
	chatID, err := c.eventChat(args.Chat)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve chat: %w", err)
	}
	settle := time.Duration(kernel.Clamp(args.SettleMS, int(defaultSettle/time.Millisecond), 600_000)) * time.Millisecond
	maxWait := time.Duration(kernel.Clamp(args.MaxWaitMS, int(maxSettleWait/time.Millisecond), int(maxSettleWait/time.Millisecond))) * time.Millisecond
	if p := c.bursts.waitSettled(context.Background(), chatID, settle, maxWait); p != nil {
		return kernel.JSONResponse(summary(p))
	}
	return kernel.JSONResponse(BurstSummary{Reason: "timeout"})
}

// ---- incoming feed ----

// incomingFeed appends each settled burst as one JSON line to a file, for
// watchers such as `tail -F`. It competes with tg_wait_for_settled_message:
// whoever takes a burst first gets it.
type incomingFeed struct {
	mu      sync.Mutex
	path    string
	settle  time.Duration
	cancel  context.CancelFunc
	written int
}

type FeedStatus struct {
	Enabled         bool   `json:"enabled"`
	FeedFile        string `json:"feed_file"`
	SettleMS        int    `json:"settle_ms,omitempty"`
	Written         int    `json:"bursts_written"`
	WatchCommand    string `json:"watch_command"`
	WatchOneChatCmd string `json:"watch_command_for_one_chat"`
}

// SetFeedFile sets where the incoming feed writes (default: next to the session).
func (c *Module) SetFeedFile(path string) {
	c.feed = &incomingFeed{path: path}
}

func (f *incomingFeed) status() FeedStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := FeedStatus{Enabled: f.cancel != nil, FeedFile: f.path, Written: f.written,
		WatchCommand:    fmt.Sprintf("tail -n 0 -F %q", f.path),
		WatchOneChatCmd: fmt.Sprintf("tail -n 0 -F %q | grep --line-buffered '\"chat_id\":<ID>'", f.path)}
	if st.Enabled {
		st.SettleMS = int(f.settle / time.Millisecond)
	}
	return st
}

type feedLine struct {
	ChatID         int64   `json:"chat_id"`
	Name           string  `json:"name,omitempty"`
	Username       string  `json:"username,omitempty"`
	MessageCount   int     `json:"message_count"`
	FirstMessageID int     `json:"first_message_id"`
	LastMessageID  int     `json:"last_message_id"`
	BurstSeconds   float64 `json:"burst_seconds"`
	TS             string  `json:"ts"`
}

// start opens the file (creating it with mode 0600) and runs the writer.
func (f *incomingFeed) start(b *burstTracker, settle time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancel != nil {
		if f.settle == settle {
			return nil
		}
		f.cancel()
		f.cancel = nil
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0700); err != nil {
		return fmt.Errorf("feed folder: %w", err)
	}
	file, err := os.OpenFile(f.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return fmt.Errorf("open feed file: %w", err)
	}
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return fmt.Errorf("feed file mode: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.settle = cancel, settle
	go f.run(ctx, file, b, settle)
	return nil
}

func (f *incomingFeed) run(ctx context.Context, file *os.File, b *burstTracker, settle time.Duration) {
	defer file.Close()
	for ctx.Err() == nil {
		p := b.waitSettled(ctx, 0, settle, time.Hour)
		if p == nil {
			continue
		}
		s := summary(p)
		line, _ := json.Marshal(feedLine{ChatID: s.ChatID, Name: s.Name, Username: s.Username, MessageCount: s.MessageCount,
			FirstMessageID: s.FirstMessageID, LastMessageID: s.LastMessageID, BurstSeconds: s.BurstSeconds,
			TS: time.Now().UTC().Format(time.RFC3339)})
		if _, err := file.Write(append(line, '\n')); err != nil {
			log.Warn().Err(err).Msg("Incoming feed: write failed")
			continue
		}
		f.mu.Lock()
		f.written++
		f.mu.Unlock()
	}
}

func (f *incomingFeed) stop() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancel == nil {
		return false
	}
	f.cancel()
	f.cancel = nil
	return true
}

// nolint:lll
type EnableFeedArguments struct {
	SettleMS int `json:"settle_ms,omitempty" jsonschema:"description=Quiet time after the last message before a burst is written (default 6000)"`
}

func (c *Module) EnableIncomingFeed(args EnableFeedArguments) (*mcp.ToolResponse, error) {
	if c.bursts == nil || c.feed == nil {
		return nil, errors.New("events are off: start the server with TG_EVENTS=1")
	}
	settle := time.Duration(kernel.Clamp(args.SettleMS, int(defaultSettle/time.Millisecond), 600_000)) * time.Millisecond
	if err := c.feed.start(c.bursts, settle); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(c.feed.status())
}

func (c *Module) DisableIncomingFeed(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	if c.feed == nil {
		return nil, errors.New("events are off: start the server with TG_EVENTS=1")
	}
	note := "incoming feed disabled"
	if !c.feed.stop() {
		note = "incoming feed was not enabled"
	}
	return kernel.JSONResponse(map[string]any{"done": true, "note": note})
}

func (c *Module) IncomingFeedStatus(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	if c.feed == nil {
		return nil, errors.New("events are off: start the server with TG_EVENTS=1")
	}
	return kernel.JSONResponse(c.feed.status())
}
