package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

const maxUnreadChats = 50

// nolint:lll
type ExportUnreadArguments struct {
	Chats      []string `json:"chats" jsonschema:"required,description=Chats to export (names from tg_dialogs\\, @usernames\\, links or marked ids; max 50)"`
	File       string   `json:"file,omitempty" jsonschema:"description=File name inside the export folder (default unread_<time>.json)"`
	MaxPerChat int      `json:"max_per_chat,omitempty" jsonschema:"description=Max unread messages per chat (default 500\\, max 5000)"`
}

type UnreadChat struct {
	Chat     kernel.ChatRef   `json:"chat"`
	Ref      string           `json:"ref"`
	Unread   int              `json:"unread_count"`
	Messages []kernel.Message `json:"messages"`
	Partial  bool             `json:"partial,omitempty"`
	Error    string           `json:"error,omitempty"`
}

type unreadFile struct {
	ExportedAt string       `json:"exported_at"`
	Chats      []UnreadChat `json:"chats"`
}

type ExportUnreadResponse struct {
	File     string   `json:"file"`
	Chats    int      `json:"chats"`
	Messages int      `json:"messages"`
	Errors   []string `json:"errors,omitempty"`
}

// ExportUnreadMessages writes the unread incoming messages of some chats to a
// JSON file. It never marks anything as read.
func (c *Module) ExportUnreadMessages(args ExportUnreadArguments) (*mcp.ToolResponse, error) {
	if len(args.Chats) == 0 {
		return nil, errors.New("chats is required")
	}
	if len(args.Chats) > maxUnreadChats {
		return nil, fmt.Errorf("at most %d chats per call", maxUnreadChats)
	}
	max := kernel.Clamp(args.MaxPerChat, 500, 5000)

	now := time.Now()
	name := args.File
	if name == "" {
		name = "unread_" + now.Format("20060102-150405") + ".json"
	}
	path, err := kernel.ExportPath(c.ExportDir, name)
	if err != nil {
		return nil, err
	}

	out := unreadFile{ExportedAt: now.Format(time.RFC3339), Chats: []UnreadChat{}}
	err = c.DoTimeout(kernel.ExportTimeout, func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		type target struct {
			ref  string
			peer tg.InputPeerClass
		}
		var (
			targets []target
			dialogs []tg.InputDialogPeerClass
		)
		for _, ref := range args.Chats {
			p, err := c.ResolvePeer(ctx, api, ref)
			if err != nil {
				out.Chats = append(out.Chats, UnreadChat{Ref: ref, Messages: []kernel.Message{}, Error: err.Error()})
				continue
			}
			targets = append(targets, target{ref: ref, peer: p})
			dialogs = append(dialogs, &tg.InputDialogPeer{Peer: p})
		}
		if len(targets) == 0 {
			return nil
		}

		// One request for the read state of every chat.
		pd, err := api.MessagesGetPeerDialogs(ctx, dialogs)
		if err != nil {
			return fmt.Errorf("get dialogs: %w", err)
		}
		c.Peers.Add(pd.Users, pd.Chats)
		e := kernel.NewEntities(pd.Users, pd.Chats)
		byKey := map[string]*tg.Dialog{}
		for _, dc := range pd.Dialogs {
			if d, ok := dc.(*tg.Dialog); ok {
				kind, id := kernel.PeerKindID(d.Peer)
				byKey[kernel.PeerKey(kind, id)] = d
			}
		}

		for i, t := range targets {
			uc := UnreadChat{Ref: t.ref, Messages: []kernel.Message{}}
			// pd.Dialogs follows the request order; match by peer anyway.
			var d *tg.Dialog
			if kind, id := kernel.InputPeerKindID(t.peer); kind != "" {
				d = byKey[kernel.PeerKey(kind, id)]
			} else if i < len(pd.Dialogs) {
				d, _ = pd.Dialogs[i].(*tg.Dialog)
			}
			if d == nil {
				uc.Error = "not in your dialog list"
				out.Chats = append(out.Chats, uc)
				continue
			}
			if ref, ok := e.ChatRef(d.Peer); ok {
				uc.Chat = ref
			}
			uc.Unread = d.UnreadCount
			if d.UnreadCount == 0 {
				out.Chats = append(out.Chats, uc)
				continue
			}

			incoming := func(m *tg.Message) bool { return !m.Out }
			msgs, next, err := c.collectHistory(ctx, api, kernel.HistoryQuery{Peer: t.peer, MinID: d.ReadInboxMaxID}, max, 0, incoming)
			if err != nil {
				uc.Error = err.Error()
			}
			// Oldest first in the file.
			for l, r := 0, len(msgs)-1; l < r; l, r = l+1, r-1 {
				msgs[l], msgs[r] = msgs[r], msgs[l]
			}
			if msgs != nil {
				uc.Messages = msgs
			}
			uc.Partial = next != 0
			out.Chats = append(out.Chats, uc)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to export unread messages: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create export folder: %w", err)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return nil, fmt.Errorf("write export file: %w", err)
	}

	rsp := ExportUnreadResponse{File: path, Chats: len(out.Chats)}
	for _, ch := range out.Chats {
		rsp.Messages += len(ch.Messages)
		if ch.Error != "" {
			rsp.Errors = append(rsp.Errors, ch.Ref+": "+ch.Error)
		}
	}
	return kernel.JSONResponse(rsp)
}
