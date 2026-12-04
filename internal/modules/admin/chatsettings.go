package admin

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Settings of groups and channels you administer. Every change is visible
// to members, so the tools are destructive like editing the title.

// ---- tg_edit_chat_settings ----

// nolint:lll
type ChatSettingsArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`

	Signatures           *bool    `json:"signatures,omitempty" jsonschema:"description=Channels: show the author's name on posts"`
	SignatureProfiles    *bool    `json:"signature_profiles,omitempty" jsonschema:"description=Channels: author names link to their profiles (needs signatures)"`
	ProtectedContent     *bool    `json:"protected_content,omitempty" jsonschema:"description=Members cannot forward\\, copy or save messages and media"`
	JoinToSend           *bool    `json:"join_to_send,omitempty" jsonschema:"description=Supergroups: people must join before they can write (discussion groups and public groups)"`
	JoinRequests         *bool    `json:"join_requests,omitempty" jsonschema:"description=Supergroups: new members need admin approval"`
	HistoryForNewMembers *bool    `json:"history_for_new_members,omitempty" jsonschema:"description=Supergroups: new members see messages from before they joined"`
	HideMembers          *bool    `json:"hide_members,omitempty" jsonschema:"description=Supergroups: hide the member list from members (admins still see it)"`
	AntiSpam             *bool    `json:"anti_spam,omitempty" jsonschema:"description=Supergroups: Telegram's automatic anti-spam"`
	AutoDelete           string   `json:"auto_delete,omitempty" jsonschema:"description=Delete new messages after this time: 1d\\, 7d\\, 1m (month)\\, up to 1y; off turns it off"`
	Reactions            []string `json:"reactions,omitempty" jsonschema:"description=Allowed reactions: [all]\\, [none]\\, or a list of emoji such as [👍\\, ❤️\\, 🔥]"`
	ReactionsAllowCustom bool     `json:"reactions_allow_custom,omitempty" jsonschema:"description=With reactions=[all]: also allow custom emoji reactions"`
	kernel.Confirm
}

type SettingResult struct {
	Setting string `json:"setting"`
	Done    bool   `json:"done"`
	Note    string `json:"note,omitempty"`
	Error   string `json:"error,omitempty"`
}

type ChatSettingsResponse struct {
	Chat    kernel.ChatRef  `json:"chat"`
	Results []SettingResult `json:"results"`
}

type chatSetting struct {
	name string
	run  func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error
}

// autoDeleteSeconds turns "1d", "7d", "1m", "1y", "off" into seconds.
func autoDeleteSeconds(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "off" || s == "0" || s == "never" {
		return 0, nil
	}
	units := map[string]int{"h": 3600, "d": 86400, "w": 7 * 86400, "m": 31 * 86400, "y": 365 * 86400}
	if len(s) < 2 {
		return 0, errors.New("auto_delete: e.g. 1d, 7d, 1m, 1y or off")
	}
	unit, ok := units[s[len(s)-1:]]
	n, err := strconv.Atoi(s[:len(s)-1])
	if !ok || err != nil || n <= 0 {
		return 0, errors.New("auto_delete: e.g. 1d, 7d, 1m, 1y or off")
	}
	secs := n * unit
	if secs < 86400 || secs > 366*86400 {
		return 0, errors.New("auto_delete: between 1 day and 1 year, or off")
	}
	return secs, nil
}

func chatReactions(list []string, allowCustom bool) (tg.ChatReactionsClass, error) {
	if len(list) == 1 {
		switch strings.ToLower(strings.TrimSpace(list[0])) {
		case "all":
			return &tg.ChatReactionsAll{AllowCustom: allowCustom}, nil
		case "none":
			return &tg.ChatReactionsNone{}, nil
		}
	}
	some := &tg.ChatReactionsSome{}
	for _, r := range list {
		r = strings.TrimSpace(r)
		if r == "" || strings.EqualFold(r, "all") || strings.EqualFold(r, "none") {
			return nil, errors.New("reactions: [all], [none], or a list of emoji")
		}
		some.Reactions = append(some.Reactions, &tg.ReactionEmoji{Emoticon: r})
	}
	return some, nil
}

func (a ChatSettingsArguments) settings() ([]chatSetting, error) {
	var out []chatSetting
	toggle := func(name string, v *bool, fn func(ctx context.Context, api *tg.Client, ch *tg.InputChannel, on bool) error) {
		if v == nil {
			return
		}
		on := *v
		out = append(out, chatSetting{name: name, run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			ch, ok := kernel.InputChannel(peer)
			if !ok {
				return errors.New("only for supergroups and channels (upgrade a basic group first)")
			}
			return fn(ctx, api, ch, on)
		}})
	}

	if a.Signatures != nil || a.SignatureProfiles != nil {
		sig := a.Signatures
		prof := a.SignatureProfiles
		out = append(out, chatSetting{name: "signatures", run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			ch, ok := kernel.InputChannel(peer)
			if !ok {
				return errors.New("only for channels")
			}
			req := &tg.ChannelsToggleSignaturesRequest{Channel: ch}
			if sig != nil {
				req.SignaturesEnabled = *sig
			}
			if prof != nil {
				req.ProfilesEnabled = *prof
				if *prof {
					req.SignaturesEnabled = true
				}
			}
			_, err := api.ChannelsToggleSignatures(ctx, req)
			return err
		}})
	}
	if a.ProtectedContent != nil {
		on := *a.ProtectedContent
		out = append(out, chatSetting{name: "protected_content", run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			_, err := api.MessagesToggleNoForwards(ctx, &tg.MessagesToggleNoForwardsRequest{Peer: peer, Enabled: on})
			return err
		}})
	}
	toggle("join_to_send", a.JoinToSend, func(ctx context.Context, api *tg.Client, ch *tg.InputChannel, on bool) error {
		_, err := api.ChannelsToggleJoinToSend(ctx, &tg.ChannelsToggleJoinToSendRequest{Channel: ch, Enabled: on})
		return err
	})
	toggle("join_requests", a.JoinRequests, func(ctx context.Context, api *tg.Client, ch *tg.InputChannel, on bool) error {
		_, err := api.ChannelsToggleJoinRequest(ctx, &tg.ChannelsToggleJoinRequestRequest{Channel: ch, Enabled: on})
		return err
	})
	toggle("history_for_new_members", a.HistoryForNewMembers, func(ctx context.Context, api *tg.Client, ch *tg.InputChannel, on bool) error {
		_, err := api.ChannelsTogglePreHistoryHidden(ctx, &tg.ChannelsTogglePreHistoryHiddenRequest{Channel: ch, Enabled: !on})
		return err
	})
	toggle("hide_members", a.HideMembers, func(ctx context.Context, api *tg.Client, ch *tg.InputChannel, on bool) error {
		_, err := api.ChannelsToggleParticipantsHidden(ctx, &tg.ChannelsToggleParticipantsHiddenRequest{Channel: ch, Enabled: on})
		return err
	})
	toggle("anti_spam", a.AntiSpam, func(ctx context.Context, api *tg.Client, ch *tg.InputChannel, on bool) error {
		_, err := api.ChannelsToggleAntiSpam(ctx, &tg.ChannelsToggleAntiSpamRequest{Channel: ch, Enabled: on})
		return err
	})
	if strings.TrimSpace(a.AutoDelete) != "" {
		secs, err := autoDeleteSeconds(a.AutoDelete)
		if err != nil {
			return nil, err
		}
		out = append(out, chatSetting{name: "auto_delete", run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			_, err := api.MessagesSetHistoryTTL(ctx, &tg.MessagesSetHistoryTTLRequest{Peer: peer, Period: secs})
			return err
		}})
	}
	if len(a.Reactions) > 0 {
		reactions, err := chatReactions(a.Reactions, a.ReactionsAllowCustom)
		if err != nil {
			return nil, err
		}
		out = append(out, chatSetting{name: "reactions", run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			_, err := api.MessagesSetChatAvailableReactions(ctx, &tg.MessagesSetChatAvailableReactionsRequest{Peer: peer, AvailableReactions: reactions})
			return err
		}})
	}
	if len(out) == 0 {
		return nil, errors.New("nothing to change: set at least one setting")
	}
	return out, nil
}

// EditChatSettings applies each setting given and reports each result: one
// failing setting does not stop the others.
func (c *Module) EditChatSettings(args ChatSettingsArguments) (*mcp.ToolResponse, error) {
	settings, err := args.settings()
	if err != nil {
		return nil, err
	}
	return c.applyChatSettings(args.Chat, settings, func(err error) string {
		if tgerr.Is(err, "CHAT_ID_INVALID") {
			return "only for supergroups, not channels"
		}
		return err.Error()
	})
}

// applyChatSettings runs each setting on a group or channel and reports
// each result: one failing setting does not stop the others.
func (c *Module) applyChatSettings(chat string, settings []chatSetting, explain func(error) string) (*mcp.ToolResponse, error) {
	rsp := ChatSettingsResponse{Results: []SettingResult{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		switch peer.(type) {
		case *tg.InputPeerChannel, *tg.InputPeerChat:
		default:
			return errors.New("settings exist only for groups and channels")
		}
		rsp.Chat = c.chatRefOf(peer)
		for _, s := range settings {
			r := SettingResult{Setting: s.name}
			switch err := s.run(ctx, api, peer); {
			case err == nil:
				r.Done = true
			case kernel.IsNotModified(err):
				r.Done, r.Note = true, "already like that"
			default:
				r.Error = explain(err)
			}
			rsp.Results = append(rsp.Results, r)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to change settings: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_set_chat_username ----

// nolint:lll
type ChatUsernameArguments struct {
	Chat     string `json:"chat" jsonschema:"required,description=Supergroup or channel you own: name from tg_dialogs\\, @username\\, link or marked id"`
	Username string `json:"username" jsonschema:"description=New public @username (5-32 characters a-z\\, 0-9\\, _). Empty makes the chat private"`
	kernel.Confirm
}

func (c *Module) SetChatUsername(args ChatUsernameArguments) (*mcp.ToolResponse, error) {
	name := strings.TrimPrefix(strings.TrimSpace(args.Username), "@")
	return c.chatEdit(args.Chat, "set username", func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
		ch, ok := kernel.InputChannel(peer)
		if !ok {
			return errors.New("only supergroups and channels have a username (upgrade a basic group first)")
		}
		if name != "" {
			free, err := api.ChannelsCheckUsername(ctx, &tg.ChannelsCheckUsernameRequest{Channel: ch, Username: name})
			if err != nil {
				return fmt.Errorf("check @%s: %w", name, err)
			}
			if !free {
				return fmt.Errorf("@%s is taken", name)
			}
		}
		_, err := api.ChannelsUpdateUsername(ctx, &tg.ChannelsUpdateUsernameRequest{Channel: ch, Username: name})
		if err != nil && strings.Contains(err.Error(), "USERNAME_NOT_MODIFIED") {
			return nil
		}
		return err
	})
}

// ---- tg_set_discussion_group ----

// nolint:lll
type DiscussionGroupArguments struct {
	Channel string `json:"channel" jsonschema:"required,description=Channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Group   string `json:"group,omitempty" jsonschema:"description=Supergroup to use for comments. Empty unlinks the current one"`
	kernel.Confirm
}

func (c *Module) SetDiscussionGroup(args DiscussionGroupArguments) (*mcp.ToolResponse, error) {
	rsp := ChatChangeResponse{}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Channel, kernel.TierDestructive)
		if err != nil {
			return err
		}
		ch, ok := kernel.InputChannel(peer)
		if !ok {
			return errors.New("channel must be a channel")
		}
		rsp.Chat = c.chatRefOf(peer)
		var group tg.InputChannelClass = &tg.InputChannelEmpty{}
		if g := strings.TrimSpace(args.Group); g != "" {
			gp, err := c.ResolveTarget(ctx, api, g, kernel.TierDestructive)
			if err != nil {
				return err
			}
			gch, ok := kernel.InputChannel(gp)
			if !ok {
				return errors.New("the discussion group must be a supergroup (upgrade a basic group first)")
			}
			group = gch
			rsp.Note = "comments now go to " + c.chatRefOf(gp).Title
		} else {
			rsp.Note = "discussion group unlinked"
		}
		if _, err := api.ChannelsSetDiscussionGroup(ctx, &tg.ChannelsSetDiscussionGroupRequest{Broadcast: ch, Group: group}); err != nil {
			return fmt.Errorf("set discussion group: %w", err)
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to set discussion group: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
