package tg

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

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// ContactInfo is a contact (a user saved in the address book).
type ContactInfo struct {
	ChatRef
	Phone  string `json:"phone,omitempty"`
	Mutual bool   `json:"mutual,omitempty"`
}

func contactInfo(u *tg.User, mutual bool) ContactInfo {
	typ := "user"
	if u.Bot {
		typ = "bot"
	}
	return ContactInfo{
		ChatRef: ChatRef{ChatID: u.ID, Name: getUsername(u), Title: getTitle(u), Type: typ, Username: u.Username},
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
func (c *Client) loadContacts(ctx context.Context, api *tg.Client) ([]ContactInfo, error) {
	res, err := c.contacts.get(ctx, api)
	if err != nil {
		return nil, err
	}
	c.peers.Add(res.Users, nil)
	visible, err := c.visibleFunc(ctx, api)
	if err != nil {
		return nil, err
	}

	e := newEntities(res.Users, nil)
	out := []ContactInfo{}
	for _, ct := range res.Contacts {
		u, ok := e.users[ct.UserID]
		if !ok || !visible(PeerKindUser, u.ID) {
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
func (c *Client) ListContacts(args ListContactsArguments) (*mcp.ToolResponse, error) {
	page := clamp(args.Page, 1, 1000)
	size := clamp(args.PageSize, 100, 500)

	var rsp ContactsResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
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
	return jsonResponse(rsp)
}

type SearchContactsArguments struct {
	Query string `json:"query" jsonschema:"required,description=Part of a name\\, username or phone number"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max results (default 20\\, max 100)"`
}

// SearchContacts finds contacts in the address book. It never searches
// Telegram globally (use tg_search_chats for that).
func (c *Client) SearchContacts(args SearchContactsArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Query) == "" {
		return nil, errors.New("query is required")
	}
	limit := clamp(args.Limit, 20, 100)
	var rsp ContactsResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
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
	return jsonResponse(rsp)
}

// ---- tg_get_contact_ids ----

type ContactIDsResponse struct {
	IDs   []int64 `json:"ids"`
	Count int     `json:"count"`
}

// GetContactIDs returns the user ids of all contacts.
func (c *Client) GetContactIDs(EmptyArguments) (*mcp.ToolResponse, error) {
	rsp := ContactIDsResponse{IDs: []int64{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		ids, err := api.ContactsGetContactIDs(ctx, 0)
		if err != nil {
			return fmt.Errorf("get contact ids: %w", err)
		}
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if visible(PeerKindUser, int64(id)) {
				rsp.IDs = append(rsp.IDs, int64(id))
			}
		}
		rsp.Count = len(rsp.IDs)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get contact ids: %w", err)
	}
	return jsonResponse(rsp)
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
func (c *Client) peerDialogs(ctx context.Context, api *tg.Client, peers []tg.InputPeerClass) (map[string]*tg.Dialog, map[string]*tg.Message, error) {
	in := make([]tg.InputDialogPeerClass, len(peers))
	for i, p := range peers {
		in[i] = &tg.InputDialogPeer{Peer: p}
	}
	pd, err := api.MessagesGetPeerDialogs(ctx, in)
	if err != nil {
		return nil, nil, fmt.Errorf("get dialogs: %w", err)
	}
	c.peers.Add(pd.Users, pd.Chats)
	dialogs, msgs := map[string]*tg.Dialog{}, map[string]*tg.Message{}
	for _, dc := range pd.Dialogs {
		if d, ok := dc.(*tg.Dialog); ok {
			kind, id := peerKindID(d.Peer)
			dialogs[peerKey(kind, id)] = d
		}
	}
	for _, mc := range pd.Messages {
		if m, ok := mc.(*tg.Message); ok {
			kind, id := peerKindID(m.PeerID)
			msgs[peerKey(kind, id)] = m
		}
	}
	return dialogs, msgs, nil
}

type ContactQueryArguments struct {
	Query string `json:"query" jsonschema:"required,description=Part of a contact's name\\, username or phone number"`
}

// GetDirectChatByContact finds contacts by name and their private chats.
func (c *Client) GetDirectChatByContact(args ContactQueryArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Query) == "" {
		return nil, errors.New("query is required")
	}
	rsp := DirectChatsResponse{Results: []DirectChat{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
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
			p, ok := c.peers.Get(PeerKindUser, ct.ChatID)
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
			key := peerKey(PeerKindUser, ct.ChatID)
			if d, ok := dialogs[key]; ok && d.TopMessage > 0 {
				dc.HasChat, dc.Unread = true, d.UnreadCount
				if m, ok := msgs[key]; ok {
					dc.LastMessage = formatTime(m.Date)
				}
			}
			rsp.Results = append(rsp.Results, dc)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to find direct chats: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_contact_chats ----

type UserArguments struct {
	User string `json:"user" jsonschema:"required,description=User: name from tg_dialogs\\, @username\\, t.me link or user id"`
}

type ContactChatsResponse struct {
	User            ChatRef   `json:"user"`
	HasChat         bool      `json:"has_private_chat"`
	Unread          int       `json:"unread,omitempty"`
	LastMessage     string    `json:"last_message_date,omitempty"`
	CommonChats     []ChatRef `json:"common_chats"`
	CommonMaybeMore bool      `json:"common_chats_truncated,omitempty"`
}

// resolveUser resolves a user reference and returns its InputPeer and InputUser.
func (c *Client) resolveUser(ctx context.Context, api *tg.Client, ref string) (tg.InputPeerClass, tg.InputUserClass, error) {
	p, err := c.resolvePeer(ctx, api, ref)
	if err != nil {
		return nil, nil, err
	}
	u, ok := inputUser(p)
	if !ok {
		return nil, nil, fmt.Errorf("%q is not a user", ref)
	}
	return p, u, nil
}

// GetContactChats returns the private chat with a user and the groups you share.
func (c *Client) GetContactChats(args UserArguments) (*mcp.ToolResponse, error) {
	rsp := ContactChatsResponse{CommonChats: []ChatRef{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, u, err := c.resolveUser(ctx, api, args.User)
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
				rsp.LastMessage = formatTime(m.Date)
			}
		}
		kind, id := inputPeerKindID(p)
		if peer, ok := c.peers.Get(kind, id); ok {
			rsp.User = ChatRef{ChatID: id, Name: peer.Name(), Title: peer.Title, Type: "user", Username: peer.Username}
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
		c.peers.Add(nil, chats)
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		e := newEntities(nil, chats)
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
			kind, id := peerKindID(peer)
			if !visible(kind, id) {
				continue
			}
			if ref, ok := e.chatRef(peer); ok {
				rsp.CommonChats = append(rsp.CommonChats, ref)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get contact chats: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_last_interaction ----

type LastInteractionArguments struct {
	User  string `json:"user" jsonschema:"required,description=User: name from tg_dialogs\\, @username\\, t.me link or user id"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Messages to return (default 5\\, max 20)"`
}

type LastInteractionResponse struct {
	LastDate string    `json:"last_date,omitempty"`
	Results  []Message `json:"results"`
}

// GetLastInteraction returns the latest messages of the private chat with a user.
func (c *Client) GetLastInteraction(args LastInteractionArguments) (*mcp.ToolResponse, error) {
	limit := clamp(args.Limit, 5, 20)
	rsp := LastInteractionResponse{Results: []Message{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		p, _, err := c.resolveUser(ctx, api, args.User)
		if err != nil {
			return err
		}
		raw, err := fetchHistory(ctx, api, historyQuery{peer: p, limit: limit})
		if err != nil {
			return fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := messagesOf(raw)
		if err != nil {
			return err
		}
		c.peers.Add(users, chats)
		e := newEntities(users, chats)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				rsp.Results = append(rsp.Results, e.convert(m, false))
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
	return jsonResponse(rsp)
}

// ---- tg_resolve_phone ----

type ResolvePhoneArguments struct {
	Phone string `json:"phone" jsonschema:"required,description=International number with + and country code (spaces and dashes are ignored)"`
}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

func normalizePhone(s string) (string, error) {
	p := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(strings.TrimSpace(s))
	if !e164.MatchString(p) {
		return "", errors.New("phone must be an international number starting with + and the country code, 7 to 15 digits")
	}
	return p[1:], nil
}

// ResolvePhone finds the Telegram user behind a phone number (daily capped).
func (c *Client) ResolvePhone(args ResolvePhoneArguments) (*mcp.ToolResponse, error) {
	phone, err := normalizePhone(args.Phone)
	if err != nil {
		return nil, err
	}
	var rsp ContactInfo
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		// A number already in the address book needs no lookup.
		if all, err := c.loadContacts(ctx, api); err == nil {
			for _, ct := range all {
				if ct.Phone == phone {
					rsp = ct
					return nil
				}
			}
		}
		if err := c.phones.take(); err != nil {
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
		c.peers.Add(res.Users, res.Chats)
		kind, id := peerKindID(res.Peer)
		visible, err := c.visibleFunc(ctx, api)
		if err != nil {
			return err
		}
		if !visible(kind, id) {
			return errors.New("refused: this user is in TG_BLOCKED_CHATS")
		}
		u, ok := newEntities(res.Users, nil).users[id]
		if kind != PeerKindUser || !ok {
			return errors.New("no Telegram user found for this number")
		}
		rsp = contactInfo(u, false)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to resolve phone: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_blocked_users ----

type BlockedArguments struct {
	Offset int `json:"offset,omitempty" jsonschema:"description=Skip this many entries"`
	Limit  int `json:"limit,omitempty" jsonschema:"description=Max entries (default 100\\, max 100)"`
}

type BlockedEntry struct {
	Peer      ChatRef `json:"peer"`
	BlockedAt string  `json:"blocked_at,omitempty"`
}

type BlockedResponse struct {
	Results []BlockedEntry `json:"results"`
	Total   int            `json:"total"`
}

// GetBlockedUsers lists the users and chats this account blocked.
func (c *Client) GetBlockedUsers(args BlockedArguments) (*mcp.ToolResponse, error) {
	limit := clamp(args.Limit, 100, 100)
	rsp := BlockedResponse{Results: []BlockedEntry{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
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
		c.peers.Add(users, chats)
		e := newEntities(users, chats)
		for _, b := range blocked {
			ref, ok := e.chatRef(b.PeerID)
			if !ok {
				kind, id := peerKindID(b.PeerID)
				ref = ChatRef{ChatID: markedID(kind, id)}
			}
			entry := BlockedEntry{Peer: ref}
			if b.Date > 0 {
				entry.BlockedAt = formatTime(b.Date)
			}
			rsp.Results = append(rsp.Results, entry)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get blocked users: %w", err)
	}
	return jsonResponse(rsp)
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
func (c *Client) ExportContacts(args ExportContactsArguments) (*mcp.ToolResponse, error) {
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
	path, err := exportPath(c.exportDir, name)
	if err != nil {
		return nil, err
	}

	var all []ContactInfo
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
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
	return jsonResponse(ExportContactsResponse{File: path, Contacts: len(all)})
}
