package chats

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/pkg/errors"
	"github.com/rs/zerolog/log"
)

// nolint:lll
type FoldersArguments struct {
	Folder string `json:"folder,omitempty" jsonschema:"description=Folder title or id. When set\\, lists the chats explicitly added to that folder"`
}

// nolint:lll
type FolderEditArguments struct {
	Folder string   `json:"folder" jsonschema:"required,description=Folder title (case-insensitive) or id from tg_folders"`
	Names  []string `json:"names" jsonschema:"required,description=Dialog names from tg_dialogs (username\\, usr[id:hash]\\, cht[id] or chn[id:hash])"`
	Create bool     `json:"create,omitempty" jsonschema:"description=Create the folder with this title if it does not exist (tg_folder_add only)"`
}

type FolderChat struct {
	Name   string `json:"name"`
	Title  string `json:"title,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
}

type FolderInfo struct {
	ID       int          `json:"id"`
	Title    string       `json:"title"`
	Emoticon string       `json:"emoticon,omitempty"`
	Shared   bool         `json:"shared,omitempty"`
	Included int          `json:"included_chats"`
	Excluded int          `json:"excluded_chats,omitempty"`
	Rules    []string     `json:"rules,omitempty"`
	Chats    []FolderChat `json:"chats,omitempty"`
}

type FoldersResponse struct {
	Folders []FolderInfo `json:"folders"`
}

type FolderEditResponse struct {
	Folder  string   `json:"folder"`
	Created bool     `json:"created,omitempty"`
	Changed []string `json:"changed,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
}

// folder is an editable view of DialogFilter and DialogFilterChatlist.
type folder struct {
	raw tg.DialogFilterClass
}

func (f folder) id() int {
	switch v := f.raw.(type) {
	case *tg.DialogFilter:
		return v.ID
	case *tg.DialogFilterChatlist:
		return v.ID
	}
	return 0
}

func (f folder) title() string {
	switch v := f.raw.(type) {
	case *tg.DialogFilter:
		return v.Title.Text
	case *tg.DialogFilterChatlist:
		return v.Title.Text
	}
	return ""
}

func (f folder) include() *[]tg.InputPeerClass {
	switch v := f.raw.(type) {
	case *tg.DialogFilter:
		return &v.IncludePeers
	case *tg.DialogFilterChatlist:
		return &v.IncludePeers
	}
	return nil
}

func (f folder) pinned() *[]tg.InputPeerClass {
	switch v := f.raw.(type) {
	case *tg.DialogFilter:
		return &v.PinnedPeers
	case *tg.DialogFilterChatlist:
		return &v.PinnedPeers
	}
	return nil
}

func (f folder) exclude() *[]tg.InputPeerClass {
	if v, ok := f.raw.(*tg.DialogFilter); ok {
		return &v.ExcludePeers
	}
	return nil
}

func (f folder) info() FolderInfo {
	info := FolderInfo{ID: f.id(), Title: f.title()}
	info.Included = len(*f.include()) + len(*f.pinned())

	switch v := f.raw.(type) {
	case *tg.DialogFilter:
		info.Emoticon = v.Emoticon
		info.Excluded = len(v.ExcludePeers)
		for _, r := range []struct {
			on   bool
			name string
		}{
			{v.Contacts, "contacts"}, {v.NonContacts, "non_contacts"}, {v.Groups, "groups"},
			{v.Broadcasts, "channels"}, {v.Bots, "bots"}, {v.ExcludeMuted, "exclude_muted"},
			{v.ExcludeRead, "exclude_read"}, {v.ExcludeArchived, "exclude_archived"},
		} {
			if r.on {
				info.Rules = append(info.Rules, r.name)
			}
		}
	case *tg.DialogFilterChatlist:
		info.Emoticon = v.Emoticon
		info.Shared = true
	}

	return info
}

func samePeer(a, b tg.InputPeerClass) bool {
	ak, aid := kernel.InputPeerKindID(a)
	bk, bid := kernel.InputPeerKindID(b)
	return ak != "" && ak == bk && aid == bid
}

func containsPeer(list []tg.InputPeerClass, p tg.InputPeerClass) bool {
	for _, x := range list {
		if samePeer(x, p) {
			return true
		}
	}
	return false
}

func withoutPeer(list []tg.InputPeerClass, p tg.InputPeerClass) ([]tg.InputPeerClass, bool) {
	out := list[:0:0]
	removed := false
	for _, x := range list {
		if samePeer(x, p) {
			removed = true
			continue
		}
		out = append(out, x)
	}
	return out, removed
}

func loadFolders(ctx context.Context, api *tg.Client) ([]folder, error) {
	res, err := api.MessagesGetDialogFilters(ctx)
	if err != nil {
		return nil, fmt.Errorf("get folders: %w", err)
	}

	var out []folder
	for _, f := range res.Filters {
		switch f.(type) {
		case *tg.DialogFilter, *tg.DialogFilterChatlist:
			out = append(out, folder{raw: f})
		}
	}
	return out, nil
}

func findFolder(folders []folder, ref string) (folder, bool) {
	ref = strings.TrimSpace(ref)
	if id, err := strconv.Atoi(ref); err == nil {
		for _, f := range folders {
			if f.id() == id {
				return f, true
			}
		}
	}
	for _, f := range folders {
		if strings.EqualFold(strings.TrimSpace(f.title()), ref) {
			return f, true
		}
	}
	return folder{}, false
}

// nextFolderID returns the lowest free folder id. Telegram accepts 2 to 255;
// 0 and 1 are reserved ("All chats" and the archive).
func nextFolderID(folders []folder) int {
	used := map[int]bool{}
	for _, f := range folders {
		used[f.id()] = true
	}
	id := 2
	for used[id] {
		id++
	}
	return id
}

// GetFolders lists chat folders, or the chats added to one folder.
func (c *Module) GetFolders(args FoldersArguments) (*mcp.ToolResponse, error) {
	var rsp FoldersResponse
	if err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		folders, err := loadFolders(ctx, api)
		if err != nil {
			return err
		}

		if args.Folder == "" {
			for _, f := range folders {
				rsp.Folders = append(rsp.Folders, f.info())
			}
			return nil
		}

		f, ok := findFolder(folders, args.Folder)
		if !ok {
			return fmt.Errorf("folder %q not found", args.Folder)
		}

		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		c.fillTitles(ctx, api, append(append([]tg.InputPeerClass{}, *f.pinned()...), *f.include()...))

		info := f.info()
		for _, p := range *f.pinned() {
			if kind, id := kernel.InputPeerKindID(p); !visible(kind, id) {
				continue
			}
			name, title := c.DescribeInputPeer(p)
			info.Chats = append(info.Chats, FolderChat{Name: name, Title: title, Pinned: true})
		}
		for _, p := range *f.include() {
			if kind, id := kernel.InputPeerKindID(p); !visible(kind, id) {
				continue
			}
			name, title := c.DescribeInputPeer(p)
			info.Chats = append(info.Chats, FolderChat{Name: name, Title: title})
		}
		rsp.Folders = []FolderInfo{info}

		return nil
	}); err != nil {
		return nil, errors.Wrap(err, "failed to get folders")
	}

	return kernel.JSONResponse(rsp)
}

// AddToFolder adds dialogs to a folder, optionally creating the folder.
func (c *Module) AddToFolder(args FolderEditArguments) (*mcp.ToolResponse, error) {
	return c.editFolder(args, true)
}

// RemoveFromFolder removes dialogs from a folder. It never deletes the folder.
func (c *Module) RemoveFromFolder(args FolderEditArguments) (*mcp.ToolResponse, error) {
	args.Create = false
	return c.editFolder(args, false)
}

func (c *Module) editFolder(args FolderEditArguments, add bool) (*mcp.ToolResponse, error) {
	if len(args.Names) == 0 {
		return nil, errors.New("names is empty")
	}

	rsp := FolderEditResponse{Folder: args.Folder}
	if err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		folders, err := loadFolders(ctx, api)
		if err != nil {
			return err
		}

		f, ok := findFolder(folders, args.Folder)
		switch {
		case ok:
		case add && args.Create:
			title := strings.TrimSpace(args.Folder)
			if title == "" {
				return errors.New("folder title is empty")
			}
			f = folder{raw: &tg.DialogFilter{ID: nextFolderID(folders), Title: tg.TextWithEntities{Text: title}}}
			rsp.Created = true
		default:
			return fmt.Errorf("folder %q not found (pass create=true to create it)", args.Folder)
		}
		rsp.Folder = f.title()

		for _, name := range args.Names {
			p, err := c.ResolveTarget(ctx, api, name, kernel.TierWrite)
			if err != nil {
				return fmt.Errorf("resolve %q: %w", name, err)
			}

			if add {
				if ex := f.exclude(); ex != nil {
					*ex, _ = withoutPeer(*ex, p)
				}
				if containsPeer(*f.include(), p) || containsPeer(*f.pinned(), p) {
					rsp.Skipped = append(rsp.Skipped, name)
					continue
				}
				*f.include() = append(*f.include(), p)
				rsp.Changed = append(rsp.Changed, name)
				continue
			}

			var removedInc, removedPin bool
			*f.include(), removedInc = withoutPeer(*f.include(), p)
			*f.pinned(), removedPin = withoutPeer(*f.pinned(), p)
			if removedInc || removedPin {
				rsp.Changed = append(rsp.Changed, name)
			} else {
				rsp.Skipped = append(rsp.Skipped, name)
			}
		}

		if len(rsp.Changed) == 0 && !rsp.Created {
			return nil
		}

		if _, err := api.MessagesUpdateDialogFilter(ctx, &tg.MessagesUpdateDialogFilterRequest{
			ID:     f.id(),
			Filter: f.raw,
		}); err != nil {
			return fmt.Errorf("update folder: %w", err)
		}

		return nil
	}); err != nil {
		return nil, errors.Wrap(err, "failed to edit folder")
	}

	return kernel.JSONResponse(rsp)
}

// fillTitles loads names and titles of peers the cache does not know yet
// (one messages.getPeerDialogs request per 100 peers). Errors are only logged.
func (c *Module) fillTitles(ctx context.Context, api *tg.Client, peers []tg.InputPeerClass) {
	var missing []tg.InputDialogPeerClass
	for _, p := range peers {
		kind, id := kernel.InputPeerKindID(p)
		if cached, ok := c.Peers.Get(kind, id); ok && cached.Title != "" {
			continue
		}
		missing = append(missing, &tg.InputDialogPeer{Peer: p})
	}

	for len(missing) > 0 {
		batch := missing
		if len(batch) > 100 {
			batch = batch[:100]
		}
		missing = missing[len(batch):]

		res, err := api.MessagesGetPeerDialogs(ctx, batch)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to load folder chat titles")
			return
		}
		c.Peers.Add(res.Users, res.Chats)
	}
}
