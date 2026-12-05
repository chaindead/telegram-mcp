package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_restrict_user ----

// nolint:lll
type RestrictArguments struct {
	Chat string   `json:"chat" jsonschema:"required,description=Supergroup you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	User string   `json:"user" jsonschema:"required,description=Member: name from tg_dialogs\\, @username or marked id"`
	Deny []string `json:"deny" jsonschema:"description=What this member may NOT do; replaces their current restrictions (empty lifts them): send_messages\\, send_media\\, send_stickers\\, send_gifs\\, send_games\\, send_inline\\, embed_links\\, send_polls\\, change_info\\, invite_users\\, pin_messages\\, manage_topics\\, send_photos\\, send_videos\\, send_roundvideos\\, send_audios\\, send_voices\\, send_docs\\, send_plain"`
	For  string   `json:"for,omitempty" jsonschema:"description=How long: e.g. 1h\\, 1d; empty restricts until lifted"`
	kernel.Confirm
}

// RestrictUser limits what one member may do, without removing them.
func (c *Module) RestrictUser(args RestrictArguments) (*mcp.ToolResponse, error) {
	var rights tg.ChatBannedRights
	for _, d := range args.Deny {
		if strings.EqualFold(strings.TrimSpace(d), "view_messages") {
			return nil, errors.New("view_messages removes the member: use tg_ban_user")
		}
	}
	if err := setBoolFields(&rights, args.Deny); err != nil {
		return nil, err
	}
	until := 0
	if args.For != "" {
		if len(args.Deny) == 0 {
			return nil, errors.New("for needs deny: an empty deny lifts the restrictions")
		}
		u, err := kernel.MuteUntil(args.For, time.Now())
		if err != nil {
			return nil, err
		}
		if u != kernel.MuteForever {
			until = u
		}
	}
	rights.UntilDate = until
	return c.memberAction(args.Chat, args.User, "restrict user", func(ctx context.Context, api *tg.Client, peer, up tg.InputPeerClass, _ tg.InputUserClass, rsp *MemberResponse) error {
		switch {
		case len(args.Deny) == 0:
			rsp.Note = "restrictions lifted: the group's default permissions apply"
		case until != 0:
			rsp.Note = "restricted until " + kernel.FormatTime(until)
		default:
			rsp.Note = "restricted until lifted"
		}
		if _, ok := peer.(*tg.InputPeerChannel); !ok {
			return errors.New("basic groups cannot restrict one member: upgrade the group with tg_upgrade_group_to_supergroup")
		}
		return editBanned(ctx, api, peer, up, rights)
	})
}

// ---- tg_delete_member_messages ----

// nolint:lll
type DeleteMemberMessagesArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Supergroup you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	User string `json:"user" jsonschema:"required,description=Member whose messages to delete: name from tg_dialogs\\, @username or marked id"`
	kernel.Confirm
}

// DeleteMemberMessages deletes everything one member wrote in a supergroup.
func (c *Module) DeleteMemberMessages(args DeleteMemberMessagesArguments) (*mcp.ToolResponse, error) {
	return c.memberAction(args.Chat, args.User, "delete member messages", func(ctx context.Context, api *tg.Client, peer, up tg.InputPeerClass, _ tg.InputUserClass, rsp *MemberResponse) error {
		ch, ok := kernel.InputChannel(peer)
		if !ok {
			return errors.New("only in supergroups")
		}
		// Telegram deletes in batches; repeat until it reports nothing left.
		for i := 0; i < 50; i++ {
			res, err := api.ChannelsDeleteParticipantHistory(ctx, &tg.ChannelsDeleteParticipantHistoryRequest{Channel: ch, Participant: up})
			if err != nil {
				return err
			}
			if res.Offset <= 0 {
				rsp.Note = "all their messages in this group were deleted for everyone"
				return nil
			}
		}
		return fmt.Errorf("stopped after 50 batches: run it again to delete the rest")
	})
}
