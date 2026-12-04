package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Managing invite links and join requests of groups and channels you
// administer. Listing is read-only; changing a link or letting someone in
// is destructive like creating a link.

const maxInviteList = 100

func groupOrChannel(peer tg.InputPeerClass) error {
	switch peer.(type) {
	case *tg.InputPeerChannel, *tg.InputPeerChat:
		return nil
	}
	return errors.New("invite links exist only for groups and channels")
}

type InviteLinkInfo struct {
	Link          string          `json:"link"`
	Title         string          `json:"title,omitempty"`
	Creator       *kernel.ChatRef `json:"creator,omitempty"`
	Created       string          `json:"created,omitempty"`
	Expires       string          `json:"expires,omitempty"`
	UsageLimit    int             `json:"usage_limit,omitempty"`
	Joined        int             `json:"joined"`
	Pending       int             `json:"pending_requests,omitempty"`
	RequestNeeded bool            `json:"request_needed,omitempty"`
	Revoked       bool            `json:"revoked,omitempty"`
	Permanent     bool            `json:"primary,omitempty"`
}

func inviteInfo(e *kernel.Entities, inv tg.ExportedChatInviteClass) (InviteLinkInfo, bool) {
	v, ok := inv.(*tg.ChatInviteExported)
	if !ok {
		return InviteLinkInfo{}, false
	}
	info := InviteLinkInfo{
		Link: v.Link, Title: v.Title, Created: kernel.DateOrEmpty(v.Date), Expires: kernel.DateOrEmpty(v.ExpireDate),
		UsageLimit: v.UsageLimit, Joined: v.Usage, Pending: v.Requested,
		RequestNeeded: v.RequestNeeded, Revoked: v.Revoked, Permanent: v.Permanent,
	}
	if v.AdminID != 0 {
		ref := e.UserRef(v.AdminID)
		info.Creator = &ref
	}
	return info, true
}

// ---- tg_list_invite_links (read) ----

// nolint:lll
type ListInviteLinksArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Admin   string `json:"admin,omitempty" jsonschema:"description=Links created by this admin (only the owner can see other admins' links). Default: yours"`
	Revoked bool   `json:"revoked,omitempty" jsonschema:"description=List revoked links instead of working ones"`
	Limit   int    `json:"limit,omitempty" jsonschema:"description=Max links (default 50\\, max 100)"`
}

type InviteLinksResponse struct {
	Chat    kernel.ChatRef   `json:"chat"`
	Total   int              `json:"total"`
	Results []InviteLinkInfo `json:"results"`
}

func (c *Module) ListInviteLinks(args ListInviteLinksArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 50, maxInviteList)
	rsp := InviteLinksResponse{Results: []InviteLinkInfo{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		if err := groupOrChannel(peer); err != nil {
			return err
		}
		rsp.Chat = c.chatRefOf(peer)
		var admin tg.InputUserClass = &tg.InputUserSelf{}
		if strings.TrimSpace(args.Admin) != "" {
			if _, admin, err = c.ResolveUser(ctx, api, args.Admin); err != nil {
				return err
			}
		}
		res, err := api.MessagesGetExportedChatInvites(ctx, &tg.MessagesGetExportedChatInvitesRequest{
			Peer: peer, AdminID: admin, Revoked: args.Revoked, Limit: limit,
		})
		if err != nil {
			return fmt.Errorf("list links: %w", err)
		}
		c.Peers.Add(res.Users, nil)
		e := kernel.NewEntities(res.Users, nil)
		rsp.Total = res.Count
		for _, inv := range res.Invites {
			if info, ok := inviteInfo(e, inv); ok {
				rsp.Results = append(rsp.Results, info)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list invite links: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// chatRefOf describes a resolved chat.
func (c *Module) chatRefOf(peer tg.InputPeerClass) kernel.ChatRef {
	kind, id := kernel.InputPeerKindID(peer)
	name, title := c.DescribeInputPeer(peer)
	ref := kernel.ChatRef{ChatID: kernel.MarkedID(kind, id), Name: name, Title: title}
	switch kind {
	case kernel.PeerKindUser:
		ref.Type = "user"
	case kernel.PeerKindChat:
		ref.Type = "group"
	} // a cached channel does not say whether it is a supergroup
	return ref
}

// ---- tg_edit_invite_link ----

// nolint:lll
type EditInviteLinkArguments struct {
	Chat          string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Link          string `json:"link" jsonschema:"required,description=The invite link to change (from tg_list_invite_links)"`
	Title         string `json:"title,omitempty" jsonschema:"description=New label\\, seen by admins"`
	ExpireIn      string `json:"expire_in,omitempty" jsonschema:"description=New lifetime from now: e.g. 1h\\, 7d; 'never' removes the expiry"`
	UsageLimit    *int   `json:"usage_limit,omitempty" jsonschema:"description=New join limit (0 = no limit)"`
	RequestNeeded *bool  `json:"request_needed,omitempty" jsonschema:"description=Admins must approve each join"`
	kernel.Confirm
}

func (c *Module) EditInviteLink(args EditInviteLinkArguments) (*mcp.ToolResponse, error) {
	req := &tg.MessagesEditExportedChatInviteRequest{Link: strings.TrimSpace(args.Link)}
	changed := false
	if t := strings.TrimSpace(args.Title); t != "" {
		req.SetTitle(t)
		changed = true
	}
	switch strings.ToLower(strings.TrimSpace(args.ExpireIn)) {
	case "":
	case "never", "0":
		req.SetExpireDate(0)
		changed = true
	default:
		u, err := kernel.MuteUntil(args.ExpireIn, time.Now())
		if err != nil || u == kernel.MuteForever {
			return nil, errors.New("expire_in: e.g. 1h, 7d, or never")
		}
		req.SetExpireDate(u)
		changed = true
	}
	if args.UsageLimit != nil {
		if *args.UsageLimit < 0 || *args.UsageLimit > 99999 {
			return nil, errors.New("usage_limit: 0 to 99999")
		}
		req.SetUsageLimit(*args.UsageLimit)
		changed = true
	}
	if args.RequestNeeded != nil {
		req.SetRequestNeeded(*args.RequestNeeded)
		changed = true
	}
	if !changed {
		return nil, errors.New("nothing to change: set title, expire_in, usage_limit or request_needed")
	}
	if args.RequestNeeded != nil && *args.RequestNeeded && args.UsageLimit != nil && *args.UsageLimit > 0 {
		return nil, errors.New("a link that needs approval cannot have a usage limit")
	}
	return c.inviteChange(args.Chat, "edit link", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, e func([]tg.UserClass) *kernel.Entities) (*InviteLinkInfo, error) {
		req.Peer = peer
		res, err := api.MessagesEditExportedChatInvite(ctx, req)
		if tgerr.Is(err, "USAGE_LIMIT_INVALID") {
			return nil, errors.New("this link needs approval, so it cannot have a usage limit: set request_needed false, or usage_limit 0")
		}
		if err != nil {
			return nil, err
		}
		return editedInvite(res, e)
	})
}

func editedInvite(res tg.MessagesExportedChatInviteClass, e func([]tg.UserClass) *kernel.Entities) (*InviteLinkInfo, error) {
	switch v := res.(type) {
	case *tg.MessagesExportedChatInvite:
		info, _ := inviteInfo(e(v.Users), v.Invite)
		return &info, nil
	case *tg.MessagesExportedChatInviteReplaced:
		info, _ := inviteInfo(e(v.Users), v.NewInvite)
		return &info, nil
	}
	return nil, nil
}

// ---- tg_revoke_invite_link ----

// nolint:lll
type InviteLinkActionArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Link string `json:"link" jsonschema:"required,description=The invite link (from tg_list_invite_links)"`
	kernel.Confirm
}

type InviteChangeResponse struct {
	Done    bool            `json:"done"`
	Chat    kernel.ChatRef  `json:"chat"`
	Link    *InviteLinkInfo `json:"link,omitempty"`
	NewLink *InviteLinkInfo `json:"new_primary_link,omitempty"`
	Note    string          `json:"note,omitempty"`
}

// RevokeInviteLink stops a link from working. Revoking the primary link
// makes Telegram create a new one.
func (c *Module) RevokeInviteLink(args InviteLinkActionArguments) (*mcp.ToolResponse, error) {
	return c.inviteChange(args.Chat, "revoke link", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, e func([]tg.UserClass) *kernel.Entities) (*InviteLinkInfo, error) {
		req := &tg.MessagesEditExportedChatInviteRequest{Peer: peer, Link: strings.TrimSpace(args.Link), Revoked: true}
		res, err := api.MessagesEditExportedChatInvite(ctx, req)
		if err != nil {
			return nil, err
		}
		return editedInvite(res, e)
	})
}

// DeleteInviteLink removes a revoked link from the list.
func (c *Module) DeleteInviteLink(args InviteLinkActionArguments) (*mcp.ToolResponse, error) {
	return c.inviteChange(args.Chat, "delete link", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, _ func([]tg.UserClass) *kernel.Entities) (*InviteLinkInfo, error) {
		_, err := api.MessagesDeleteExportedChatInvite(ctx, &tg.MessagesDeleteExportedChatInviteRequest{Peer: peer, Link: strings.TrimSpace(args.Link)})
		if err != nil && strings.Contains(err.Error(), "INVITE_REVOKED_MISSING") {
			return nil, errors.New("only revoked links can be deleted: revoke it first with tg_revoke_invite_link")
		}
		return nil, err
	})
}

func (c *Module) inviteChange(chat, what string, fn func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, e func([]tg.UserClass) *kernel.Entities) (*InviteLinkInfo, error)) (*mcp.ToolResponse, error) {
	var rsp InviteChangeResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		if err := groupOrChannel(peer); err != nil {
			return err
		}
		rsp.Chat = c.chatRefOf(peer)
		ents := func(users []tg.UserClass) *kernel.Entities {
			c.Peers.Add(users, nil)
			return kernel.NewEntities(users, nil)
		}
		info, err := fn(ctx, api, peer, ents)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		if info != nil && !info.Revoked && what == "revoke link" {
			rsp.NewLink, rsp.Note = info, "the primary link was revoked; this is the new primary link"
		} else {
			rsp.Link = info
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to %s: %w", what, err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_invite_link_members / tg_list_join_requests (read) ----

// nolint:lll
type InviteMembersArguments struct {
	Chat  string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Link  string `json:"link,omitempty" jsonschema:"description=Only people who used this link"`
	Query string `json:"query,omitempty" jsonschema:"description=Join requests only: filter by name or username"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max people (default 50\\, max 100)"`
}

type InviteMember struct {
	User       kernel.ChatRef  `json:"user"`
	Date       string          `json:"date"`
	About      string          `json:"about,omitempty"`
	ApprovedBy *kernel.ChatRef `json:"approved_by,omitempty"`
	Chatlist   bool            `json:"via_folder_link,omitempty"`
}

type InviteMembersResponse struct {
	Chat    kernel.ChatRef `json:"chat"`
	Total   int            `json:"total"`
	Results []InviteMember `json:"results"`
	Note    string         `json:"note,omitempty"`
}

func (c *Module) importers(args InviteMembersArguments, requested bool) (*mcp.ToolResponse, error) {
	if !requested && strings.TrimSpace(args.Link) == "" {
		return nil, errors.New("link is required: name the invite link whose members to list")
	}
	limit := kernel.Clamp(args.Limit, 50, maxInviteList)
	rsp := InviteMembersResponse{Results: []InviteMember{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		if err := groupOrChannel(peer); err != nil {
			return err
		}
		rsp.Chat = c.chatRefOf(peer)
		req := &tg.MessagesGetChatInviteImportersRequest{Peer: peer, Requested: requested, OffsetUser: &tg.InputUserEmpty{}, Limit: limit}
		if l := strings.TrimSpace(args.Link); l != "" {
			req.SetLink(l)
		}
		if q := strings.TrimSpace(args.Query); q != "" && requested {
			req.SetQ(q)
		}
		res, err := api.MessagesGetChatInviteImporters(ctx, req)
		if err != nil {
			return fmt.Errorf("list: %w", err)
		}
		c.Peers.Add(res.Users, nil)
		e := kernel.NewEntities(res.Users, nil)
		rsp.Total = res.Count
		for _, imp := range res.Importers {
			m := InviteMember{User: e.UserRef(imp.UserID), Date: kernel.FormatTime(imp.Date), About: kernel.Truncate(imp.About, 300), Chatlist: imp.ViaChatlist}
			if imp.ApprovedBy != 0 {
				ref := e.UserRef(imp.ApprovedBy)
				m.ApprovedBy = &ref
			}
			rsp.Results = append(rsp.Results, m)
		}
		if requested && len(rsp.Results) > 0 {
			rsp.Note = "approve or decline with tg_approve_join_request / tg_decline_join_request." + kernel.UntrustedNote
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

func (c *Module) GetInviteLinkMembers(args InviteMembersArguments) (*mcp.ToolResponse, error) {
	return c.importers(args, false)
}

func (c *Module) ListJoinRequests(args InviteMembersArguments) (*mcp.ToolResponse, error) {
	return c.importers(args, true)
}

// ---- tg_approve_join_request / tg_decline_join_request ----

// nolint:lll
type JoinRequestArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	User string `json:"user,omitempty" jsonschema:"description=The person who asked to join (from tg_list_join_requests)"`
	All  bool   `json:"all,omitempty" jsonschema:"description=Every pending request instead of one user (optionally only those from link)"`
	Link string `json:"link,omitempty" jsonschema:"description=With all: only requests that came through this link"`
	kernel.Confirm
}

func (c *Module) ApproveJoinRequest(args JoinRequestArguments) (*mcp.ToolResponse, error) {
	return c.joinRequest(args, true)
}

func (c *Module) DeclineJoinRequest(args JoinRequestArguments) (*mcp.ToolResponse, error) {
	return c.joinRequest(args, false)
}

func (c *Module) joinRequest(args JoinRequestArguments, approve bool) (*mcp.ToolResponse, error) {
	what := "decline join request"
	if approve {
		what = "approve join request"
	}
	user := strings.TrimSpace(args.User)
	if args.All == (user != "") {
		return nil, errors.New("name one user, or set all=true (not both)")
	}
	if args.Link != "" && !args.All {
		return nil, errors.New("link only works with all=true")
	}
	return c.chatEdit(args.Chat, what, func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		if err := groupOrChannel(peer); err != nil {
			return err
		}
		if args.All {
			req := &tg.MessagesHideAllChatJoinRequestsRequest{Peer: peer, Approved: approve}
			if l := strings.TrimSpace(args.Link); l != "" {
				req.SetLink(l)
			}
			_, err := api.MessagesHideAllChatJoinRequests(ctx, req)
			return err
		}
		_, u, err := c.ResolveUser(ctx, api, user)
		if err != nil {
			return err
		}
		_, err = api.MessagesHideChatJoinRequest(ctx, &tg.MessagesHideChatJoinRequestRequest{Peer: peer, UserID: u, Approved: approve})
		if err != nil && strings.Contains(err.Error(), "HIDE_REQUESTER_MISSING") {
			return errors.New("this person has no pending join request")
		}
		return err
	})
}
