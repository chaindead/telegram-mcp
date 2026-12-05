package chats

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_get_folder_limits ----

type FolderLimitsResponse struct {
	Premium         *bool          `json:"premium"`
	Folders         *int           `json:"folders"`
	ChatsPerFolder  *int           `json:"chats_per_folder"`
	PinnedPerFolder *int           `json:"pinned_per_folder"`
	TitleLimit      int            `json:"title_limit_utf16"`
	ConfigKeys      map[string]int `json:"config_keys,omitempty"`
	Note            string         `json:"note,omitempty"`
}

// appConfigInts returns the positive whole-number values of the app config.
func appConfigInts(v tg.JSONValueClass) map[string]int {
	out := map[string]int{}
	obj, ok := v.(*tg.JSONObject)
	if !ok {
		return out
	}
	for _, kv := range obj.Value {
		if n, ok := kv.Value.(*tg.JSONNumber); ok && n.Value > 0 && n.Value == math.Trunc(n.Value) {
			out[kv.Key] = int(n.Value)
		}
	}
	return out
}

// GetFolderLimits returns how many folders, chats per folder and pinned chats this account may have.
func (c *Module) GetFolderLimits(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	rsp := FolderLimitsResponse{TitleLimit: 12}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		tier := ""
		if users, err := api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}}); err == nil && len(users) > 0 {
			if u, ok := users[0].(*tg.User); ok {
				p := u.Premium
				rsp.Premium = &p
				tier = "_default"
				if p {
					tier = "_premium"
				}
			}
		}
		raw, err := api.HelpGetAppConfig(ctx, 0)
		if err != nil {
			return fmt.Errorf("get app config: %w", err)
		}
		cfg, ok := raw.(*tg.HelpAppConfig)
		if !ok || tier == "" {
			rsp.Note = "limits unknown; Telegram checks them when a folder is saved"
			return nil
		}
		ints := appConfigInts(cfg.Config)
		rsp.ConfigKeys = map[string]int{}
		pick := func(key string) *int {
			if n, ok := ints[key+tier]; ok {
				rsp.ConfigKeys[key+tier] = n
				return &n
			}
			return nil
		}
		rsp.Folders = pick("dialog_filters_limit")
		rsp.ChatsPerFolder = pick("dialog_filters_chats_limit")
		rsp.PinnedPerFolder = pick("dialogs_folder_pinned_limit")
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get folder limits: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_folder_snapshot ----

type FolderDefinition struct {
	Title           string  `json:"title"`
	Emoticon        string  `json:"emoticon,omitempty"`
	Color           *int    `json:"color,omitempty"`
	IncludeChatIDs  []int64 `json:"include_chat_ids"`
	PinnedChatIDs   []int64 `json:"pinned_chat_ids"`
	ExcludeChatIDs  []int64 `json:"exclude_chat_ids,omitempty"`
	Contacts        bool    `json:"contacts,omitempty"`
	NonContacts     bool    `json:"non_contacts,omitempty"`
	Groups          bool    `json:"groups,omitempty"`
	Broadcasts      bool    `json:"broadcasts,omitempty"`
	Bots            bool    `json:"bots,omitempty"`
	ExcludeMuted    bool    `json:"exclude_muted,omitempty"`
	ExcludeRead     bool    `json:"exclude_read,omitempty"`
	ExcludeArchived bool    `json:"exclude_archived,omitempty"`
}

type FolderState struct {
	ID         int               `json:"id"`
	Type       string            `json:"type"`
	Definition *FolderDefinition `json:"definition,omitempty"`
	HasInvites bool              `json:"has_my_invites,omitempty"`
}

type FolderSnapshotResponse struct {
	SchemaVersion int           `json:"schema_version"`
	Folders       []FolderState `json:"folders"`
	FolderOrder   []int         `json:"folder_order"`
	TagsEnabled   bool          `json:"tags_enabled,omitempty"`
	Scope         string        `json:"scope"`
}

// GetFolderSnapshot returns every folder definition with marked chat ids, for backup.
func (c *Module) GetFolderSnapshot(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	if !c.Access.Empty() {
		return nil, errors.New("refused: a complete folder snapshot would include chats hidden by TG_ALLOWED_CHATS/TG_BLOCKED_CHATS")
	}
	rsp := FolderSnapshotResponse{SchemaVersion: 1, Folders: []FolderState{}, FolderOrder: []int{},
		Scope: "folder definitions only; shared-folder invites and chat state are not included"}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		res, err := api.MessagesGetDialogFilters(ctx)
		if err != nil {
			return fmt.Errorf("get folders: %w", err)
		}
		rsp.TagsEnabled = res.TagsEnabled

		var selfID int64
		ids := func(peers []tg.InputPeerClass) ([]int64, error) {
			out := make([]int64, 0, len(peers))
			for _, p := range peers {
				if _, ok := p.(*tg.InputPeerSelf); ok {
					if selfID == 0 {
						users, err := api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
						if err != nil || len(users) == 0 {
							return nil, errors.New("account identity is unavailable; the snapshot would be incomplete")
						}
						selfID = users[0].GetID()
					}
					out = append(out, selfID)
					continue
				}
				kind, id := kernel.InputPeerKindID(p)
				out = append(out, kernel.MarkedID(kind, id))
			}
			return out, nil
		}

		for _, fc := range res.Filters {
			switch f := fc.(type) {
			case *tg.DialogFilterDefault:
				rsp.Folders = append(rsp.Folders, FolderState{ID: 0, Type: "all_chats"})
				rsp.FolderOrder = append(rsp.FolderOrder, 0)
			case *tg.DialogFilter:
				def := &FolderDefinition{Title: f.Title.Text, Emoticon: f.Emoticon,
					Contacts: f.Contacts, NonContacts: f.NonContacts, Groups: f.Groups, Broadcasts: f.Broadcasts, Bots: f.Bots,
					ExcludeMuted: f.ExcludeMuted, ExcludeRead: f.ExcludeRead, ExcludeArchived: f.ExcludeArchived}
				if col, ok := f.GetColor(); ok {
					def.Color = &col
				}
				if def.IncludeChatIDs, err = ids(f.IncludePeers); err != nil {
					return err
				}
				if def.PinnedChatIDs, err = ids(f.PinnedPeers); err != nil {
					return err
				}
				if def.ExcludeChatIDs, err = ids(f.ExcludePeers); err != nil {
					return err
				}
				rsp.Folders = append(rsp.Folders, FolderState{ID: f.ID, Type: "private", Definition: def})
				rsp.FolderOrder = append(rsp.FolderOrder, f.ID)
			case *tg.DialogFilterChatlist:
				def := &FolderDefinition{Title: f.Title.Text, Emoticon: f.Emoticon}
				if col, ok := f.GetColor(); ok {
					def.Color = &col
				}
				if def.IncludeChatIDs, err = ids(f.IncludePeers); err != nil {
					return err
				}
				if def.PinnedChatIDs, err = ids(f.PinnedPeers); err != nil {
					return err
				}
				rsp.Folders = append(rsp.Folders, FolderState{ID: f.ID, Type: "shared", Definition: def, HasInvites: f.HasMyInvites})
				rsp.FolderOrder = append(rsp.FolderOrder, f.ID)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get folder snapshot: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_chatlist_invite ----

type ChatlistInviteArguments struct {
	Link string `json:"link" jsonschema:"required,description=Shared folder link (t.me/addlist/<slug>) or the slug"`
}

type ChatlistInviteResponse struct {
	Title         string           `json:"title,omitempty"`
	Emoticon      string           `json:"emoticon,omitempty"`
	AlreadyAdded  bool             `json:"already_added"`
	FolderID      int              `json:"folder_id,omitempty"`
	Chats         []kernel.ChatRef `json:"chats,omitempty"`
	AlreadyJoined []kernel.ChatRef `json:"already_joined,omitempty"`
	NotJoinedYet  []kernel.ChatRef `json:"not_joined_yet,omitempty"`
	Hidden        int              `json:"hidden_by_block_list,omitempty"`
}

var (
	addlistRe = regexp.MustCompile(`(?:addlist/|slug=)([A-Za-z0-9_-]+)`)
	slugRe    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

func chatlistSlug(s string) string {
	s = strings.TrimSpace(s)
	if m := addlistRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if slugRe.MatchString(s) {
		return s
	}
	return ""
}

// GetChatlistInvite previews a shared folder link without joining it.
func (c *Module) GetChatlistInvite(args ChatlistInviteArguments) (*mcp.ToolResponse, error) {
	slug := chatlistSlug(args.Link)
	if slug == "" {
		return nil, errors.New("link is not a shared folder slug or t.me/addlist link")
	}
	var rsp ChatlistInviteResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		raw, err := api.ChatlistsCheckChatlistInvite(ctx, slug)
		switch {
		case tgerr.Is(err, "INVITE_SLUG_EXPIRED"):
			return errors.New("the shared folder invite has expired or was revoked")
		case tgerr.Is(err, "INVITE_SLUG_EMPTY", "INVITE_SLUG_INVALID"):
			return errors.New("the shared folder invite is invalid")
		case err != nil:
			return fmt.Errorf("check invite: %w", err)
		}
		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		refs := func(e *kernel.Entities, peers []tg.PeerClass) []kernel.ChatRef {
			out := []kernel.ChatRef{}
			for _, p := range peers {
				kind, id := kernel.PeerKindID(p)
				if !visible(kind, id) {
					rsp.Hidden++
					continue
				}
				ref, ok := e.ChatRef(p)
				if !ok {
					ref = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id)}
				}
				out = append(out, ref)
			}
			return out
		}
		switch v := raw.(type) {
		case *tg.ChatlistsChatlistInvite:
			c.Peers.Add(v.Users, v.Chats)
			rsp.Title, rsp.Emoticon = v.Title.Text, v.Emoticon
			rsp.Chats = refs(kernel.NewEntities(v.Users, v.Chats), v.Peers)
		case *tg.ChatlistsChatlistInviteAlready:
			c.Peers.Add(v.Users, v.Chats)
			e := kernel.NewEntities(v.Users, v.Chats)
			rsp.AlreadyAdded, rsp.FolderID = true, v.FilterID
			rsp.AlreadyJoined = refs(e, v.AlreadyPeers)
			rsp.NotJoinedYet = refs(e, v.MissingPeers)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to check shared folder: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
