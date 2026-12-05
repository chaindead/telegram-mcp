package admin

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

// Destructive chat management tools (phase 3.2a): create, leave, upgrade
// and edit chats. Every tool needs confirm=true and is hidden by default.

const (
	maxChatTitle  = 128
	maxChatAbout  = 255
	maxNewMembers = 50
)

type ChatChangeResponse struct {
	Done    bool           `json:"done"`
	Chat    kernel.ChatRef `json:"chat"`
	Missing []string       `json:"not_added,omitempty"`
	Note    string         `json:"note,omitempty"`
}

func checkChatTitle(title string) error {
	if t := strings.TrimSpace(title); t == "" || utf8.RuneCountInString(t) > maxChatTitle {
		return fmt.Errorf("title: 1 to %d characters", maxChatTitle)
	}
	return nil
}

func checkAbout(about string) error {
	if n := utf8.RuneCountInString(about); n > maxChatAbout {
		return fmt.Errorf("about is %d characters; Telegram allows %d", n, maxChatAbout)
	}
	return nil
}

// missingNames lists users Telegram could not add (privacy settings).
func missingNames(c *kernel.Client, missing []tg.MissingInvitee) []string {
	var out []string
	for _, m := range missing {
		name := fmt.Sprint(m.UserID)
		if p, ok := c.Peers.Get(kernel.PeerKindUser, m.UserID); ok {
			name = p.Name()
		}
		out = append(out, name)
	}
	return out
}

// ---- tg_create_group / tg_create_channel ----

// nolint:lll
type CreateGroupArguments struct {
	Title      string   `json:"title" jsonschema:"required,description=Group title"`
	Users      []string `json:"users,omitempty" jsonschema:"description=Users to add right away (max 50): names from tg_dialogs\\, @usernames or marked ids. They are added without being asked"`
	About      string   `json:"about,omitempty" jsonschema:"description=Description (supergroups only)"`
	BasicGroup bool     `json:"basic_group,omitempty" jsonschema:"description=Create a basic group instead of a supergroup (needs at least one user)"`
	Forum      bool     `json:"forum,omitempty" jsonschema:"description=Supergroup with topics"`
	kernel.Confirm
}

func (c *Module) CreateGroup(args CreateGroupArguments) (*mcp.ToolResponse, error) {
	if err := checkChatTitle(args.Title); err != nil {
		return nil, err
	}
	if err := checkAbout(args.About); err != nil {
		return nil, err
	}
	if len(args.Users) > maxNewMembers {
		return nil, fmt.Errorf("users: at most %d", maxNewMembers)
	}
	if args.BasicGroup && (len(args.Users) == 0 || args.Forum || args.About != "") {
		return nil, errors.New("a basic group needs at least one user and has no topics or description")
	}

	var rsp ChatChangeResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		users := make([]tg.InputUserClass, 0, len(args.Users))
		for _, name := range args.Users {
			p, err := c.ResolveTarget(ctx, api, name, kernel.TierDestructive)
			if err != nil {
				return fmt.Errorf("resolve %q: %w", name, err)
			}
			u, ok := kernel.InputUser(p)
			if !ok {
				return fmt.Errorf("%q is not a user", name)
			}
			if _, self := p.(*tg.InputPeerSelf); self {
				continue
			}
			users = append(users, u)
		}

		title := strings.TrimSpace(args.Title)
		if args.BasicGroup {
			res, err := api.MessagesCreateChat(ctx, &tg.MessagesCreateChatRequest{Users: users, Title: title})
			if err != nil {
				return createErr("group", err)
			}
			rsp.Chat, _ = kernel.ChatFromUpdates(res.Updates)
			rsp.Missing = missingNames(c.Client, res.MissingInvitees)
			rsp.Done = true
			return nil
		}

		updates, err := api.ChannelsCreateChannel(ctx, &tg.ChannelsCreateChannelRequest{
			Megagroup: true, Forum: args.Forum, Title: title, About: strings.TrimSpace(args.About),
		})
		if err != nil {
			return createErr("group", err)
		}
		c.AddUpdatesPeers(updates)
		ref, ok := kernel.ChatFromUpdates(updates)
		if !ok {
			return errors.New("group created, but Telegram did not return it: see tg_dialogs")
		}
		rsp.Chat, rsp.Done = ref, true
		if len(users) == 0 {
			return nil
		}
		ch, err := c.CachedPeer(kernel.PeerKindChannel, -ref.ChatID-kernel.MarkedChannelBase, "")
		if err != nil {
			return err
		}
		in, _ := kernel.InputChannel(ch)
		res, err := api.ChannelsInviteToChannel(ctx, &tg.ChannelsInviteToChannelRequest{Channel: in, Users: users})
		if err != nil {
			rsp.Note = fmt.Sprintf("group created, but adding users failed: %v", err)
			return nil
		}
		rsp.Missing = missingNames(c.Client, res.MissingInvitees)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create group: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// nolint:lll
type CreateChannelArguments struct {
	Title string `json:"title" jsonschema:"required,description=Channel title"`
	About string `json:"about,omitempty" jsonschema:"description=Channel description"`
	kernel.Confirm
}

func (c *Module) CreateChannel(args CreateChannelArguments) (*mcp.ToolResponse, error) {
	if err := checkChatTitle(args.Title); err != nil {
		return nil, err
	}
	if err := checkAbout(args.About); err != nil {
		return nil, err
	}
	var rsp ChatChangeResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		updates, err := api.ChannelsCreateChannel(ctx, &tg.ChannelsCreateChannelRequest{
			Broadcast: true, Title: strings.TrimSpace(args.Title), About: strings.TrimSpace(args.About),
		})
		if err != nil {
			return createErr("channel", err)
		}
		c.AddUpdatesPeers(updates)
		rsp.Chat, rsp.Done = kernel.ChatFromUpdates(updates)
		rsp.Note = "the channel is private until you set a public username in Telegram"
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create channel: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_leave_chat ----

type LeaveChatArguments struct {
	kernel.ChatArguments
	kernel.Confirm
}

func (c *Module) LeaveChat(args LeaveChatArguments) (*mcp.ToolResponse, error) {
	rsp := ChatChangeResponse{Chat: kernel.ChatRef{Name: args.Chat}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		switch p := peer.(type) {
		case *tg.InputPeerChannel:
			_, err = api.ChannelsLeaveChannel(ctx, &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash})
		case *tg.InputPeerChat:
			_, err = api.MessagesDeleteChatUser(ctx, &tg.MessagesDeleteChatUserRequest{ChatID: p.ChatID, UserID: &tg.InputUserSelf{}})
		default:
			return errors.New("only groups and channels can be left (use tg_delete_chat_history for private chats)")
		}
		if err != nil {
			return fmt.Errorf("leave: %w", err)
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to leave chat: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_upgrade_group_to_supergroup ----

func (c *Module) UpgradeGroup(args LeaveChatArguments) (*mcp.ToolResponse, error) {
	var rsp ChatChangeResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		p, ok := peer.(*tg.InputPeerChat)
		if !ok {
			return errors.New("only basic groups can be upgraded")
		}
		updates, err := api.MessagesMigrateChat(ctx, p.ChatID)
		if err != nil {
			return fmt.Errorf("upgrade: %w", err)
		}
		c.AddUpdatesPeers(updates)
		// The result carries the old chat and the new supergroup.
		var chats []tg.ChatClass
		if u, ok := updates.(*tg.Updates); ok {
			chats = u.Chats
		}
		e := kernel.NewEntities(nil, chats)
		for _, cc := range chats {
			if ch, ok := cc.(*tg.Channel); ok {
				rsp.Chat, _ = e.ChatRef(&tg.PeerChannel{ChannelID: ch.ID})
			}
		}
		rsp.Done = true
		rsp.Note = "the group now has a new chat_id; the old one no longer works"
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upgrade group: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_edit_chat_title / tg_edit_chat_about ----

// nolint:lll
type EditTitleArguments struct {
	Chat  string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Title string `json:"title" jsonschema:"required,description=New title"`
	kernel.Confirm
}

func (c *Module) EditChatTitle(args EditTitleArguments) (*mcp.ToolResponse, error) {
	if err := checkChatTitle(args.Title); err != nil {
		return nil, err
	}
	title := strings.TrimSpace(args.Title)
	return c.chatEdit(args.Chat, "edit title", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		var err error
		switch p := peer.(type) {
		case *tg.InputPeerChannel:
			_, err = api.ChannelsEditTitle(ctx, &tg.ChannelsEditTitleRequest{Channel: &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}, Title: title})
		case *tg.InputPeerChat:
			_, err = api.MessagesEditChatTitle(ctx, &tg.MessagesEditChatTitleRequest{ChatID: p.ChatID, Title: title})
		default:
			return errors.New("only groups and channels have a title")
		}
		return err
	})
}

// nolint:lll
type EditAboutArguments struct {
	Chat  string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	About string `json:"about" jsonschema:"description=New description (up to 255 characters); empty removes it"`
	kernel.Confirm
}

func (c *Module) EditChatAbout(args EditAboutArguments) (*mcp.ToolResponse, error) {
	if err := checkAbout(args.About); err != nil {
		return nil, err
	}
	return c.chatEdit(args.Chat, "edit description", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		switch peer.(type) {
		case *tg.InputPeerChannel, *tg.InputPeerChat:
		default:
			return errors.New("only groups and channels have a description")
		}
		_, err := api.MessagesEditChatAbout(ctx, &tg.MessagesEditChatAboutRequest{Peer: peer, About: strings.TrimSpace(args.About)})
		return err
	})
}

// chatEdit resolves a group or channel and runs one change on it.
func (c *Module) chatEdit(chat, what string, fn func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error) (*mcp.ToolResponse, error) {
	rsp := ChatChangeResponse{Chat: kernel.ChatRef{Name: chat}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		kind, id := kernel.InputPeerKindID(peer)
		name, title := c.DescribeInputPeer(peer)
		rsp.Chat = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id), Name: name, Title: title}
		if err := fn(ctx, api, peer); err != nil {
			if kernel.IsNotModified(err) {
				rsp.Done, rsp.Note = true, "already like that: nothing changed"
				return nil
			}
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

// ---- tg_edit_chat_photo / tg_delete_chat_photo ----

// nolint:lll
type EditChatPhotoArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	File string `json:"file" jsonschema:"required,description=jpg or png inside the upload folder (see tg_list_upload_files)"`
	kernel.Confirm
}

func setChatPhoto(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, photo tg.InputChatPhotoClass) error {
	var err error
	switch p := peer.(type) {
	case *tg.InputPeerChannel:
		_, err = api.ChannelsEditPhoto(ctx, &tg.ChannelsEditPhotoRequest{Channel: &tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}, Photo: photo})
	case *tg.InputPeerChat:
		_, err = api.MessagesEditChatPhoto(ctx, &tg.MessagesEditChatPhotoRequest{ChatID: p.ChatID, Photo: photo})
	default:
		return errors.New("only groups and channels have a chat photo")
	}
	return err
}

func (c *Module) EditChatPhoto(args EditChatPhotoArguments) (*mcp.ToolResponse, error) {
	uf, err := c.UploadPath(args.File)
	if err != nil {
		return nil, err
	}
	if ext := strings.ToLower(uf.Name[strings.LastIndex(uf.Name, ".")+1:]); ext != "jpg" && ext != "jpeg" && ext != "png" {
		return nil, errors.New("a chat photo must be a jpg or png file")
	}
	return c.chatEdit(args.Chat, "edit photo", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		if _, ok := peer.(*tg.InputPeerUser); ok {
			return errors.New("only groups and channels have a chat photo")
		}
		f, err := kernel.NewUploader(api).FromPath(ctx, uf.Path)
		if err != nil {
			return fmt.Errorf("upload: %w", err)
		}
		photo := &tg.InputChatUploadedPhoto{}
		photo.SetFile(f)
		return setChatPhoto(ctx, api, peer, photo)
	})
}

func (c *Module) DeleteChatPhoto(args LeaveChatArguments) (*mcp.ToolResponse, error) {
	return c.chatEdit(args.Chat, "delete photo", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		return setChatPhoto(ctx, api, peer, &tg.InputChatPhotoEmpty{})
	})
}

// ---- tg_delete_forum_topic ----

func (c *Module) DeleteForumTopic(args DeleteTopicArguments) (*mcp.ToolResponse, error) {
	if args.TopicID == 1 {
		return nil, errors.New("the General topic cannot be deleted")
	}
	return c.chatEdit(args.Chat, "delete topic", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		ch, ok := kernel.InputChannel(peer)
		if !ok {
			return errors.New("topics exist only in supergroups")
		}
		for i := 0; i < kernel.MaxHistoryRounds; i++ {
			res, err := api.ChannelsDeleteTopicHistory(ctx, &tg.ChannelsDeleteTopicHistoryRequest{Channel: ch, TopMsgID: args.TopicID})
			if err != nil {
				return err
			}
			if res.Offset == 0 {
				return nil
			}
		}
		return errors.New("very long topic: part was deleted, run the tool again to continue")
	})
}

type DeleteTopicArguments struct {
	kernel.TopicArguments
	kernel.Confirm
}

// createErr explains Telegram's internal errors on create: the chat is often
// created anyway, and retrying blindly makes a duplicate.
func createErr(what string, err error) error {
	if tgerr.Is(err, "RPC_CALL_FAIL") || tgerr.IsCode(err, 500) {
		return fmt.Errorf("Telegram had an internal error, but the %s may have been created anyway: check tg_list_chats before trying again (%w)", what, err)
	}
	return fmt.Errorf("create %s: %w", what, err)
}
