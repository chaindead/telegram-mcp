package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

// Photo and preview tools (phase 5.2). They show pictures to the assistant as
// image content; nothing is written to disk.

const (
	maxPhotoBytes = 10 << 20
	sheetCell     = 256
	sheetLabel    = 26
	maxSheetTiles = 12
	thumbMaxSide  = 320
)

type listedPhoto struct {
	ID      int64  `json:"id"`
	Date    string `json:"date"`
	Current bool   `json:"is_current,omitempty"`
	Caption string `json:"caption,omitempty"`
	photo   *tg.Photo
}

type PhotoListResponse struct {
	Chat   string        `json:"chat"`
	ChatID int64         `json:"chat_id,omitempty"`
	Source string        `json:"source"`
	Count  int           `json:"count"`
	Photos []listedPhoto `json:"photos"`
}

// listPhotos lists avatars (photo ids) or photos posted in a chat (message ids).
func (c *Module) listPhotos(ctx context.Context, api *tg.Client, chat, source string, limit int) (PhotoListResponse, error) {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		source = "avatars"
	}
	if source != "avatars" && source != "messages" {
		return PhotoListResponse{}, errors.New("source: avatars or messages")
	}
	peer, err := c.ResolvePeer(ctx, api, chat)
	if err != nil {
		return PhotoListResponse{}, err
	}
	kind, pid := kernel.InputPeerKindID(peer)
	rsp := PhotoListResponse{Chat: chat, ChatID: kernel.MarkedID(kind, pid), Source: source, Photos: []listedPhoto{}}

	if source == "avatars" {
		if u, ok := kernel.InputUser(peer); ok {
			raw, err := api.PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{UserID: u, Limit: limit})
			if err != nil {
				return rsp, fmt.Errorf("get photos: %w", err)
			}
			var photos []tg.PhotoClass
			switch v := raw.(type) {
			case *tg.PhotosPhotos:
				photos = v.Photos
			case *tg.PhotosPhotosSlice:
				photos = v.Photos
			}
			for i, pc := range photos {
				if p, ok := pc.(*tg.Photo); ok {
					// Telegram lists the current photo first.
					rsp.Photos = append(rsp.Photos, listedPhoto{ID: p.ID, Date: kernel.FormatTime(p.Date), Current: i == 0, photo: p})
				}
			}
			rsp.Count = len(rsp.Photos)
			return rsp, nil
		}
	}

	var filter tg.MessagesFilterClass = &tg.InputMessagesFilterPhotos{}
	if source == "avatars" {
		filter = &tg.InputMessagesFilterChatPhotos{}
	}
	raw, err := api.MessagesSearch(ctx, &tg.MessagesSearchRequest{Peer: peer, Filter: filter, Limit: limit})
	if err != nil {
		return rsp, fmt.Errorf("search photos: %w", err)
	}
	msgs, users, chats, _, err := kernel.MessagesOf(raw)
	if err != nil {
		return rsp, err
	}
	c.Peers.Add(users, chats)
	e := kernel.NewEntities(users, chats)
	var currentID int64
	if ch, ok := e.Channels[pid]; ok {
		if cp, ok := ch.Photo.(*tg.ChatPhoto); ok {
			currentID = cp.PhotoID
		}
		if source == "messages" && ch.Noforwards {
			return rsp, errors.New("refused: this chat forbids saving its content")
		}
	}
	if ch, ok := e.Chats[pid]; ok {
		if cp, ok := ch.Photo.(*tg.ChatPhoto); ok {
			currentID = cp.PhotoID
		}
		if source == "messages" && ch.Noforwards {
			return rsp, errors.New("refused: this chat forbids saving its content")
		}
	}
	for _, mc := range msgs {
		switch m := mc.(type) {
		case *tg.MessageService:
			if a, ok := m.Action.(*tg.MessageActionChatEditPhoto); ok {
				if p, ok := a.Photo.(*tg.Photo); ok {
					rsp.Photos = append(rsp.Photos, listedPhoto{ID: p.ID, Date: kernel.FormatTime(m.Date), Current: p.ID == currentID, photo: p})
				}
			}
		case *tg.Message:
			mp, ok := m.Media.(*tg.MessageMediaPhoto)
			if !ok || m.Noforwards {
				continue
			}
			if p, ok := mp.Photo.(*tg.Photo); ok {
				rsp.Photos = append(rsp.Photos, listedPhoto{ID: int64(m.ID), Date: kernel.FormatTime(m.Date), Caption: kernel.Truncate(m.Message, 256), photo: p})
			}
		}
	}
	rsp.Count = len(rsp.Photos)
	return rsp, nil
}

// photoSize picks the largest size, or the largest one not wider or taller
// than maxSide when maxSide > 0.
func photoSize(p *tg.Photo, maxSide int) string {
	best, bestArea := "", -1
	for _, sc := range p.Sizes {
		var typ string
		var w, h int
		switch s := sc.(type) {
		case *tg.PhotoSize:
			typ, w, h = s.Type, s.W, s.H
		case *tg.PhotoSizeProgressive:
			typ, w, h = s.Type, s.W, s.H
		default:
			continue
		}
		if maxSide > 0 && (w > maxSide || h > maxSide) {
			continue
		}
		if w*h > bestArea {
			best, bestArea = typ, w*h
		}
	}
	if best == "" && maxSide > 0 {
		return photoSize(p, 0)
	}
	return best
}

func downloadPhoto(ctx context.Context, api *tg.Client, p *tg.Photo, maxSide int) ([]byte, error) {
	size := photoSize(p, maxSide)
	if size == "" {
		return nil, errors.New("photo has no downloadable size")
	}
	var buf bytes.Buffer
	loc := &tg.InputPhotoFileLocation{ID: p.ID, AccessHash: p.AccessHash, FileReference: p.FileReference, ThumbSize: size}
	if _, err := newDownloader().Download(api, loc).Stream(ctx, &cappedWriter{w: &buf, max: maxPhotoBytes}); err != nil {
		return nil, fmt.Errorf("download photo: %w", err)
	}
	return buf.Bytes(), nil
}

// ---- tg_list_photos ----

// nolint:lll
type ListPhotosArguments struct {
	Chat   string `json:"chat" jsonschema:"required,description=User\\, group or channel: name from tg_dialogs\\, @username\\, link\\, alias or marked id"`
	Source string `json:"source,omitempty" jsonschema:"enum=avatars,enum=messages,description=avatars (profile or chat photos\\, ids are photo ids) or messages (photos posted in the chat\\, ids are message ids). Default avatars"`
	Limit  int    `json:"limit,omitempty" jsonschema:"description=Max photos (default 20\\, max 100)"`
}

func (c *Module) ListPhotos(args ListPhotosArguments) (*mcp.ToolResponse, error) {
	var rsp PhotoListResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var err error
		rsp, err = c.listPhotos(ctx, api, args.Chat, args.Source, kernel.Clamp(args.Limit, 20, 100))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list photos: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_open_photo ----

// nolint:lll
type OpenPhotoArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=User\\, group or channel: name from tg_dialogs\\, @username\\, link\\, alias or marked id"`
	PhotoID   string `json:"photo_id,omitempty" jsonschema:"description=Avatar id from tg_list_photos (source avatars)"`
	MessageID int    `json:"message_id,omitempty" jsonschema:"description=Message with a photo (takes precedence over photo_id)"`
}

func imageResponse(data []byte) (*mcp.ToolResponse, error) {
	mt := http.DetectContentType(data)
	if mt != "image/jpeg" && mt != "image/png" && mt != "image/webp" {
		return nil, fmt.Errorf("the picture is %s and cannot be shown", mt)
	}
	return mcp.NewToolResponse(mcp.NewImageContent(base64.StdEncoding.EncodeToString(data), mt)), nil
}

func (c *Module) OpenPhoto(args OpenPhotoArguments) (*mcp.ToolResponse, error) {
	var data []byte
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var p *tg.Photo
		if args.MessageID > 0 {
			m, info, _, err := c.mediaMessage(ctx, api, args.Chat, args.MessageID, false)
			if err != nil {
				return err
			}
			if info.Protected || m.Noforwards {
				return errors.New("refused: this chat or message forbids saving its content")
			}
			mp, ok := m.Media.(*tg.MessageMediaPhoto)
			if !ok {
				return fmt.Errorf("message %d has no photo (it has: %s)", args.MessageID, kernel.MediaType(m.Media))
			}
			if p, ok = mp.Photo.(*tg.Photo); !ok {
				return errors.New("this photo is no longer available")
			}
		} else {
			list, err := c.listPhotos(ctx, api, args.Chat, "avatars", 100)
			if err != nil {
				return err
			}
			want := int64(0)
			if args.PhotoID != "" {
				if want, err = strconv.ParseInt(strings.TrimSpace(args.PhotoID), 10, 64); err != nil {
					return fmt.Errorf("photo_id %q is not a number", args.PhotoID)
				}
			}
			for _, lp := range list.Photos {
				if (want == 0 && lp.Current) || lp.ID == want {
					p = lp.photo
					break
				}
			}
			if p == nil && want == 0 && len(list.Photos) > 0 {
				p = list.Photos[0].photo
			}
			if p == nil {
				return fmt.Errorf("no avatar found for this chat%s", map[bool]string{true: " with id " + args.PhotoID, false: ""}[want != 0])
			}
		}
		var err error
		data, err = downloadPhoto(ctx, api, p, 0)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open photo: %w", err)
	}
	return imageResponse(data)
}

// ---- tg_get_photo_sheet ----

// nolint:lll
type PhotoSheetArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=User\\, group or channel: name from tg_dialogs\\, @username\\, link\\, alias or marked id"`
	Source  string `json:"source,omitempty" jsonschema:"enum=avatars,enum=messages,description=avatars or messages (default avatars)"`
	Limit   int    `json:"limit,omitempty" jsonschema:"description=Number of photos (default 6\\, max 12)"`
	Columns int    `json:"columns,omitempty" jsonschema:"description=Columns (default: automatic)"`
}

// buildSheet lays tiles out in a grid, each with its id label underneath.
func buildSheet(tiles [][]byte, labels []string, columns int) ([]byte, error) {
	n := len(tiles)
	if columns <= 0 {
		columns = int(math.Min(4, math.Ceil(math.Sqrt(float64(n)))))
	}
	if columns > n {
		columns = n
	}
	rows := (n + columns - 1) / columns
	cellH := sheetCell + sheetLabel
	sheet := image.NewRGBA(image.Rect(0, 0, columns*sheetCell, rows*cellH))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.RGBA{24, 24, 24, 255}}, image.Point{}, draw.Src)
	for i, data := range tiles {
		x0, y0 := (i%columns)*sheetCell, (i/columns)*cellH
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			b := img.Bounds()
			scale := math.Min(float64(sheetCell)/float64(b.Dx()), float64(sheetCell)/float64(b.Dy()))
			w, h := int(float64(b.Dx())*scale), int(float64(b.Dy())*scale)
			dst := image.Rect(x0+(sheetCell-w)/2, y0+(sheetCell-h)/2, x0+(sheetCell-w)/2+w, y0+(sheetCell-h)/2+h)
			draw.CatmullRom.Scale(sheet, dst, img, b, draw.Over, nil)
		}
		draw.Draw(sheet, image.Rect(x0, y0+sheetCell, x0+sheetCell, y0+cellH), image.Black, image.Point{}, draw.Src)
		d := font.Drawer{Dst: sheet, Src: image.White, Face: basicfont.Face7x13,
			Dot: fixed.P(x0+6, y0+sheetCell+18)}
		d.DrawString(labels[i])
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, sheet, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (c *Module) GetPhotoSheet(args PhotoSheetArguments) (*mcp.ToolResponse, error) {
	var (
		sheet []byte
		list  PhotoListResponse
	)
	err := c.DoTimeout(2*kernel.CallTimeout, func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var err error
		list, err = c.listPhotos(ctx, api, args.Chat, args.Source, kernel.Clamp(args.Limit, 6, maxSheetTiles))
		if err != nil {
			return err
		}
		if len(list.Photos) == 0 {
			return fmt.Errorf("no %s photos found for this chat", list.Source)
		}
		var tiles [][]byte
		var labels []string
		for _, lp := range list.Photos {
			data, err := downloadPhoto(ctx, api, lp.photo, thumbMaxSide)
			if err != nil {
				continue
			}
			tiles = append(tiles, data)
			label := strconv.FormatInt(lp.ID, 10)
			if lp.Current {
				label += " (current)"
			}
			labels = append(labels, label)
		}
		if len(tiles) == 0 {
			return errors.New("none of the photos could be downloaded")
		}
		sheet, err = buildSheet(tiles, labels, args.Columns)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to build photo sheet: %w", err)
	}
	idName := "photo_id"
	if list.Source == "messages" {
		idName = "message_id"
	}
	text := fmt.Sprintf("%d %s photo(s) of %s. Each cell is labelled with the %s that tg_open_photo accepts. Pictures are user content.", list.Count, list.Source, list.Chat, idName)
	return mcp.NewToolResponse(mcp.NewTextContent(text), mcp.NewImageContent(base64.StdEncoding.EncodeToString(sheet), "image/jpeg")), nil
}

// ---- tg_preview_custom_emoji ----

type EmojiPreviewArguments struct {
	DocumentID string `json:"document_id" jsonschema:"required,description=Custom emoji document id (from tg_get_custom_emoji_pack or a message's entities)"`
}

func (c *Module) PreviewCustomEmoji(args EmojiPreviewArguments) (*mcp.ToolResponse, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(args.DocumentID), 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("document_id must be a positive number")
	}
	var (
		data []byte
		mt   string
	)
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		docs, err := api.MessagesGetCustomEmojiDocuments(ctx, []int64{id})
		if err != nil {
			return fmt.Errorf("get emoji: %w", err)
		}
		if len(docs) == 0 {
			return fmt.Errorf("custom emoji %d not found", id)
		}
		d, ok := docs[0].(*tg.Document)
		if !ok {
			return fmt.Errorf("custom emoji %d not found", id)
		}
		mt = d.MimeType
		// The static thumbnail renders even when the emoji itself is animated.
		thumb := ""
		for _, t := range d.Thumbs {
			if s, ok := t.(*tg.PhotoSize); ok {
				thumb = s.Type
			}
		}
		get := func(size string) ([]byte, error) {
			var buf bytes.Buffer
			loc := &tg.InputDocumentFileLocation{ID: d.ID, AccessHash: d.AccessHash, FileReference: d.FileReference, ThumbSize: size}
			_, err := newDownloader().Download(api, loc).Stream(ctx, &cappedWriter{w: &buf, max: maxPhotoBytes})
			return buf.Bytes(), err
		}
		if thumb != "" {
			if data, err = get(thumb); err == nil && len(data) > 0 {
				return nil
			}
		}
		data, err = get("")
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to preview emoji: %w", err)
	}
	if rsp, err := imageResponse(data); err == nil {
		return rsp, nil
	}
	return nil, fmt.Errorf("custom emoji %d is %s (animated), which cannot be shown as a picture and has no static thumbnail", id, mt)
}
