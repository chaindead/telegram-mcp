package tg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// Media sending tools (phase 2.2). Files are only ever read from the upload
// folder (TG_UPLOAD_DIR); paths that leave it, also through symlinks, are
// refused.

const (
	DefaultUploadMaxMB = 50
	maxCaptionLength   = 1024
	maxAlbumFiles      = 10
	maxUploadListing   = 200
)

// SetUploadDir sets the only folder files may be sent from and the size cap.
func (c *Client) SetUploadDir(dir string, maxMB int) {
	c.uploadDir = dir
	if maxMB <= 0 {
		maxMB = DefaultUploadMaxMB
	}
	c.uploadMax = int64(maxMB) << 20
}

// uploadRoot returns the real path of the upload folder, creating it if needed.
func (c *Client) uploadRoot() (string, error) {
	if c.uploadDir == "" {
		return "", errors.New("upload folder is not configured (TG_UPLOAD_DIR)")
	}
	if err := os.MkdirAll(c.uploadDir, 0700); err != nil {
		return "", fmt.Errorf("upload folder: %w", err)
	}
	return filepath.EvalSymlinks(c.uploadDir)
}

type uploadFile struct {
	path string
	name string
	size int64
}

// uploadPath resolves a file name relative to the upload folder and checks
// that it really is a regular file inside it, within the size cap.
func (c *Client) uploadPath(name string) (uploadFile, error) {
	root, err := c.uploadRoot()
	if err != nil {
		return uploadFile{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return uploadFile{}, errors.New("file is empty")
	}
	p := name
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return uploadFile{}, fmt.Errorf("file %q not found in the upload folder (see tg_list_upload_files)", name)
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return uploadFile{}, fmt.Errorf("refused: %q is outside the upload folder", name)
	}
	fi, err := os.Stat(real)
	if err != nil {
		return uploadFile{}, err
	}
	if !fi.Mode().IsRegular() {
		return uploadFile{}, fmt.Errorf("%q is not a regular file", name)
	}
	if fi.Size() == 0 {
		return uploadFile{}, fmt.Errorf("%q is empty", name)
	}
	if fi.Size() > c.uploadMax {
		return uploadFile{}, fmt.Errorf("%q is %s; the upload limit is %s (TG_UPLOAD_MAX_MB)", name, humanSize(fi.Size()), humanSize(c.uploadMax))
	}
	return uploadFile{path: real, name: filepath.Base(real), size: fi.Size()}, nil
}

// fileKey identifies file contents for the same-content check of the send log.
func fileKey(paths ...string) (string, error) {
	h := sha256.New()
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", err
		}
	}
	return textHash("file:" + hex.EncodeToString(h.Sum(nil))), nil
}

func newUploader(api *tg.Client) *uploader.Uploader {
	return uploader.NewUploader(api).WithPartSize(uploader.MaximumPartSize).WithThreads(2)
}

// mediaKinds says how a file is sent.
const (
	kindAuto     = "auto"
	kindDocument = "document"
	kindVoice    = "voice"
	kindGIF      = "gif"
	kindSticker  = "sticker"
)

func mimeOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".webp":
		return "image/webp"
	case ".mp4":
		return "video/mp4"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return strings.SplitN(t, ";", 2)[0]
	}
	return "application/octet-stream"
}

// buildMedia turns an uploaded file into the media to send.
func buildMedia(f tg.InputFileClass, name, kind string) (tg.InputMediaClass, error) {
	ext := strings.ToLower(filepath.Ext(name))
	mt := mimeOf(name)
	doc := &tg.InputMediaUploadedDocument{File: f, MimeType: mt,
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: name}}}

	switch kind {
	case "", kindAuto:
		switch {
		case ext == ".jpg" || ext == ".jpeg" || ext == ".png":
			return &tg.InputMediaUploadedPhoto{File: f}, nil
		case strings.HasPrefix(mt, "video/"):
			doc.Attributes = append(doc.Attributes, &tg.DocumentAttributeVideo{SupportsStreaming: true})
		case strings.HasPrefix(mt, "audio/"):
			doc.Attributes = append(doc.Attributes, &tg.DocumentAttributeAudio{})
		}
		return doc, nil
	case kindDocument:
		doc.ForceFile = true
		return doc, nil
	case kindVoice:
		if mt != "audio/ogg" {
			return nil, errors.New("a voice message must be an .ogg file with Opus audio")
		}
		doc.Attributes = []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true}}
		return doc, nil
	case kindGIF:
		switch ext {
		case ".mp4":
			doc.Attributes = append(doc.Attributes, &tg.DocumentAttributeAnimated{}, &tg.DocumentAttributeVideo{})
		case ".gif":
			doc.Attributes = append(doc.Attributes, &tg.DocumentAttributeAnimated{})
		default:
			return nil, errors.New("a GIF must be a .gif or a silent .mp4 file")
		}
		return doc, nil
	case kindSticker:
		if ext != ".webp" {
			return nil, errors.New("a sticker file must be .webp (or use sticker_set)")
		}
		doc.Attributes = append(doc.Attributes, &tg.DocumentAttributeSticker{Stickerset: &tg.InputStickerSetEmpty{}})
		return doc, nil
	}
	return nil, fmt.Errorf("unknown kind %q", kind)
}

func checkCaption(caption string) error {
	if n := utf8.RuneCountInString(caption); n > maxCaptionLength {
		return fmt.Errorf("caption is %d characters; Telegram allows %d", n, maxCaptionLength)
	}
	return nil
}

type MediaSentResponse struct {
	Sent        bool    `json:"sent"`
	ScheduledAt string  `json:"scheduled_at,omitempty"`
	Chat        string  `json:"chat"`
	MessageID   int     `json:"message_id,omitempty"`
	MessageIDs  []int   `json:"message_ids,omitempty"`
	Files       int     `json:"files"`
	Bytes       int64   `json:"bytes"`
	Seconds     float64 `json:"upload_seconds"`
}

// sendMedia uploads one file (after the send checks pass) and sends it.
// mediaPost is what goes with a file: caption, formatting and delivery.
type mediaPost struct {
	caption    string
	format     string
	silent     bool
	replyTo    int
	scheduleAt string
}

func (c *Client) sendMedia(chat, file, kind string, post mediaPost) (*mcp.ToolResponse, error) {
	caption, entities, err := c.formatText(post.caption, post.format)
	if err != nil {
		return nil, err
	}
	if err := checkLength("caption", caption, maxCaptionLength); err != nil {
		return nil, err
	}
	schedule, err := parseSchedule(post.scheduleAt, time.Now())
	if err != nil {
		return nil, err
	}
	uf, err := c.uploadPath(file)
	if err != nil {
		return nil, err
	}
	key, err := fileKey(uf.path)
	if err != nil {
		return nil, err
	}

	rsp := MediaSentResponse{Chat: chat, Files: 1, Bytes: uf.size}
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, chat, key, !schedule.IsZero(), func(peer tg.InputPeerClass) (int, error) {
			start := time.Now()
			up, err := newUploader(api).FromPath(ctx, uf.path)
			if err != nil {
				return 0, fmt.Errorf("upload: %w", err)
			}
			media, err := buildMedia(up, uf.name, kind)
			if err != nil {
				return 0, err
			}
			rid, err := randomID()
			if err != nil {
				return 0, err
			}
			req := &tg.MessagesSendMediaRequest{Peer: peer, Media: media, Message: caption, RandomID: rid, Silent: post.silent}
			if len(entities) > 0 {
				req.SetEntities(entities)
			}
			if post.replyTo > 0 {
				req.SetReplyTo(&tg.InputReplyToMessage{ReplyToMsgID: post.replyTo})
			}
			if !schedule.IsZero() {
				req.SetScheduleDate(int(schedule.Unix()))
			}
			updates, err := api.MessagesSendMedia(ctx, req)
			if err != nil {
				return 0, fmt.Errorf("send: %w", err)
			}
			rsp.Sent = true
			rsp.Seconds = time.Since(start).Round(10 * time.Millisecond).Seconds()
			rsp.MessageID = sentMessageID(updates, rid)
			if !schedule.IsZero() {
				rsp.ScheduledAt = schedule.Format(time.DateTime)
			}
			return rsp.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send file: %w", err)
	}
	return jsonResponse(rsp)
}

// nolint:lll
type SendFileArguments struct {
	Chat       string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	File       string `json:"file" jsonschema:"required,description=File name inside the upload folder (see tg_list_upload_files)"`
	Caption    string `json:"caption,omitempty" jsonschema:"description=Caption (up to 1024 characters)"`
	AsDocument bool   `json:"as_document,omitempty" jsonschema:"description=Send photos and videos as plain files (no compression)"`
	Silent     bool   `json:"silent,omitempty" jsonschema:"description=Send without notification sound"`
	ReplyTo    int    `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
	Format     string `json:"format,omitempty" jsonschema:"enum=plain,enum=html,description=Caption format: plain (default) or html (<b>\\, <i>\\, <u>\\, <s>\\, <a href>\\, <code>\\, <pre>\\, <blockquote>\\, <tg-spoiler>)"`
	ScheduleAt string `json:"schedule_at,omitempty" jsonschema:"description=Schedule with Telegram instead of sending now: RFC3339 or 'YYYY-MM-DD HH:MM' in local time"`
}

func (c *Client) SendFile(args SendFileArguments) (*mcp.ToolResponse, error) {
	kind := kindAuto
	if args.AsDocument {
		kind = kindDocument
	}
	return c.sendMedia(args.Chat, args.File, kind, mediaPost{caption: args.Caption, format: args.Format, silent: args.Silent, replyTo: args.ReplyTo, scheduleAt: args.ScheduleAt})
}

// nolint:lll
type SendVoiceArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	File    string `json:"file" jsonschema:"required,description=.ogg file with Opus audio inside the upload folder"`
	Caption string `json:"caption,omitempty" jsonschema:"description=Caption (up to 1024 characters)"`
	ReplyTo int    `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
}

func (c *Client) SendVoice(args SendVoiceArguments) (*mcp.ToolResponse, error) {
	return c.sendMedia(args.Chat, args.File, kindVoice, mediaPost{caption: args.Caption, replyTo: args.ReplyTo})
}

// nolint:lll
type SendGIFArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	File    string `json:"file" jsonschema:"required,description=.gif or silent .mp4 file inside the upload folder"`
	Caption string `json:"caption,omitempty" jsonschema:"description=Caption (up to 1024 characters)"`
	ReplyTo int    `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
}

func (c *Client) SendGIF(args SendGIFArguments) (*mcp.ToolResponse, error) {
	return c.sendMedia(args.Chat, args.File, kindGIF, mediaPost{caption: args.Caption, replyTo: args.ReplyTo})
}

// ---- tg_send_sticker ----

// nolint:lll
type SendStickerArguments struct {
	Chat       string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	StickerSet string `json:"sticker_set,omitempty" jsonschema:"description=Short name of an installed sticker set (from tg_get_sticker_sets)"`
	Emoji      string `json:"emoji,omitempty" jsonschema:"description=With sticker_set: pick the first sticker for this emoji"`
	Index      int    `json:"index,omitempty" jsonschema:"description=With sticker_set: position of the sticker\\, starting at 0 (used when emoji is empty)"`
	File       string `json:"file,omitempty" jsonschema:"description=Instead of a set: a .webp file inside the upload folder"`
	ReplyTo    int    `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
}

// pickSticker chooses a sticker of a set by emoji or by index.
func pickSticker(set *tg.MessagesStickerSet, emoji string, index int) (*tg.Document, error) {
	if emoji = strings.TrimSpace(emoji); emoji != "" {
		for _, pack := range set.Packs {
			if strings.TrimRight(pack.Emoticon, "️") != strings.TrimRight(emoji, "️") || len(pack.Documents) == 0 {
				continue
			}
			for _, d := range set.Documents {
				if doc, ok := d.(*tg.Document); ok && doc.ID == pack.Documents[0] {
					return doc, nil
				}
			}
		}
		return nil, fmt.Errorf("no sticker for %s in this set", emoji)
	}
	if index < 0 || index >= len(set.Documents) {
		return nil, fmt.Errorf("index must be 0 to %d", len(set.Documents)-1)
	}
	doc, ok := set.Documents[index].(*tg.Document)
	if !ok {
		return nil, errors.New("this sticker is not available")
	}
	return doc, nil
}

func (c *Client) SendSticker(args SendStickerArguments) (*mcp.ToolResponse, error) {
	if (args.File == "") == (args.StickerSet == "") {
		return nil, errors.New("give either sticker_set or file")
	}
	if args.File != "" {
		return c.sendMedia(args.Chat, args.File, kindSticker, mediaPost{replyTo: args.ReplyTo})
	}

	rsp := MediaSentResponse{Chat: args.Chat, Files: 1}
	key := textHash(fmt.Sprintf("sticker:%s:%s:%d", args.StickerSet, args.Emoji, args.Index))
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			raw, err := api.MessagesGetStickerSet(ctx, &tg.MessagesGetStickerSetRequest{
				Stickerset: &tg.InputStickerSetShortName{ShortName: packShortName(args.StickerSet)}})
			if err != nil {
				return 0, fmt.Errorf("sticker set: %w", err)
			}
			set, ok := raw.(*tg.MessagesStickerSet)
			if !ok {
				return 0, errors.New("sticker set not available")
			}
			doc, err := pickSticker(set, args.Emoji, args.Index)
			if err != nil {
				return 0, err
			}
			rid, err := randomID()
			if err != nil {
				return 0, err
			}
			req := &tg.MessagesSendMediaRequest{Peer: peer, RandomID: rid,
				Media: &tg.InputMediaDocument{ID: &tg.InputDocument{ID: doc.ID, AccessHash: doc.AccessHash, FileReference: doc.FileReference}}}
			if args.ReplyTo > 0 {
				req.SetReplyTo(&tg.InputReplyToMessage{ReplyToMsgID: args.ReplyTo})
			}
			updates, err := api.MessagesSendMedia(ctx, req)
			if err != nil {
				return 0, fmt.Errorf("send: %w", err)
			}
			rsp.Sent = true
			rsp.MessageID = sentMessageID(updates, rid)
			return rsp.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send sticker: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_send_album ----

// nolint:lll
type SendAlbumArguments struct {
	Chat       string   `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Files      []string `json:"files" jsonschema:"required,description=2 to 10 file names inside the upload folder: photos and videos together\\, or only documents"`
	Caption    string   `json:"caption,omitempty" jsonschema:"description=Caption under the album (up to 1024 characters)"`
	Silent     bool     `json:"silent,omitempty" jsonschema:"description=Send without notification sound"`
	Format     string   `json:"format,omitempty" jsonschema:"enum=plain,enum=html,description=Caption format: plain (default) or html (<b>\\, <i>\\, <u>\\, <s>\\, <a href>\\, <code>\\, <pre>\\, <blockquote>\\, <tg-spoiler>)"`
	ScheduleAt string   `json:"schedule_at,omitempty" jsonschema:"description=Schedule with Telegram instead of sending now: RFC3339 or 'YYYY-MM-DD HH:MM' in local time"`
}

// uploadedToInput converts media returned by messages.uploadMedia into
// media that can be sent in an album.
func uploadedToInput(m tg.MessageMediaClass) (tg.InputMediaClass, error) {
	switch v := m.(type) {
	case *tg.MessageMediaPhoto:
		if p, ok := v.Photo.(*tg.Photo); ok {
			return &tg.InputMediaPhoto{ID: &tg.InputPhoto{ID: p.ID, AccessHash: p.AccessHash, FileReference: p.FileReference}}, nil
		}
	case *tg.MessageMediaDocument:
		if d, ok := v.Document.(*tg.Document); ok {
			return &tg.InputMediaDocument{ID: &tg.InputDocument{ID: d.ID, AccessHash: d.AccessHash, FileReference: d.FileReference}}, nil
		}
	}
	return nil, fmt.Errorf("unexpected uploaded media %T", m)
}

func (c *Client) SendAlbum(args SendAlbumArguments) (*mcp.ToolResponse, error) {
	if len(args.Files) < 2 || len(args.Files) > maxAlbumFiles {
		return nil, fmt.Errorf("files: give 2 to %d", maxAlbumFiles)
	}
	caption, entities, err := c.formatText(args.Caption, args.Format)
	if err != nil {
		return nil, err
	}
	if err := checkLength("caption", caption, maxCaptionLength); err != nil {
		return nil, err
	}
	schedule, err := parseSchedule(args.ScheduleAt, time.Now())
	if err != nil {
		return nil, err
	}
	files := make([]uploadFile, len(args.Files))
	paths := make([]string, len(args.Files))
	rsp := MediaSentResponse{Chat: args.Chat, Files: len(files)}
	for i, name := range args.Files {
		uf, err := c.uploadPath(name)
		if err != nil {
			return nil, err
		}
		files[i], paths[i] = uf, uf.path
		rsp.Bytes += uf.size
	}
	if rsp.Bytes > c.uploadMax {
		return nil, fmt.Errorf("the album is %s; the upload limit is %s", humanSize(rsp.Bytes), humanSize(c.uploadMax))
	}
	key, err := fileKey(paths...)
	if err != nil {
		return nil, err
	}

	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, key, !schedule.IsZero(), func(peer tg.InputPeerClass) (int, error) {
			start := time.Now()
			up := newUploader(api)
			items := make([]tg.InputSingleMedia, len(files))
			rids := make([]int64, len(files))
			for i, uf := range files {
				f, err := up.FromPath(ctx, uf.path)
				if err != nil {
					return 0, fmt.Errorf("upload %s: %w", uf.name, err)
				}
				media, err := buildMedia(f, uf.name, kindAuto)
				if err != nil {
					return 0, err
				}
				uploaded, err := api.MessagesUploadMedia(ctx, &tg.MessagesUploadMediaRequest{Peer: peer, Media: media})
				if err != nil {
					return 0, fmt.Errorf("upload %s: %w", uf.name, err)
				}
				in, err := uploadedToInput(uploaded)
				if err != nil {
					return 0, err
				}
				if rids[i], err = randomID(); err != nil {
					return 0, err
				}
				items[i] = tg.InputSingleMedia{Media: in, RandomID: rids[i]}
			}
			items[0].Message = caption
			if len(entities) > 0 {
				items[0].SetEntities(entities)
			}

			req := &tg.MessagesSendMultiMediaRequest{Peer: peer, MultiMedia: items, Silent: args.Silent}
			if !schedule.IsZero() {
				req.SetScheduleDate(int(schedule.Unix()))
			}
			updates, err := api.MessagesSendMultiMedia(ctx, req)
			if err != nil {
				return 0, fmt.Errorf("send album: %w", err)
			}
			rsp.Sent = true
			rsp.Seconds = time.Since(start).Round(10 * time.Millisecond).Seconds()
			rsp.MessageIDs = sentMessageIDs(updates, rids)
			if !schedule.IsZero() {
				rsp.ScheduledAt = schedule.Format(time.DateTime)
			}
			return rsp.MessageIDs[0], nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send album: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_edit_message_media ----

// nolint:lll
type EditMediaArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Id of your own message with a photo or file"`
	File      string `json:"file" jsonschema:"required,description=New file inside the upload folder"`
	Caption   string `json:"caption,omitempty" jsonschema:"description=New caption (empty keeps the old one)"`
}

func (c *Client) EditMessageMedia(args EditMediaArguments) (*mcp.ToolResponse, error) {
	if err := checkCaption(args.Caption); err != nil {
		return nil, err
	}
	uf, err := c.uploadPath(args.File)
	if err != nil {
		return nil, err
	}
	key, err := fileKey(uf.path)
	if err != nil {
		return nil, err
	}

	rsp := MediaSentResponse{Chat: args.Chat, MessageID: args.MessageID, Files: 1, Bytes: uf.size}
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			m, err := ownMessage(ctx, api, peer, args.MessageID)
			if err != nil {
				return 0, err
			}
			if m.Media == nil {
				return 0, errors.New("this message has no media; use tg_edit_message for text")
			}
			start := time.Now()
			f, err := newUploader(api).FromPath(ctx, uf.path)
			if err != nil {
				return 0, fmt.Errorf("upload: %w", err)
			}
			media, err := buildMedia(f, uf.name, kindAuto)
			if err != nil {
				return 0, err
			}
			req := &tg.MessagesEditMessageRequest{Peer: peer, ID: args.MessageID}
			req.SetMedia(media)
			if args.Caption != "" {
				req.SetMessage(args.Caption)
			}
			if _, err := api.MessagesEditMessage(ctx, req); err != nil {
				return 0, fmt.Errorf("edit: %w", err)
			}
			rsp.Sent = true
			rsp.Seconds = time.Since(start).Round(10 * time.Millisecond).Seconds()
			return args.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to edit media: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_list_upload_files ----

type UploadFileEntry struct {
	File string `json:"file"`
	Size string `json:"size"`
	Type string `json:"type"`
}

type UploadFilesResponse struct {
	Folder    string            `json:"folder"`
	MaxSize   string            `json:"max_size"`
	Files     []UploadFileEntry `json:"files"`
	Truncated bool              `json:"truncated,omitempty"`
}

// ListUploadFiles lists the files that may be sent. Local only.
func (c *Client) ListUploadFiles(EmptyArguments) (*mcp.ToolResponse, error) {
	root, err := c.uploadRoot()
	if err != nil {
		return nil, err
	}
	rsp := UploadFilesResponse{Folder: root, MaxSize: humanSize(c.uploadMax), Files: []UploadFileEntry{}}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || !d.Type().IsRegular() {
			return nil
		}
		if len(rsp.Files) >= maxUploadListing {
			rsp.Truncated = true
			return filepath.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rsp.Files = append(rsp.Files, UploadFileEntry{File: rel, Size: humanSize(info.Size()), Type: mimeOf(d.Name())})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(rsp.Files, func(i, j int) bool { return rsp.Files[i].File < rsp.Files[j].File })
	return jsonResponse(rsp)
}
