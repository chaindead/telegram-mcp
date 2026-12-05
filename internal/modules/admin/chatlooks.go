package admin

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_edit_chat_appearance ----

// nolint:lll
type ChatAppearanceArguments struct {
	Chat              string `json:"chat" jsonschema:"required,description=Group or channel you administer: name from tg_dialogs\\, @username\\, link or marked id"`
	Color             *int   `json:"color,omitempty" jsonschema:"description=Supergroups and channels: name and link color (0-20; Telegram's palette). Higher colors and backgrounds need boosts"`
	BackgroundEmojiID string `json:"background_emoji_id,omitempty" jsonschema:"description=Custom emoji id shown as the background pattern of replies and link previews (with color)"`
	ProfileColor      *int   `json:"profile_color,omitempty" jsonschema:"description=Channels: profile page color (0-15; -1 removes). Needs boosts"`
	StickerSet        string `json:"sticker_set,omitempty" jsonschema:"description=Supergroups: sticker set members can use\\, by short name or t.me/addstickers link; none removes it. Needs boosts or a large group"`
	EmojiStatus       string `json:"emoji_status,omitempty" jsonschema:"description=Channels: custom emoji id shown next to the name; none removes it. Needs boosts"`
	EmojiStatusFor    string `json:"emoji_status_for,omitempty" jsonschema:"description=How long the emoji status shows: e.g. 1h\\, 7d; empty keeps it"`
	Theme             string `json:"theme,omitempty" jsonschema:"description=Chat theme by its emoji (for example 🏠\\, ❄️\\, 🌷); none removes it. Every member sees it"`
	kernel.Confirm
}

var stickerLinkRe = regexp.MustCompile(`(?:t\.me|telegram\.me)/addstickers/([A-Za-z0-9_]+)`)

func stickerShortName(s string) string {
	s = strings.TrimSpace(s)
	if m := stickerLinkRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

func optEmojiID(s, field string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New(field + ": a custom emoji id (a number), or none")
	}
	return id, nil
}

func (a ChatAppearanceArguments) settings() ([]chatSetting, error) {
	var out []chatSetting
	channelOnly := func(name, why string, fn func(ctx context.Context, api *tg.Client, ch *tg.InputChannel) error) {
		out = append(out, chatSetting{name: name, run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			ch, ok := kernel.InputChannel(peer)
			if !ok {
				return errors.New(why)
			}
			return fn(ctx, api, ch)
		}})
	}

	if a.Color != nil || a.BackgroundEmojiID != "" {
		req := &tg.ChannelsUpdateColorRequest{}
		if a.Color != nil {
			if *a.Color < 0 || *a.Color > 20 {
				return nil, errors.New("color: 0 to 20")
			}
			req.SetColor(*a.Color)
		}
		if a.BackgroundEmojiID != "" {
			id, err := optEmojiID(a.BackgroundEmojiID, "background_emoji_id")
			if err != nil {
				return nil, err
			}
			req.SetBackgroundEmojiID(id)
		}
		channelOnly("color", "only supergroups and channels have a color", func(ctx context.Context, api *tg.Client, ch *tg.InputChannel) error {
			req.Channel = ch
			_, err := api.ChannelsUpdateColor(ctx, req)
			return err
		})
	}
	if a.ProfileColor != nil {
		pc := *a.ProfileColor
		if pc < -1 || pc > 15 {
			return nil, errors.New("profile_color: 0 to 15, or -1 to remove")
		}
		channelOnly("profile_color", "only channels have a profile color", func(ctx context.Context, api *tg.Client, ch *tg.InputChannel) error {
			req := &tg.ChannelsUpdateColorRequest{Channel: ch, ForProfile: true}
			if pc >= 0 {
				req.SetColor(pc)
			}
			_, err := api.ChannelsUpdateColor(ctx, req)
			return err
		})
	}
	if s := strings.TrimSpace(a.StickerSet); s != "" {
		var set tg.InputStickerSetClass = &tg.InputStickerSetEmpty{}
		if !strings.EqualFold(s, "none") {
			set = &tg.InputStickerSetShortName{ShortName: stickerShortName(s)}
		}
		channelOnly("sticker_set", "only supergroups have a sticker set", func(ctx context.Context, api *tg.Client, ch *tg.InputChannel) error {
			_, err := api.ChannelsSetStickers(ctx, &tg.ChannelsSetStickersRequest{Channel: ch, Stickerset: set})
			return err
		})
	}
	if s := strings.TrimSpace(a.EmojiStatus); s != "" {
		var status tg.EmojiStatusClass = &tg.EmojiStatusEmpty{}
		if !strings.EqualFold(s, "none") {
			id, err := optEmojiID(s, "emoji_status")
			if err != nil {
				return nil, err
			}
			st := &tg.EmojiStatus{DocumentID: id}
			if a.EmojiStatusFor != "" {
				u, err := kernel.MuteUntil(a.EmojiStatusFor, time.Now())
				if err != nil || u == kernel.MuteForever {
					return nil, errors.New("emoji_status_for: e.g. 1h, 7d")
				}
				st.SetUntil(u)
			}
			status = st
		}
		channelOnly("emoji_status", "only channels have an emoji status", func(ctx context.Context, api *tg.Client, ch *tg.InputChannel) error {
			_, err := api.ChannelsUpdateEmojiStatus(ctx, &tg.ChannelsUpdateEmojiStatusRequest{Channel: ch, EmojiStatus: status})
			return err
		})
	}
	if s := strings.TrimSpace(a.Theme); s != "" {
		emoticon := s
		if strings.EqualFold(s, "none") {
			emoticon = ""
		}
		out = append(out, chatSetting{name: "theme", run: func(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
			_, err := api.MessagesSetChatTheme(ctx, &tg.MessagesSetChatThemeRequest{Peer: peer, Emoticon: emoticon})
			return err
		}})
	}
	if len(out) == 0 {
		return nil, errors.New("nothing to change: set color, profile_color, sticker_set, emoji_status or theme")
	}
	return out, nil
}

// EditChatAppearance changes how a group or channel looks; each part is
// reported on its own.
func (c *Module) EditChatAppearance(args ChatAppearanceArguments) (*mcp.ToolResponse, error) {
	settings, err := args.settings()
	if err != nil {
		return nil, err
	}
	return c.applyChatSettings(args.Chat, settings, func(err error) string {
		if tgerr.Is(err, "BOOSTS_REQUIRED") || strings.Contains(err.Error(), "BOOST") {
			return "needs more boosts on this channel or group: " + err.Error()
		}
		return err.Error()
	})
}
