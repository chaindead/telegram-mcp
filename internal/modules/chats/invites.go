package chats

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Invite link tools (phase 3.2c). Creating a link and joining by link are
// destructive: a new link lets strangers in, and joining is visible.

var inviteHashPattern = regexp.MustCompile(`^(?:(?:https?://)?(?:t\.me|telegram\.me|telegram\.dog)/(?:\+|joinchat/)|\+)?([A-Za-z0-9_-]{8,})/?$`)

// inviteHash extracts the hash of a t.me/+HASH or t.me/joinchat/HASH link.
func inviteHash(link string) (string, error) {
	m := inviteHashPattern.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil || !strings.ContainsAny(link, "+") && !strings.Contains(link, "joinchat") {
		return "", errors.New("not an invite link: use t.me/+… or t.me/joinchat/… (public chats join with tg_subscribe_public_channel)")
	}
	return m[1], nil
}

// ---- tg_check_chat_invite (read) ----

type InviteLinkArguments struct {
	Link string `json:"link" jsonschema:"required,description=Invite link: t.me/+… or t.me/joinchat/…"`
}

type InvitePreview struct {
	Title         string          `json:"title,omitempty"`
	About         string          `json:"about,omitempty"`
	Type          string          `json:"type,omitempty"`
	Members       int             `json:"members,omitempty"`
	RequestNeeded bool            `json:"request_needed,omitempty"`
	Scam          bool            `json:"scam_or_fake,omitempty"`
	AlreadyIn     bool            `json:"already_member,omitempty"`
	Chat          *kernel.ChatRef `json:"chat,omitempty"`
}

func invitePreview(res tg.ChatInviteClass) InvitePreview {
	switch v := res.(type) {
	case *tg.ChatInvite:
		typ := "group"
		switch {
		case v.Broadcast:
			typ = "channel"
		case v.Megagroup:
			typ = "supergroup"
		}
		return InvitePreview{Title: v.Title, About: v.About, Type: typ, Members: v.ParticipantsCount,
			RequestNeeded: v.RequestNeeded, Scam: v.Scam || v.Fake}
	case *tg.ChatInviteAlready:
		return chatPreview(v.Chat, true)
	case *tg.ChatInvitePeek:
		return chatPreview(v.Chat, false)
	}
	return InvitePreview{}
}

func chatPreview(cc tg.ChatClass, member bool) InvitePreview {
	pv := InvitePreview{AlreadyIn: member}
	e := kernel.NewEntities(nil, []tg.ChatClass{cc})
	var ref kernel.ChatRef
	var ok bool
	switch c := cc.(type) {
	case *tg.Chat:
		ref, ok = e.ChatRef(&tg.PeerChat{ChatID: c.ID})
	case *tg.Channel:
		ref, ok = e.ChatRef(&tg.PeerChannel{ChannelID: c.ID})
	}
	if ok {
		pv.Chat, pv.Title, pv.Type = &ref, ref.Title, ref.Type
	}
	return pv
}

func (c *Module) CheckChatInvite(args InviteLinkArguments) (*mcp.ToolResponse, error) {
	hash, err := inviteHash(args.Link)
	if err != nil {
		return nil, err
	}
	var rsp InvitePreview
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		res, err := api.MessagesCheckChatInvite(ctx, hash)
		if err != nil {
			if tgerr.Is(err, "INVITE_HASH_EXPIRED", "INVITE_HASH_INVALID") {
				return errors.New("this invite link is invalid or expired")
			}
			return fmt.Errorf("check invite: %w", err)
		}
		rsp = invitePreview(res)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to check invite: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_join_chat_by_link ----

type JoinByLinkArguments struct {
	InviteLinkArguments
	kernel.Confirm
}

type JoinResponse struct {
	Joined    bool          `json:"joined"`
	Requested bool          `json:"join_requested,omitempty"`
	Chat      InvitePreview `json:"chat"`
}

func (c *Module) JoinChatByLink(args JoinByLinkArguments) (*mcp.ToolResponse, error) {
	hash, err := inviteHash(args.Link)
	if err != nil {
		return nil, err
	}
	var rsp JoinResponse
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		check, err := api.MessagesCheckChatInvite(ctx, hash)
		if err != nil {
			if tgerr.Is(err, "INVITE_HASH_EXPIRED", "INVITE_HASH_INVALID") {
				return errors.New("this invite link is invalid or expired")
			}
			return fmt.Errorf("check invite: %w", err)
		}
		rsp.Chat = invitePreview(check)
		if rsp.Chat.AlreadyIn {
			return nil
		}
		if err := c.joins.Take(); err != nil {
			return err
		}
		updates, err := api.MessagesImportChatInvite(ctx, hash)
		switch {
		case tgerr.Is(err, "INVITE_REQUEST_SENT"):
			rsp.Requested = true
			return nil
		case tgerr.Is(err, "USER_ALREADY_PARTICIPANT"):
			rsp.Chat.AlreadyIn = true
			return nil
		case err != nil:
			return fmt.Errorf("join: %w", err)
		}
		c.AddUpdatesPeers(updates)
		if ref, ok := kernel.ChatFromUpdates(updates); ok {
			rsp.Chat.Chat = &ref
		}
		rsp.Joined = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to join: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_export_chat_invite ----

// nolint:lll
type ExportInviteArguments struct {
	Chat          string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	ExpireIn      string `json:"expire_in,omitempty" jsonschema:"description=How long the link works: e.g. 1h\\, 7d; empty never expires"`
	UsageLimit    int    `json:"usage_limit,omitempty" jsonschema:"description=How many people may join with it (0 = no limit)"`
	Title         string `json:"title,omitempty" jsonschema:"description=Label for the link\\, seen by admins"`
	RequestNeeded bool   `json:"request_needed,omitempty" jsonschema:"description=Admins must approve each join"`
	kernel.Confirm
}

type InviteLinkResponse struct {
	Link          string `json:"link"`
	Expires       string `json:"expires,omitempty"`
	UsageLimit    int    `json:"usage_limit,omitempty"`
	RequestNeeded bool   `json:"request_needed,omitempty"`
}

func (c *Module) ExportChatInvite(args ExportInviteArguments) (*mcp.ToolResponse, error) {
	expire := 0
	if args.ExpireIn != "" {
		u, err := kernel.MuteUntil(args.ExpireIn, time.Now())
		if err != nil || u == kernel.MuteForever {
			return nil, errors.New("expire_in: e.g. 1h, 7d (empty never expires)")
		}
		expire = u
	}
	if args.UsageLimit < 0 || args.UsageLimit > 99999 {
		return nil, errors.New("usage_limit: 0 to 99999")
	}
	if args.RequestNeeded && args.UsageLimit > 0 {
		return nil, errors.New("a link that needs approval cannot have a usage limit")
	}

	var rsp InviteLinkResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		switch peer.(type) {
		case *tg.InputPeerChannel, *tg.InputPeerChat:
		default:
			return errors.New("invite links exist only for groups and channels")
		}
		req := &tg.MessagesExportChatInviteRequest{Peer: peer, RequestNeeded: args.RequestNeeded}
		if expire > 0 {
			req.SetExpireDate(expire)
		}
		if args.UsageLimit > 0 {
			req.SetUsageLimit(args.UsageLimit)
		}
		if t := strings.TrimSpace(args.Title); t != "" {
			req.SetTitle(t)
		}
		res, err := api.MessagesExportChatInvite(ctx, req)
		if err != nil {
			return fmt.Errorf("create link: %w", err)
		}
		inv, ok := res.(*tg.ChatInviteExported)
		if !ok {
			return errors.New("Telegram returned no link")
		}
		rsp = InviteLinkResponse{Link: inv.Link, UsageLimit: inv.UsageLimit, RequestNeeded: inv.RequestNeeded}
		if inv.ExpireDate > 0 {
			rsp.Expires = kernel.FormatTime(inv.ExpireDate)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create invite link: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
