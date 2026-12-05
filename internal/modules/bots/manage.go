package bots

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	mcp "github.com/metoro-io/mcp-golang"
)

// nolint:lll
type BotChatArguments struct {
	Bot  string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat string `json:"chat" jsonschema:"required,description=Chat: channel or group @username\\, t.me link or id (-100… for channels and supergroups)"`
}

// botMember is a ChatMember of the Bot API, shortened.
type botMember struct {
	User struct {
		ID        int64  `json:"id"`
		IsBot     bool   `json:"is_bot"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Username  string `json:"username"`
	} `json:"user"`
	Status      string `json:"status"`
	CustomTitle string `json:"custom_title"`
	UntilDate   int64  `json:"until_date"`
}

// BotMemberInfo is one member as the tools report it.
type BotMemberInfo struct {
	UserID   int64    `json:"user_id"`
	Name     string   `json:"name"`
	Username string   `json:"username,omitempty"`
	Bot      bool     `json:"bot,omitempty"`
	Status   string   `json:"status"`
	Title    string   `json:"title,omitempty"`
	Rights   []string `json:"rights,omitempty"`
	Until    string   `json:"until,omitempty"`
}

// memberInfo shortens a ChatMember: every can_* flag that is true becomes a
// right.
func memberInfo(raw json.RawMessage) BotMemberInfo {
	var m botMember
	_ = json.Unmarshal(raw, &m)
	var flags map[string]any
	_ = json.Unmarshal(raw, &flags)
	info := BotMemberInfo{
		UserID:   m.User.ID,
		Name:     strings.TrimSpace(m.User.FirstName + " " + m.User.LastName),
		Username: m.User.Username,
		Bot:      m.User.IsBot,
		Status:   m.Status,
		Title:    m.CustomTitle,
	}
	for k, v := range flags {
		if b, ok := v.(bool); ok && b && strings.HasPrefix(k, "can_") {
			info.Rights = append(info.Rights, strings.TrimPrefix(k, "can_"))
		}
	}
	sort.Strings(info.Rights)
	if m.UntilDate > 0 {
		info.Until = time.Unix(m.UntilDate, 0).Format(time.DateTime)
	}
	return info
}

// ---- tg_bot_get_chat ----

// BotChatResponse is a chat as the bot sees it.
type BotChatResponse struct {
	Bot         string          `json:"bot"`
	Chat        json.RawMessage `json:"chat"`
	MemberCount int             `json:"member_count,omitempty"`
	BotStatus   BotMemberInfo   `json:"bot_status"`
}

// GetChat returns a chat's profile, member count and what the bot may do there.
func (c *Module) GetChat(args BotChatArguments) (*mcp.ToolResponse, error) {
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierRead)
	if err != nil {
		return nil, err
	}
	raw, err := c.callTimeout(b, "getChat", map[string]any{"chat_id": chat.param})
	if err != nil {
		return nil, err
	}
	// Photos and other file ids are noise for a reader.
	var full map[string]json.RawMessage
	if err := json.Unmarshal(raw, &full); err == nil {
		for _, k := range []string{"photo", "pinned_message", "available_reactions", "accent_color_id", "max_reaction_count", "background_custom_emoji_id"} {
			delete(full, k)
		}
		raw, _ = json.Marshal(full)
	}
	rsp := BotChatResponse{Bot: b.handle(), Chat: raw}
	if n, err := c.callTimeout(b, "getChatMemberCount", map[string]any{"chat_id": chat.param}); err == nil {
		_ = json.Unmarshal(n, &rsp.MemberCount)
	}
	if m, err := c.callTimeout(b, "getChatMember", map[string]any{"chat_id": chat.param, "user_id": b.id()}); err == nil {
		rsp.BotStatus = memberInfo(m)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_bot_get_chat_admins ----

type BotMembersResponse struct {
	Bot     string          `json:"bot"`
	Members []BotMemberInfo `json:"members"`
}

// GetChatAdmins lists the creator and admins of a chat with their rights.
func (c *Module) GetChatAdmins(args BotChatArguments) (*mcp.ToolResponse, error) {
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierRead)
	if err != nil {
		return nil, err
	}
	raw, err := c.callTimeout(b, "getChatAdministrators", map[string]any{"chat_id": chat.param})
	if err != nil {
		return nil, err
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("getChatAdministrators: %w", err)
	}
	rsp := BotMembersResponse{Bot: b.handle(), Members: []BotMemberInfo{}}
	for _, m := range list {
		rsp.Members = append(rsp.Members, memberInfo(m))
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_bot_get_chat_member ----

// nolint:lll
type BotMemberArguments struct {
	Bot    string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat   string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…)"`
	UserID int64  `json:"user_id" jsonschema:"required,description=Numeric user id (the Bot API cannot look up @usernames of people; tg_resolve_username can)"`
}

// GetChatMember returns one member's status and rights.
func (c *Module) GetChatMember(args BotMemberArguments) (*mcp.ToolResponse, error) {
	if args.UserID <= 0 {
		return nil, errors.New("user_id is required")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierRead)
	if err != nil {
		return nil, err
	}
	raw, err := c.callTimeout(b, "getChatMember", map[string]any{"chat_id": chat.param, "user_id": args.UserID})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(memberInfo(raw))
}

// ---- tg_bot_edit_chat ----

// nolint:lll
type BotEditChatArguments struct {
	Bot         string  `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat        string  `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…). The bot must be an admin who can change chat info"`
	Title       string  `json:"title,omitempty" jsonschema:"description=New title (1-128 characters)"`
	Description *string `json:"description,omitempty" jsonschema:"description=New description (up to 255 characters); empty string clears it"`
	Photo       string  `json:"photo,omitempty" jsonschema:"description=New chat photo: a jpg or png in the upload folder"`
	DeletePhoto bool    `json:"delete_photo,omitempty" jsonschema:"description=Remove the chat photo"`
	kernel.Confirm
}

type BotDoneResponse struct {
	Done    bool     `json:"done"`
	Bot     string   `json:"bot"`
	ChatID  int64    `json:"chat_id,omitempty"`
	Changed []string `json:"changed,omitempty"`
}

// EditChat changes a chat's title, description or photo.
func (c *Module) EditChat(args BotEditChatArguments) (*mcp.ToolResponse, error) {
	if args.Title == "" && args.Description == nil && args.Photo == "" && !args.DeletePhoto {
		return nil, errors.New("nothing to change: give title, description, photo or delete_photo")
	}
	if args.Photo != "" && args.DeletePhoto {
		return nil, errors.New("give photo or delete_photo, not both")
	}
	if n := utf8.RuneCountInString(args.Title); n > 128 {
		return nil, errors.New("title is longer than 128 characters")
	}
	if args.Description != nil && utf8.RuneCountInString(*args.Description) > 255 {
		return nil, errors.New("description is longer than 255 characters")
	}
	var photo *kernel.UploadFile
	if args.Photo != "" {
		f, err := c.UploadPath(args.Photo)
		if err != nil {
			return nil, err
		}
		photo = &f
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierDestructive)
	if err != nil {
		return nil, err
	}

	rsp := BotDoneResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat)}
	if t := strings.TrimSpace(args.Title); t != "" {
		if _, err := c.callTimeout(b, "setChatTitle", map[string]any{"chat_id": chat.param, "title": t}); err != nil {
			return nil, err
		}
		rsp.Changed = append(rsp.Changed, "title")
	}
	if args.Description != nil {
		if _, err := c.callTimeout(b, "setChatDescription", map[string]any{"chat_id": chat.param, "description": *args.Description}); err != nil {
			return nil, partial(rsp, err)
		}
		rsp.Changed = append(rsp.Changed, "description")
	}
	switch {
	case photo != nil:
		if _, err := c.send(b, "setChatPhoto", map[string]any{"chat_id": chat.param}, map[string]kernel.UploadFile{"photo": *photo}); err != nil {
			return nil, partial(rsp, err)
		}
		rsp.Changed = append(rsp.Changed, "photo")
	case args.DeletePhoto:
		if _, err := c.callTimeout(b, "deleteChatPhoto", map[string]any{"chat_id": chat.param}); err != nil {
			return nil, partial(rsp, err)
		}
		rsp.Changed = append(rsp.Changed, "photo removed")
	}
	return kernel.JSONResponse(rsp)
}

// partial says what was already changed when a later step fails.
func partial(rsp BotDoneResponse, err error) error {
	if len(rsp.Changed) == 0 {
		return err
	}
	return fmt.Errorf("%w (already changed: %s)", err, strings.Join(rsp.Changed, ", "))
}

// ---- tg_bot_create_invite_link / tg_bot_revoke_invite_link ----

// nolint:lll
type BotInviteLinkArguments struct {
	Bot           string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat          string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…). The bot must be an admin who can invite users"`
	Name          string `json:"name,omitempty" jsonschema:"description=Label of the link (up to 32 characters\\, only admins see it)"`
	ExpireInHours int    `json:"expire_in_hours,omitempty" jsonschema:"description=Link stops working after this many hours (0: never)"`
	MemberLimit   int    `json:"member_limit,omitempty" jsonschema:"description=How many people may join through it (1-99999; 0: no limit)"`
	JoinRequest   bool   `json:"join_request,omitempty" jsonschema:"description=People who open it ask to join and an admin approves (cannot be used with member_limit)"`
}

type BotInviteLinkResponse struct {
	Bot  string          `json:"bot"`
	Link json.RawMessage `json:"link"`
}

// CreateInviteLink makes a new invite link.
func (c *Module) CreateInviteLink(args BotInviteLinkArguments) (*mcp.ToolResponse, error) {
	if utf8.RuneCountInString(args.Name) > 32 {
		return nil, errors.New("name is longer than 32 characters")
	}
	if args.MemberLimit < 0 || args.MemberLimit > 99999 {
		return nil, errors.New("member_limit must be 1-99999 (0: no limit)")
	}
	if args.JoinRequest && args.MemberLimit > 0 {
		return nil, errors.New("join_request links cannot have a member_limit")
	}
	if args.ExpireInHours < 0 {
		return nil, errors.New("expire_in_hours cannot be negative")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierWrite)
	if err != nil {
		return nil, err
	}
	params := map[string]any{"chat_id": chat.param}
	if args.Name != "" {
		params["name"] = args.Name
	}
	if args.ExpireInHours > 0 {
		params["expire_date"] = time.Now().Add(time.Duration(args.ExpireInHours) * time.Hour).Unix()
	}
	if args.MemberLimit > 0 {
		params["member_limit"] = args.MemberLimit
	}
	if args.JoinRequest {
		params["creates_join_request"] = true
	}
	raw, err := c.callTimeout(b, "createChatInviteLink", params)
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotInviteLinkResponse{Bot: b.handle(), Link: raw})
}

// nolint:lll
type BotRevokeLinkArguments struct {
	Bot        string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat       string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…)"`
	InviteLink string `json:"invite_link" jsonschema:"required,description=The link to revoke (a link this bot created; the primary link gets replaced by a new one)"`
	kernel.Confirm
}

// RevokeInviteLink stops an invite link from working.
func (c *Module) RevokeInviteLink(args BotRevokeLinkArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.InviteLink) == "" {
		return nil, errors.New("invite_link is required")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierDestructive)
	if err != nil {
		return nil, err
	}
	raw, err := c.callTimeout(b, "revokeChatInviteLink", map[string]any{"chat_id": chat.param, "invite_link": strings.TrimSpace(args.InviteLink)})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotInviteLinkResponse{Bot: b.handle(), Link: raw})
}

// ---- tg_bot_ban_member / tg_bot_unban_member ----

// nolint:lll
type BotBanArguments struct {
	Bot            string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat           string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…). The bot must be an admin who can ban"`
	UserID         int64  `json:"user_id" jsonschema:"required,description=Numeric id of the user to ban"`
	Hours          int    `json:"hours,omitempty" jsonschema:"description=Ban for this many hours (0: forever)"`
	DeleteMessages bool   `json:"delete_messages,omitempty" jsonschema:"description=Also delete everything they wrote in the group"`
	kernel.Confirm
}

// BanMember bans a user from a group or channel.
func (c *Module) BanMember(args BotBanArguments) (*mcp.ToolResponse, error) {
	if args.UserID <= 0 {
		return nil, errors.New("user_id is required")
	}
	if args.Hours < 0 {
		return nil, errors.New("hours cannot be negative")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierDestructive)
	if err != nil {
		return nil, err
	}
	params := map[string]any{"chat_id": chat.param, "user_id": args.UserID}
	if args.Hours > 0 {
		params["until_date"] = time.Now().Add(time.Duration(args.Hours) * time.Hour).Unix()
	}
	if args.DeleteMessages {
		params["revoke_messages"] = true
	}
	if _, err := c.callTimeout(b, "banChatMember", params); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotDoneResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat)})
}

// nolint:lll
type BotUnbanArguments struct {
	Bot    string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat   string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…)"`
	UserID int64  `json:"user_id" jsonschema:"required,description=Numeric id of the banned user"`
	kernel.Confirm
}

// UnbanMember lifts a ban; the user can join again but is not added back.
func (c *Module) UnbanMember(args BotUnbanArguments) (*mcp.ToolResponse, error) {
	if args.UserID <= 0 {
		return nil, errors.New("user_id is required")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierDestructive)
	if err != nil {
		return nil, err
	}
	if _, err := c.callTimeout(b, "unbanChatMember", map[string]any{"chat_id": chat.param, "user_id": args.UserID, "only_if_banned": true}); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotDoneResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat)})
}

// ---- tg_bot_answer_join_request ----

// nolint:lll
type BotJoinRequestArguments struct {
	Bot     string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat    string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…). The bot must be an admin who can invite users"`
	UserID  int64  `json:"user_id" jsonschema:"required,description=Numeric id of the person who asked to join"`
	Approve bool   `json:"approve,omitempty" jsonschema:"description=true lets them in\\, false (default) turns them down"`
	kernel.Confirm
}

// AnswerJoinRequest approves or declines one request to join.
func (c *Module) AnswerJoinRequest(args BotJoinRequestArguments) (*mcp.ToolResponse, error) {
	if args.UserID <= 0 {
		return nil, errors.New("user_id is required")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierDestructive)
	if err != nil {
		return nil, err
	}
	method := "declineChatJoinRequest"
	if args.Approve {
		method = "approveChatJoinRequest"
	}
	if _, err := c.callTimeout(b, method, map[string]any{"chat_id": chat.param, "user_id": args.UserID}); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotDoneResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat), Changed: []string{method}})
}
