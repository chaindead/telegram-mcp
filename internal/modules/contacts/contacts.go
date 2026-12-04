package contacts

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// ContactInfo is a contact (a user saved in the address book).
type ContactInfo struct {
	kernel.ChatRef
	Phone  string `json:"phone,omitempty"`
	Mutual bool   `json:"mutual,omitempty"`
}

func contactInfo(u *tg.User, mutual bool) ContactInfo {
	typ := "user"
	if u.Bot {
		typ = "bot"
	}
	return ContactInfo{
		ChatRef: kernel.ChatRef{ChatID: u.ID, Name: kernel.GetUsername(u), Title: kernel.GetTitle(u), Type: typ, Username: u.Username},
		Phone:   u.Phone,
		Mutual:  mutual,
	}
}

// contactsTTL is how long the address book is reused: Telegram answers
// repeated contacts.getContacts calls with FLOOD_WAIT.
const contactsTTL = 2 * time.Minute

type contactsCache struct {
	mu  sync.Mutex
	at  time.Time
	res *tg.ContactsContacts
	now func() time.Time
}

func (cc *contactsCache) get(ctx context.Context, api *tg.Client) (*tg.ContactsContacts, error) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	now := time.Now
	if cc.now != nil {
		now = cc.now
	}
	if cc.res != nil && now().Sub(cc.at) < contactsTTL {
		return cc.res, nil
	}
	raw, err := api.ContactsGetContacts(ctx, 0)
	if err != nil {
		return nil, fmt.Errorf("get contacts: %w", err)
	}
	res, ok := raw.(*tg.ContactsContacts)
	if !ok {
		res = &tg.ContactsContacts{}
	}
	cc.res, cc.at = res, now()
	return res, nil
}

// loadContacts returns the address book, sorted by title, without blocked chats.
func (c *Module) loadContacts(ctx context.Context, api *tg.Client) ([]ContactInfo, error) {
	res, err := c.contacts.get(ctx, api)
	if err != nil {
		return nil, err
	}
	c.Peers.Add(res.Users, nil)
	visible, err := c.VisibleFunc(ctx, api)
	if err != nil {
		return nil, err
	}

	e := kernel.NewEntities(res.Users, nil)
	out := []ContactInfo{}
	for _, ct := range res.Contacts {
		u, ok := e.Users[ct.UserID]
		if !ok || !visible(kernel.PeerKindUser, u.ID) {
			continue
		}
		out = append(out, contactInfo(u, ct.Mutual))
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out, nil
}

var (
	nonDigits  = regexp.MustCompile(`\D+`)
	phoneQuery = regexp.MustCompile(`^[+0-9 ()\-.]+$`)
)

// matchContact matches a query against name, username and phone digits.
func matchContact(ct ContactInfo, query string) bool {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(query), "@"))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(ct.Title), q) || (ct.Username != "" && strings.Contains(strings.ToLower(ct.Username), q)) {
		return true
	}
	if !phoneQuery.MatchString(q) {
		return false
	}
	digits := nonDigits.ReplaceAllString(q, "")
	return len(digits) >= 3 && ct.Phone != "" && strings.Contains(ct.Phone, digits)
}

// ---- tg_list_contacts / tg_search_contacts ----

// nolint:lll
type ListContactsArguments struct {
	Query    string `json:"query,omitempty" jsonschema:"description=Only contacts whose name\\, username or phone contains this"`
	Page     int    `json:"page,omitempty" jsonschema:"description=Page number starting at 1"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"description=Contacts per page (default 100\\, max 500)"`
}

type ContactsResponse struct {
	Results []ContactInfo `json:"results"`
	Total   int           `json:"total"`
	HasMore bool          `json:"has_more,omitempty"`
}

// ListContacts lists the address book, optionally filtered, paged.
func (c *Module) ListContacts(args ListContactsArguments) (*mcp.ToolResponse, error) {
	page := kernel.Clamp(args.Page, 1, 1000)
	size := kernel.Clamp(args.PageSize, 100, 500)

	var rsp ContactsResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		all, err := c.loadContacts(ctx, api)
		if err != nil {
			return err
		}
		var matched []ContactInfo
		for _, ct := range all {
			if matchContact(ct, args.Query) {
				matched = append(matched, ct)
			}
		}
		rsp.Total = len(matched)
		start := min((page-1)*size, len(matched))
		end := min(start+size, len(matched))
		rsp.Results = append([]ContactInfo{}, matched[start:end]...)
		rsp.HasMore = end < len(matched)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list contacts: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

type SearchContactsArguments struct {
	Query string `json:"query" jsonschema:"required,description=Part of a name\\, username or phone number"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max results (default 20\\, max 100)"`
}

// SearchContacts finds contacts in the address book. It never searches
// Telegram globally (use tg_search_chats for that).
func (c *Module) SearchContacts(args SearchContactsArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Query) == "" {
		return nil, errors.New("query is required")
	}
	limit := kernel.Clamp(args.Limit, 20, 100)
	var rsp ContactsResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		all, err := c.loadContacts(ctx, api)
		if err != nil {
			return err
		}
		rsp.Results = []ContactInfo{}
		for _, ct := range all {
			if matchContact(ct, args.Query) {
				rsp.Total++
				if len(rsp.Results) < limit {
					rsp.Results = append(rsp.Results, ct)
				}
			}
		}
		rsp.HasMore = rsp.Total > len(rsp.Results)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to search contacts: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_contact_ids ----

type ContactIDsResponse struct {
	IDs   []int64 `json:"ids"`
	Count int     `json:"count"`
}

// GetContactIDs returns the user ids of all contacts.
func (c *Module) GetContactIDs(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	rsp := ContactIDsResponse{IDs: []int64{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		ids, err := api.ContactsGetContactIDs(ctx, 0)
		if err != nil {
			return fmt.Errorf("get contact ids: %w", err)
		}
		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if visible(kernel.PeerKindUser, int64(id)) {
				rsp.IDs = append(rsp.IDs, int64(id))
			}
		}
		rsp.Count = len(rsp.IDs)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get contact ids: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_direct_chat_by_contact ----

type DirectChat struct {
	Contact     ContactInfo `json:"contact"`
	HasChat     bool        `json:"has_chat"`
	Unread      int         `json:"unread,omitempty"`
	LastMessage string      `json:"last_message_date,omitempty"`
}

type DirectChatsResponse struct {
	Results []DirectChat `json:"results"`
	Total   int          `json:"total"`
}

const maxDirectChats = 20

// peerDialogs fetches the dialogs of some peers in one request, keyed by peerKey.
func (c *Module) peerDialogs(ctx context.Context, api *tg.Client, peers []tg.InputPeerClass) (map[string]*tg.Dialog, map[string]*tg.Message, error) {
	in := make([]tg.InputDialogPeerClass, len(peers))
	for i, p := range peers {
		in[i] = &tg.InputDialogPeer{Peer: p}
	}
	pd, err := api.MessagesGetPeerDialogs(ctx, in)
	if err != nil {
		return nil, nil, fmt.Errorf("get dialogs: %w", err)
	}
	c.Peers.Add(pd.Users, pd.Chats)
	dialogs, msgs := map[string]*tg.Dialog{}, map[string]*tg.Message{}
	for _, dc := range pd.Dialogs {
		if d, ok := dc.(*tg.Dialog); ok {
			kind, id := kernel.PeerKindID(d.Peer)
			dialogs[kernel.PeerKey(kind, id)] = d
		}
	}
	for _, mc := range pd.Messages {
		if m, ok := mc.(*tg.Message); ok {
			kind, id := kernel.PeerKindID(m.PeerID)
			msgs[kernel.PeerKey(kind, id)] = m
		}
	}
	return dialogs, msgs, nil
}

type ContactQueryArguments struct {
	Query string `json:"query" jsonschema:"required,description=Part of a contact's name\\, username or phone number"`
}

// GetDirectChatByContact finds contacts by name and their private chats.
func (c *Module) GetDirectChatByContact(args ContactQueryArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Query) == "" {
		return nil, errors.New("query is required")
	}
	rsp := DirectChatsResponse{Results: []DirectChat{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		all, err := c.loadContacts(ctx, api)
		if err != nil {
			return err
		}
		var matched []ContactInfo
		for _, ct := range all {
			if matchContact(ct, args.Query) {
				matched = append(matched, ct)
			}
		}
		rsp.Total = len(matched)
		if len(matched) > maxDirectChats {
			matched = matched[:maxDirectChats]
		}
		if len(matched) == 0 {
			return nil
		}

		var peers []tg.InputPeerClass
		for _, ct := range matched {
			p, ok := c.Peers.Get(kernel.PeerKindUser, ct.ChatID)
			if !ok {
				return fmt.Errorf("contact %d is not in the peer cache", ct.ChatID)
			}
			peers = append(peers, p.InputPeer())
		}
		dialogs, msgs, err := c.peerDialogs(ctx, api, peers)
		if err != nil {
			return err
		}
		for _, ct := range matched {
			dc := DirectChat{Contact: ct}
			key := kernel.PeerKey(kernel.PeerKindUser, ct.ChatID)
			if d, ok := dialogs[key]; ok && d.TopMessage > 0 {
				dc.HasChat, dc.Unread = true, d.UnreadCount
				if m, ok := msgs[key]; ok {
					dc.LastMessage = kernel.FormatTime(m.Date)
				}
			}
			rsp.Results = append(rsp.Results, dc)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to find direct chats: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

type ContactChatsResponse struct {
	User            kernel.ChatRef   `json:"user"`
	HasChat         bool             `json:"has_private_chat"`
	Unread          int              `json:"unread,omitempty"`
	LastMessage     string           `json:"last_message_date,omitempty"`
	CommonChats     []kernel.ChatRef `json:"common_chats"`
	CommonMaybeMore bool             `json:"common_chats_truncated,omitempty"`
}

// GetContactChats returns the private chat with a user and the groups you share.
func (c *Module) GetContactChats(args kernel.UserArguments) (*mcp.ToolResponse, error) {
	rsp := ContactChatsResponse{CommonChats: []kernel.ChatRef{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, u, err := c.ResolveUser(ctx, api, args.User)
		if err != nil {
			return err
		}
		dialogs, msgs, err := c.peerDialogs(ctx, api, []tg.InputPeerClass{p})
		if err != nil {
			return err
		}
		for key, d := range dialogs {
			rsp.HasChat, rsp.Unread = d.TopMessage > 0, d.UnreadCount
			if m, ok := msgs[key]; ok {
				rsp.LastMessage = kernel.FormatTime(m.Date)
			}
		}
		kind, id := kernel.InputPeerKindID(p)
		if peer, ok := c.Peers.Get(kind, id); ok {
			rsp.User = kernel.ChatRef{ChatID: id, Name: peer.Name(), Title: peer.Title, Type: "user", Username: peer.Username}
		}

		res, err := api.MessagesGetCommonChats(ctx, &tg.MessagesGetCommonChatsRequest{UserID: u, Limit: 100})
		if err != nil {
			return fmt.Errorf("get common chats: %w", err)
		}
		var chats []tg.ChatClass
		switch v := res.(type) {
		case *tg.MessagesChats:
			chats = v.Chats
		case *tg.MessagesChatsSlice:
			chats, rsp.CommonMaybeMore = v.Chats, v.Count > len(v.Chats)
		}
		c.Peers.Add(nil, chats)
		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		e := kernel.NewEntities(nil, chats)
		for _, ch := range chats {
			var peer tg.PeerClass
			switch v := ch.(type) {
			case *tg.Chat:
				peer = &tg.PeerChat{ChatID: v.ID}
			case *tg.Channel:
				peer = &tg.PeerChannel{ChannelID: v.ID}
			default:
				continue
			}
			kind, id := kernel.PeerKindID(peer)
			if !visible(kind, id) {
				continue
			}
			if ref, ok := e.ChatRef(peer); ok {
				rsp.CommonChats = append(rsp.CommonChats, ref)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get contact chats: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_last_interaction ----

type LastInteractionArguments struct {
	User  string `json:"user" jsonschema:"required,description=User: name from tg_dialogs\\, @username\\, t.me link or user id"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Messages to return (default 5\\, max 20)"`
}

type LastInteractionResponse struct {
	LastDate string           `json:"last_date,omitempty"`
	Results  []kernel.Message `json:"results"`
}

// GetLastInteraction returns the latest messages of the private chat with a user.
func (c *Module) GetLastInteraction(args LastInteractionArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 5, 20)
	rsp := LastInteractionResponse{Results: []kernel.Message{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, _, err := c.ResolveUser(ctx, api, args.User)
		if err != nil {
			return err
		}
		raw, err := kernel.FetchHistory(ctx, api, kernel.HistoryQuery{Peer: p, Limit: limit})
		if err != nil {
			return fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				rsp.Results = append(rsp.Results, e.Convert(m, false))
			}
		}
		if len(rsp.Results) > 0 {
			rsp.LastDate = rsp.Results[0].Date
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get last interaction: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_resolve_phone ----

type ResolvePhoneArguments struct {
	Phone string `json:"phone" jsonschema:"required,description=International number with + and country code (spaces and dashes are ignored)"`
}

// ResolvePhone finds the Telegram user behind a phone number (daily capped).
func (c *Module) ResolvePhone(args ResolvePhoneArguments) (*mcp.ToolResponse, error) {
	phone, err := kernel.NormalizePhone(args.Phone)
	if err != nil {
		return nil, err
	}
	var rsp ContactInfo
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		// A number already in the address book needs no lookup.
		if all, err := c.loadContacts(ctx, api); err == nil {
			for _, ct := range all {
				if ct.Phone == phone {
					rsp = ct
					return nil
				}
			}
		}
		if err := c.phones.Take(); err != nil {
			return err
		}
		res, err := api.ContactsResolvePhone(ctx, phone)
		switch {
		case tgerr.Is(err, "PHONE_NOT_OCCUPIED"):
			return errors.New("no Telegram user found for this number, or the owner's privacy settings hide it from phone lookups")
		case tgerr.Is(err, "PHONE_NUMBER_INVALID"):
			return errors.New("Telegram rejected this phone number as invalid")
		case err != nil:
			return fmt.Errorf("resolve phone: %w", err)
		}
		c.Peers.Add(res.Users, res.Chats)
		kind, id := kernel.PeerKindID(res.Peer)
		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		if !visible(kind, id) {
			return errors.New("refused: this user is in TG_BLOCKED_CHATS")
		}
		u, ok := kernel.NewEntities(res.Users, nil).Users[id]
		if kind != kernel.PeerKindUser || !ok {
			return errors.New("no Telegram user found for this number")
		}
		rsp = contactInfo(u, false)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to resolve phone: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_blocked_users ----

type BlockedArguments struct {
	Offset int `json:"offset,omitempty" jsonschema:"description=Skip this many entries"`
	Limit  int `json:"limit,omitempty" jsonschema:"description=Max entries (default 100\\, max 100)"`
}

type BlockedEntry struct {
	Peer      kernel.ChatRef `json:"peer"`
	BlockedAt string         `json:"blocked_at,omitempty"`
}

type BlockedResponse struct {
	Results []BlockedEntry `json:"results"`
	Total   int            `json:"total"`
}

// GetBlockedUsers lists the users and chats this account blocked.
func (c *Module) GetBlockedUsers(args BlockedArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 100, 100)
	rsp := BlockedResponse{Results: []BlockedEntry{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		raw, err := api.ContactsGetBlocked(ctx, &tg.ContactsGetBlockedRequest{Offset: max(args.Offset, 0), Limit: limit})
		if err != nil {
			return fmt.Errorf("get blocked: %w", err)
		}
		var (
			blocked []tg.PeerBlocked
			users   []tg.UserClass
			chats   []tg.ChatClass
		)
		switch v := raw.(type) {
		case *tg.ContactsBlocked:
			blocked, users, chats, rsp.Total = v.Blocked, v.Users, v.Chats, len(v.Blocked)
		case *tg.ContactsBlockedSlice:
			blocked, users, chats, rsp.Total = v.Blocked, v.Users, v.Chats, v.Count
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)
		for _, b := range blocked {
			ref, ok := e.ChatRef(b.PeerID)
			if !ok {
				kind, id := kernel.PeerKindID(b.PeerID)
				ref = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id)}
			}
			entry := BlockedEntry{Peer: ref}
			if b.Date > 0 {
				entry.BlockedAt = kernel.FormatTime(b.Date)
			}
			rsp.Results = append(rsp.Results, entry)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get blocked users: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_export_contacts ----

type ExportContactsArguments struct {
	Format string `json:"format,omitempty" jsonschema:"enum=json,enum=csv,description=File format (default json)"`
	File   string `json:"file,omitempty" jsonschema:"description=File name inside the export folder (default contacts_<time>.<format>)"`
}

type ExportContactsResponse struct {
	File     string `json:"file"`
	Contacts int    `json:"contacts"`
}

// ExportContacts writes the address book to a file in the export folder.
func (c *Module) ExportContacts(args ExportContactsArguments) (*mcp.ToolResponse, error) {
	format := strings.ToLower(strings.TrimSpace(args.Format))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		return nil, fmt.Errorf("unknown format %q (json or csv)", args.Format)
	}
	name := args.File
	if name == "" {
		name = "contacts_" + time.Now().Format("20060102-150405") + "." + format
	}
	path, err := kernel.ExportPath(c.ExportDir, name)
	if err != nil {
		return nil, err
	}

	var all []ContactInfo
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		all, err = c.loadContacts(ctx, api)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to export contacts: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create export folder: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return nil, fmt.Errorf("create export file: %w", err)
	}
	defer f.Close()

	if format == "csv" {
		w := csv.NewWriter(f)
		_ = w.Write([]string{"user_id", "title", "username", "phone", "mutual", "type"})
		for _, ct := range all {
			_ = w.Write([]string{fmt.Sprint(ct.ChatID), ct.Title, ct.Username, ct.Phone, fmt.Sprint(ct.Mutual), ct.Type})
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return nil, err
		}
	} else {
		enc := json.NewEncoder(f)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(all); err != nil {
			return nil, err
		}
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(ExportContactsResponse{File: path, Contacts: len(all)})
}
