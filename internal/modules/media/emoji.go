package media

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

type EmojiPack struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	ShortName   string `json:"short_name"`
	Count       int    `json:"count"`
	Emoji       bool   `json:"emoji"`
	Archived    bool   `json:"archived,omitempty"`
	Official    bool   `json:"official,omitempty"`
	URL         string `json:"url"`
	InstalledAt string `json:"installed_at,omitempty"`
}

func emojiPack(s tg.StickerSet) EmojiPack {
	kind := "addstickers"
	if s.Emojis {
		kind = "addemoji"
	}
	p := EmojiPack{
		ID: strconv.FormatInt(s.ID, 10), Title: s.Title, ShortName: s.ShortName, Count: s.Count,
		Emoji: s.Emojis, Archived: s.Archived, Official: s.Official,
		URL: "https://t.me/" + kind + "/" + s.ShortName,
	}
	if d, ok := s.GetInstalledDate(); ok {
		p.InstalledAt = kernel.FormatTime(d)
	}
	return p
}

// ---- tg_get_custom_emoji_packs ----

// nolint:lll
type EmojiPacksArguments struct {
	Query    string `json:"query,omitempty" jsonschema:"description=Search custom emoji packs by keyword"`
	Featured bool   `json:"featured,omitempty" jsonschema:"description=Featured packs instead of your installed ones"`
	Limit    int    `json:"limit,omitempty" jsonschema:"description=Max packs (default 50\\, max 200)"`
}

type EmojiPacksResponse struct {
	Source  string      `json:"source"`
	Results []EmojiPack `json:"results"`
}

// GetCustomEmojiPacks lists installed, featured or matching custom emoji packs.
func (c *Module) GetCustomEmojiPacks(args EmojiPacksArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 50, 200)
	rsp := EmojiPacksResponse{Results: []EmojiPack{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var sets []tg.StickerSet
		covered := func(cs []tg.StickerSetCoveredClass) {
			for _, s := range cs {
				sets = append(sets, s.GetSet())
			}
		}
		switch q := strings.TrimSpace(args.Query); {
		case q != "":
			rsp.Source = "search"
			raw, err := api.MessagesSearchEmojiStickerSets(ctx, &tg.MessagesSearchEmojiStickerSetsRequest{Q: q})
			if err != nil {
				return fmt.Errorf("search emoji packs: %w", err)
			}
			if v, ok := raw.(*tg.MessagesFoundStickerSets); ok {
				covered(v.Sets)
			}
		case args.Featured:
			rsp.Source = "featured"
			raw, err := api.MessagesGetFeaturedEmojiStickers(ctx, 0)
			if err != nil {
				return fmt.Errorf("get featured emoji packs: %w", err)
			}
			if v, ok := raw.(*tg.MessagesFeaturedStickers); ok {
				covered(v.Sets)
			}
		default:
			rsp.Source = "installed"
			raw, err := api.MessagesGetEmojiStickers(ctx, 0)
			if err != nil {
				return fmt.Errorf("get emoji packs: %w", err)
			}
			if v, ok := raw.(*tg.MessagesAllStickers); ok {
				sets = v.Sets
			}
		}
		for _, s := range sets {
			if len(rsp.Results) == limit {
				break
			}
			rsp.Results = append(rsp.Results, emojiPack(s))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get emoji packs: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_custom_emoji_pack ----

type EmojiPackArguments struct {
	Pack string `json:"pack" jsonschema:"required,description=Pack short name or link (t.me/addemoji/<name> or t.me/addstickers/<name>)"`
}

type EmojiItem struct {
	DocumentID string `json:"document_id"`
	Alt        string `json:"alt,omitempty"`
	Free       bool   `json:"free,omitempty"`
	Format     string `json:"format"`
}

type EmojiPackResponse struct {
	Pack   EmojiPack   `json:"pack"`
	Emojis []EmojiItem `json:"emojis"`
}

var (
	packLinkRe = regexp.MustCompile(`(?:addemoji|addstickers)/([A-Za-z0-9_]+)`)
	packSetRe  = regexp.MustCompile(`set=([A-Za-z0-9_]+)`)
	packNameRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
)

// packShortName extracts a sticker set short name from a name or link.
func packShortName(s string) string {
	s = strings.TrimSpace(s)
	if m := packLinkRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if m := packSetRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if packNameRe.MatchString(s) {
		return s
	}
	return ""
}

func documentFormat(d *tg.Document) string {
	switch d.MimeType {
	case "application/x-tgsticker":
		return "animated"
	case "video/webm":
		return "video"
	}
	return "static"
}

// GetCustomEmojiPack lists the emojis of one pack (works for sticker packs too).
func (c *Module) GetCustomEmojiPack(args EmojiPackArguments) (*mcp.ToolResponse, error) {
	name := packShortName(args.Pack)
	if name == "" {
		return nil, errors.New("pack must be a short name or a t.me/addemoji or t.me/addstickers link")
	}
	rsp := EmojiPackResponse{Emojis: []EmojiItem{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		raw, err := api.MessagesGetStickerSet(ctx, &tg.MessagesGetStickerSetRequest{Stickerset: &tg.InputStickerSetShortName{ShortName: name}})
		if tgerr.Is(err, "STICKERSET_INVALID") {
			return fmt.Errorf("pack %q not found", name)
		}
		if err != nil {
			return fmt.Errorf("get pack: %w", err)
		}
		set, ok := raw.(*tg.MessagesStickerSet)
		if !ok {
			return fmt.Errorf("pack %q not found", name)
		}
		rsp.Pack = emojiPack(set.Set)

		alt := map[int64]string{}
		for _, p := range set.Packs {
			for _, id := range p.Documents {
				if _, ok := alt[id]; !ok {
					alt[id] = p.Emoticon
				}
			}
		}
		for _, dc := range set.Documents {
			d, ok := dc.(*tg.Document)
			if !ok {
				continue
			}
			item := EmojiItem{DocumentID: strconv.FormatInt(d.ID, 10), Alt: alt[d.ID], Format: documentFormat(d)}
			for _, a := range d.Attributes {
				switch v := a.(type) {
				case *tg.DocumentAttributeCustomEmoji:
					item.Alt, item.Free = v.Alt, v.Free
				case *tg.DocumentAttributeSticker:
					if v.Alt != "" {
						item.Alt = v.Alt
					}
				}
			}
			rsp.Emojis = append(rsp.Emojis, item)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get pack: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
