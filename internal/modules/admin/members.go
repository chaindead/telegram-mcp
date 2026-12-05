package admin

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// Destructive member and admin tools (phase 3.2b). They change what other
// people can do, so each needs confirm=true and is hidden by default.

const maxInvitesPerCall = 20

// defaultAdminRights is what tg_promote_admin grants when no rights are given.
// Adding other admins is never granted unless asked for.
var defaultAdminRights = []string{"change_info", "delete_messages", "ban_users", "invite_users", "pin_messages", "manage_topics", "manage_call", "other"}

// setBoolFields sets the named bool fields (snake_case) of a rights struct.
func setBoolFields(ptr any, names []string) error {
	rv := reflect.ValueOf(ptr).Elem()
	byName := map[string]reflect.Value{}
	var known []string
	for i := 0; i < rv.NumField(); i++ {
		if f := rv.Field(i); f.Kind() == reflect.Bool {
			n := kernel.Snake(rv.Type().Field(i).Name)
			byName[n] = f
			known = append(known, n)
		}
	}
	for _, n := range names {
		f, ok := byName[strings.ToLower(strings.TrimSpace(n))]
		if !ok {
			sort.Strings(known)
			return fmt.Errorf("unknown right %q (use %s)", n, strings.Join(known, ", "))
		}
		f.SetBool(true)
	}
	return nil
}

// groupAndUser resolves a group (basic or super) and a user in it.
func (c *Module) groupAndUser(ctx context.Context, api *tg.Client, chat, user string) (tg.InputPeerClass, tg.InputPeerClass, tg.InputUserClass, error) {
	peer, err := c.ResolveTarget(ctx, api, chat, kernel.TierDestructive)
	if err != nil {
		return nil, nil, nil, err
	}
	switch peer.(type) {
	case *tg.InputPeerChannel, *tg.InputPeerChat:
	default:
		return nil, nil, nil, errors.New("this works only in groups and channels")
	}
	up, err := c.ResolveTarget(ctx, api, user, kernel.TierDestructive)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("user: %w", err)
	}
	if _, self := up.(*tg.InputPeerSelf); self {
		return nil, nil, nil, errors.New("this cannot be done to yourself")
	}
	u, ok := kernel.InputUser(up)
	if !ok {
		return nil, nil, nil, errors.New("user: not a user")
	}
	return peer, up, u, nil
}

type MemberResponse struct {
	Done bool           `json:"done"`
	Chat kernel.ChatRef `json:"chat"`
	User string         `json:"user,omitempty"`
	Note string         `json:"note,omitempty"`
}

// memberAction runs one change on a member of a group.
func (c *Module) memberAction(chat, user, what string, fn func(ctx context.Context, api *tg.Client, peer, up tg.InputPeerClass, u tg.InputUserClass, rsp *MemberResponse) error) (*mcp.ToolResponse, error) {
	rsp := MemberResponse{User: user}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, up, u, err := c.groupAndUser(ctx, api, chat, user)
		if err != nil {
			return err
		}
		kind, id := kernel.InputPeerKindID(peer)
		name, title := c.DescribeInputPeer(peer)
		rsp.Chat = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id), Name: name, Title: title}
		if err := fn(ctx, api, peer, up, u, &rsp); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to %s: %w", what, err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_invite_to_group ----

// nolint:lll
type InviteArguments struct {
	Chat  string   `json:"chat" jsonschema:"required,description=Group or channel: name from tg_dialogs\\, @username\\, link or marked id"`
	Users []string `json:"users" jsonschema:"required,description=Users to add (max 20). They are added without being asked; Telegram skips people whose privacy settings forbid it"`
	kernel.Confirm
}

type InviteResponse struct {
	Chat    kernel.ChatRef `json:"chat"`
	Invited []string       `json:"invited"`
	Missing []string       `json:"not_added,omitempty"`
}

func (c *Module) InviteToGroup(args InviteArguments) (*mcp.ToolResponse, error) {
	if len(args.Users) == 0 || len(args.Users) > maxInvitesPerCall {
		return nil, fmt.Errorf("users: give 1 to %d", maxInvitesPerCall)
	}
	rsp := InviteResponse{Invited: []string{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		kind, id := kernel.InputPeerKindID(peer)
		name, title := c.DescribeInputPeer(peer)
		rsp.Chat = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id), Name: name, Title: title}

		users := make([]tg.InputUserClass, 0, len(args.Users))
		for _, n := range args.Users {
			up, err := c.ResolveTarget(ctx, api, n, kernel.TierDestructive)
			if err != nil {
				return fmt.Errorf("resolve %q: %w", n, err)
			}
			u, ok := kernel.InputUser(up)
			if _, self := up.(*tg.InputPeerSelf); !ok || self {
				return fmt.Errorf("%q is not another user", n)
			}
			users = append(users, u)
		}

		var missing []tg.MissingInvitee
		switch p := peer.(type) {
		case *tg.InputPeerChannel:
			res, err := api.ChannelsInviteToChannel(ctx, &tg.ChannelsInviteToChannelRequest{
				Channel: &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}, Users: users})
			if err != nil {
				return fmt.Errorf("invite: %w", err)
			}
			missing = res.MissingInvitees
		case *tg.InputPeerChat:
			for _, u := range users {
				res, err := api.MessagesAddChatUser(ctx, &tg.MessagesAddChatUserRequest{ChatID: p.ChatID, UserID: u, FwdLimit: 100})
				if err != nil {
					return fmt.Errorf("invite: %w", err)
				}
				missing = append(missing, res.MissingInvitees...)
			}
		default:
			return errors.New("users can be added only to groups and channels")
		}
		rsp.Missing = missingNames(c.Client, missing)
		skipped := map[string]bool{}
		for _, m := range rsp.Missing {
			skipped[m] = true
		}
		for i, u := range users {
			if iu, ok := u.(*tg.InputUser); ok {
				if p, ok := c.Peers.Get(kernel.PeerKindUser, iu.UserID); ok && skipped[p.Name()] {
					continue
				}
				if skipped[fmt.Sprint(iu.UserID)] {
					continue
				}
			}
			rsp.Invited = append(rsp.Invited, args.Users[i])
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to invite: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_promote_admin / tg_edit_admin_rights / tg_demote_admin ----

// nolint:lll
type PromoteArguments struct {
	Chat   string   `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	User   string   `json:"user" jsonschema:"required,description=Member to promote: name from tg_dialogs\\, @username or marked id"`
	Rights []string `json:"rights,omitempty" jsonschema:"description=Admin rights (supergroups and channels): change_info\\, post_messages\\, edit_messages\\, delete_messages\\, ban_users\\, invite_users\\, pin_messages\\, add_admins\\, anonymous\\, manage_call\\, other\\, manage_topics\\, post_stories\\, edit_stories\\, delete_stories. Default: change_info\\, delete_messages\\, ban_users\\, invite_users\\, pin_messages\\, manage_topics\\, manage_call\\, other"`
	Title  string   `json:"title,omitempty" jsonschema:"description=Custom admin title shown next to the name (up to 16 characters)"`
	kernel.Confirm
}

func (c *Module) setAdmin(args PromoteArguments, promote bool, what string) (*mcp.ToolResponse, error) {
	var rights tg.ChatAdminRights
	if promote {
		names := args.Rights
		if len(names) == 0 {
			names = defaultAdminRights
		}
		if err := setBoolFields(&rights, names); err != nil {
			return nil, err
		}
	}
	if len([]rune(args.Title)) > 16 {
		return nil, errors.New("title: up to 16 characters")
	}
	return c.memberAction(args.Chat, args.User, what, func(ctx context.Context, api *tg.Client, peer, _ tg.InputPeerClass, u tg.InputUserClass, rsp *MemberResponse) error {
		switch p := peer.(type) {
		case *tg.InputPeerChannel:
			_, err := api.ChannelsEditAdmin(ctx, &tg.ChannelsEditAdminRequest{
				Channel: &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}, UserID: u, AdminRights: rights, Rank: strings.TrimSpace(args.Title)})
			return err
		case *tg.InputPeerChat:
			if len(args.Rights) > 0 || args.Title != "" {
				rsp.Note = "basic groups have no separate rights or titles: the user is simply admin or not"
			}
			_, err := api.MessagesEditChatAdmin(ctx, &tg.MessagesEditChatAdminRequest{ChatID: p.ChatID, UserID: u, IsAdmin: promote})
			return err
		}
		return nil
	})
}

func (c *Module) PromoteAdmin(args PromoteArguments) (*mcp.ToolResponse, error) {
	return c.setAdmin(args, true, "promote admin")
}

// EditAdminRights replaces an admin's rights; rights are required.
func (c *Module) EditAdminRights(args PromoteArguments) (*mcp.ToolResponse, error) {
	if len(args.Rights) == 0 {
		return nil, errors.New("rights: give the full new list (use tg_demote_admin to remove all)")
	}
	return c.setAdmin(args, true, "edit admin rights")
}

type MemberArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	User string `json:"user" jsonschema:"required,description=Member: name from tg_dialogs\\, @username or marked id"`
	kernel.Confirm
}

func (c *Module) DemoteAdmin(args MemberArguments) (*mcp.ToolResponse, error) {
	return c.setAdmin(PromoteArguments{Chat: args.Chat, User: args.User}, false, "demote admin")
}

// ---- tg_ban_user / tg_unban_user / tg_remove_user ----

// nolint:lll
type BanArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Supergroup or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	User string `json:"user" jsonschema:"required,description=Member: name from tg_dialogs\\, @username or marked id"`
	For  string `json:"for,omitempty" jsonschema:"description=How long: e.g. 1h\\, 2d; empty bans forever"`
	kernel.Confirm
}

func editBanned(ctx context.Context, api *tg.Client, peer, user tg.InputPeerClass, rights tg.ChatBannedRights) error {
	p, ok := peer.(*tg.InputPeerChannel)
	if !ok {
		return errors.New("basic groups have no ban list: use tg_remove_user, or upgrade the group")
	}
	_, err := api.ChannelsEditBanned(ctx, &tg.ChannelsEditBannedRequest{
		Channel: &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}, Participant: user, BannedRights: rights})
	return err
}

func (c *Module) BanUser(args BanArguments) (*mcp.ToolResponse, error) {
	until := 0
	if args.For != "" {
		u, err := kernel.MuteUntil(args.For, time.Now())
		if err != nil {
			return nil, err
		}
		until = u
	}
	return c.memberAction(args.Chat, args.User, "ban user", func(ctx context.Context, api *tg.Client, peer, up tg.InputPeerClass, _ tg.InputUserClass, rsp *MemberResponse) error {
		if until != 0 && until != kernel.MuteForever {
			rsp.Note = "banned until " + kernel.FormatTime(until)
		}
		if until == kernel.MuteForever {
			until = 0
		}
		return editBanned(ctx, api, peer, up, tg.ChatBannedRights{ViewMessages: true, UntilDate: until})
	})
}

func (c *Module) UnbanUser(args MemberArguments) (*mcp.ToolResponse, error) {
	return c.memberAction(args.Chat, args.User, "unban user", func(ctx context.Context, api *tg.Client, peer, up tg.InputPeerClass, _ tg.InputUserClass, rsp *MemberResponse) error {
		rsp.Note = "unbanned: they can join again but are not added back"
		return editBanned(ctx, api, peer, up, tg.ChatBannedRights{})
	})
}

// RemoveUser removes a member without banning them for good.
func (c *Module) RemoveUser(args MemberArguments) (*mcp.ToolResponse, error) {
	return c.memberAction(args.Chat, args.User, "remove user", func(ctx context.Context, api *tg.Client, peer, up tg.InputPeerClass, u tg.InputUserClass, rsp *MemberResponse) error {
		if p, ok := peer.(*tg.InputPeerChat); ok {
			_, err := api.MessagesDeleteChatUser(ctx, &tg.MessagesDeleteChatUserRequest{ChatID: p.ChatID, UserID: u})
			return err
		}
		// Supergroups have no plain kick: ban, then lift the ban.
		if err := editBanned(ctx, api, peer, up, tg.ChatBannedRights{ViewMessages: true}); err != nil {
			return err
		}
		rsp.Note = "removed; they can join again"
		return editBanned(ctx, api, peer, up, tg.ChatBannedRights{})
	})
}

// ---- tg_set_default_chat_permissions ----

// nolint:lll
type DefaultPermissionsArguments struct {
	Chat string   `json:"chat" jsonschema:"required,description=Group you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Deny []string `json:"deny" jsonschema:"description=What members may NOT do; replaces the current list (empty allows everything): send_messages\\, send_media\\, send_stickers\\, send_gifs\\, send_games\\, send_inline\\, embed_links\\, send_polls\\, change_info\\, invite_users\\, pin_messages\\, manage_topics\\, send_photos\\, send_videos\\, send_roundvideos\\, send_audios\\, send_voices\\, send_docs\\, send_plain"`
	kernel.Confirm
}

func (c *Module) SetDefaultChatPermissions(args DefaultPermissionsArguments) (*mcp.ToolResponse, error) {
	var rights tg.ChatBannedRights
	for _, d := range args.Deny {
		if strings.EqualFold(strings.TrimSpace(d), "view_messages") {
			return nil, errors.New("view_messages cannot be denied to everyone")
		}
	}
	if err := setBoolFields(&rights, args.Deny); err != nil {
		return nil, err
	}
	return c.chatEdit(args.Chat, "set permissions", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		switch peer.(type) {
		case *tg.InputPeerChannel, *tg.InputPeerChat:
		default:
			return errors.New("permissions exist only in groups")
		}
		_, err := api.MessagesEditChatDefaultBannedRights(ctx, &tg.MessagesEditChatDefaultBannedRightsRequest{Peer: peer, BannedRights: rights})
		return err
	})
}

// ---- tg_toggle_slow_mode ----

var slowModeSeconds = []int{0, 10, 30, 60, 300, 900, 3600}

// nolint:lll
type SlowModeArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Supergroup you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Seconds int    `json:"seconds" jsonschema:"description=Delay between a member's messages: 0 (off)\\, 10\\, 30\\, 60\\, 300\\, 900 or 3600"`
	kernel.Confirm
}

func (c *Module) ToggleSlowMode(args SlowModeArguments) (*mcp.ToolResponse, error) {
	valid := false
	for _, s := range slowModeSeconds {
		valid = valid || s == args.Seconds
	}
	if !valid {
		return nil, errors.New("seconds must be 0, 10, 30, 60, 300, 900 or 3600")
	}
	return c.chatEdit(args.Chat, "set slow mode", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		ch, ok := kernel.InputChannel(peer)
		if !ok {
			return errors.New("slow mode exists only in supergroups")
		}
		_, err := api.ChannelsToggleSlowMode(ctx, &tg.ChannelsToggleSlowModeRequest{Channel: ch, Seconds: args.Seconds})
		return err
	})
}
