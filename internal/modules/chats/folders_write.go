package chats

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Folder write tools (phase 2.4). Deleting a folder is destructive and
// belongs to phase 3.

const maxFolderTitle = 12

// folderRules are the rule names tg_folders reports and these tools accept.
var folderRules = []string{"contacts", "non_contacts", "groups", "channels", "bots", "exclude_muted", "exclude_read", "exclude_archived"}

func ruleFlag(f *tg.DialogFilter, name string) *bool {
	switch name {
	case "contacts":
		return &f.Contacts
	case "non_contacts":
		return &f.NonContacts
	case "groups":
		return &f.Groups
	case "channels":
		return &f.Broadcasts
	case "bots":
		return &f.Bots
	case "exclude_muted":
		return &f.ExcludeMuted
	case "exclude_read":
		return &f.ExcludeRead
	case "exclude_archived":
		return &f.ExcludeArchived
	}
	return nil
}

// applyRules replaces the folder's rules with the given ones.
func applyRules(f *tg.DialogFilter, rules []string) error {
	for _, name := range folderRules {
		*ruleFlag(f, name) = false
	}
	for _, r := range rules {
		flag := ruleFlag(f, strings.ToLower(strings.TrimSpace(r)))
		if flag == nil {
			return fmt.Errorf("unknown rule %q (use %s)", r, strings.Join(folderRules, ", "))
		}
		*flag = true
	}
	return nil
}

// hasContent reports whether Telegram will accept the folder: it needs a
// chat or a chat-type rule.
func hasContent(f *tg.DialogFilter) bool {
	return len(f.IncludePeers)+len(f.PinnedPeers) > 0 || f.Contacts || f.NonContacts || f.Groups || f.Broadcasts || f.Bots
}

func checkFolderTitle(title string) error {
	if t := strings.TrimSpace(title); t == "" || utf8.RuneCountInString(t) > maxFolderTitle {
		return fmt.Errorf("title: 1 to %d characters", maxFolderTitle)
	}
	return nil
}

func folderError(err error) error {
	switch {
	case tgerr.Is(err, "DIALOG_FILTERS_TOO_MUCH", "FILTER_ID_INVALID"):
		return errors.New("Telegram refused: the folder limit is reached (10 without Premium)")
	case tgerr.Is(err, "FILTER_INCLUDE_EMPTY"):
		return errors.New("a folder needs at least one chat or chat-type rule")
	case tgerr.Is(err, "FILTER_TITLE_EMPTY"):
		return errors.New("folder title is empty")
	}
	return fmt.Errorf("update folder: %w", err)
}

// ---- tg_create_folder ----

// nolint:lll
type CreateFolderArguments struct {
	Title    string   `json:"title" jsonschema:"required,description=Folder title (up to 12 characters)"`
	Emoticon string   `json:"emoticon,omitempty" jsonschema:"description=Folder icon emoji"`
	Chats    []string `json:"chats,omitempty" jsonschema:"description=Chats to include: names from tg_dialogs\\, @usernames\\, links or marked ids"`
	Rules    []string `json:"rules,omitempty" jsonschema:"description=Include whole chat types and filters: contacts\\, non_contacts\\, groups\\, channels\\, bots\\, exclude_muted\\, exclude_read\\, exclude_archived"`
}

func (c *Module) CreateFolder(args CreateFolderArguments) (*mcp.ToolResponse, error) {
	if err := checkFolderTitle(args.Title); err != nil {
		return nil, err
	}
	f := &tg.DialogFilter{Title: tg.TextWithEntities{Text: strings.TrimSpace(args.Title)}, Emoticon: strings.TrimSpace(args.Emoticon)}
	if err := applyRules(f, args.Rules); err != nil {
		return nil, err
	}
	if len(args.Chats) == 0 && !hasContent(f) {
		return nil, errors.New("a folder needs at least one chat or chat-type rule (contacts, non_contacts, groups, channels, bots)")
	}

	var rsp FolderInfo
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		folders, err := loadFolders(ctx, api)
		if err != nil {
			return err
		}
		if _, exists := findFolder(folders, f.Title.Text); exists {
			return fmt.Errorf("a folder named %q already exists", f.Title.Text)
		}
		for _, name := range args.Chats {
			p, err := c.ResolveTarget(ctx, api, name, kernel.TierWrite)
			if err != nil {
				return fmt.Errorf("resolve %q: %w", name, err)
			}
			if !containsPeer(f.IncludePeers, p) {
				f.IncludePeers = append(f.IncludePeers, p)
			}
		}
		f.ID = nextFolderID(folders)
		req := &tg.MessagesUpdateDialogFilterRequest{ID: f.ID}
		req.SetFilter(f)
		if _, err := api.MessagesUpdateDialogFilter(ctx, req); err != nil {
			return folderError(err)
		}
		rsp = folder{raw: f}.info()
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create folder: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_update_folder ----

// nolint:lll
type UpdateFolderArguments struct {
	Folder     string   `json:"folder" jsonschema:"required,description=Folder title or id from tg_folders"`
	Title      string   `json:"title,omitempty" jsonschema:"description=New title (up to 12 characters)"`
	Emoticon   string   `json:"emoticon,omitempty" jsonschema:"description=New icon emoji"`
	Rules      []string `json:"rules,omitempty" jsonschema:"description=Replace the rules: contacts\\, non_contacts\\, groups\\, channels\\, bots\\, exclude_muted\\, exclude_read\\, exclude_archived"`
	ClearRules bool     `json:"clear_rules,omitempty" jsonschema:"description=Remove all rules (keeps the chats added by name)"`
}

func (c *Module) UpdateFolder(args UpdateFolderArguments) (*mcp.ToolResponse, error) {
	if args.Title != "" {
		if err := checkFolderTitle(args.Title); err != nil {
			return nil, err
		}
	}
	if args.ClearRules && len(args.Rules) > 0 {
		return nil, errors.New("give rules or clear_rules, not both")
	}
	if args.Title == "" && args.Emoticon == "" && len(args.Rules) == 0 && !args.ClearRules {
		return nil, errors.New("nothing to change: give title, emoticon, rules or clear_rules")
	}

	var rsp FolderInfo
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		folders, err := loadFolders(ctx, api)
		if err != nil {
			return err
		}
		f, ok := findFolder(folders, args.Folder)
		if !ok {
			return fmt.Errorf("folder %q not found", args.Folder)
		}
		if title := strings.TrimSpace(args.Title); title != "" && !strings.EqualFold(title, f.title()) {
			if _, taken := findFolder(folders, title); taken {
				return fmt.Errorf("a folder named %q already exists", title)
			}
		}
		switch v := f.raw.(type) {
		case *tg.DialogFilter:
			if args.Title != "" {
				v.Title = tg.TextWithEntities{Text: strings.TrimSpace(args.Title)}
			}
			if args.Emoticon != "" {
				v.Emoticon = strings.TrimSpace(args.Emoticon)
			}
			if len(args.Rules) > 0 || args.ClearRules {
				if err := applyRules(v, args.Rules); err != nil {
					return err
				}
				if !hasContent(v) {
					return errors.New("the folder would be empty: keep a chat or a chat-type rule")
				}
			}
		case *tg.DialogFilterChatlist:
			if len(args.Rules) > 0 || args.ClearRules {
				return errors.New("shared folders have no rules: only title and emoticon can change")
			}
			if args.Title != "" {
				v.Title = tg.TextWithEntities{Text: strings.TrimSpace(args.Title)}
			}
			if args.Emoticon != "" {
				v.Emoticon = strings.TrimSpace(args.Emoticon)
			}
		}
		req := &tg.MessagesUpdateDialogFilterRequest{ID: f.id()}
		req.SetFilter(f.raw)
		if _, err := api.MessagesUpdateDialogFilter(ctx, req); err != nil {
			return folderError(err)
		}
		rsp = f.info()
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update folder: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_reorder_folders ----

// nolint:lll
type ReorderFoldersArguments struct {
	Order []string `json:"order" jsonschema:"required,description=Folder titles or ids in the new order; folders left out keep their relative order after these"`
}

func (c *Module) ReorderFolders(args ReorderFoldersArguments) (*mcp.ToolResponse, error) {
	if len(args.Order) == 0 {
		return nil, errors.New("order is empty")
	}
	var rsp FoldersResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		folders, err := loadFolders(ctx, api)
		if err != nil {
			return err
		}
		var ordered []folder
		used := map[int]bool{}
		for _, ref := range args.Order {
			f, ok := findFolder(folders, ref)
			if !ok {
				return fmt.Errorf("folder %q not found", ref)
			}
			if used[f.id()] {
				return fmt.Errorf("folder %q is listed twice", ref)
			}
			used[f.id()] = true
			ordered = append(ordered, f)
		}
		for _, f := range folders {
			if !used[f.id()] {
				ordered = append(ordered, f)
			}
		}
		ids := make([]int, len(ordered))
		rsp.Folders = make([]FolderInfo, len(ordered))
		for i, f := range ordered {
			ids[i] = f.id()
			rsp.Folders[i] = f.info()
		}
		if _, err := api.MessagesUpdateDialogFiltersOrder(ctx, ids); err != nil {
			return fmt.Errorf("reorder folders: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to reorder folders: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_delete_folder ----

type DeleteFolderArguments struct {
	Folder string `json:"folder" jsonschema:"required,description=Folder title or id from tg_folders. The chats in it stay"`
	kernel.Confirm
}

func (c *Module) DeleteFolder(args DeleteFolderArguments) (*mcp.ToolResponse, error) {
	var rsp FolderInfo
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		folders, err := loadFolders(ctx, api)
		if err != nil {
			return err
		}
		f, ok := findFolder(folders, args.Folder)
		if !ok {
			return fmt.Errorf("folder %q not found", args.Folder)
		}
		if _, shared := f.raw.(*tg.DialogFilterChatlist); shared {
			return errors.New("this is a shared folder (chat list): leave it in the Telegram app, which also asks whether to leave its chats")
		}
		// An update without a filter deletes the folder.
		if _, err := api.MessagesUpdateDialogFilter(ctx, &tg.MessagesUpdateDialogFilterRequest{ID: f.id()}); err != nil {
			return fmt.Errorf("delete folder: %w", err)
		}
		rsp = f.info()
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete folder: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
