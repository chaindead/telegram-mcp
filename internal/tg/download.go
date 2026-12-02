package tg

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/pkg/errors"
)

type DownloadArguments struct {
	Name string `json:"name" jsonschema:"required,description=Name of the dialog"`
	IDs  []int  `json:"ids" jsonschema:"required,description=Message IDs to download media from"`
}

type DownloadResult struct {
	ID      int    `json:"id"`
	Path    string `json:"path,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Error   string `json:"error,omitempty"`
	Skipped string `json:"skipped,omitempty"`
}

type DownloadResponse struct {
	Dir     string           `json:"dir"`
	Results []DownloadResult `json:"results"`
}

// GetMedia downloads photos and documents of the given messages into the download directory.
// It only reads from Telegram: no read receipts, no sends.
func (c *Client) GetMedia(args DownloadArguments) (*mcp.ToolResponse, error) {
	if len(args.IDs) == 0 {
		return nil, errors.New("ids is empty")
	}

	root, err := filepath.Abs(c.downloadDir)
	if err != nil {
		return nil, errors.Wrap(err, "resolve download dir")
	}
	dir := filepath.Join(root, sanitizeDirName(args.Name))
	if !isInside(root, dir) || dir == root {
		return nil, fmt.Errorf("invalid dialog dir for %q", args.Name)
	}

	rsp := DownloadResponse{Dir: dir}
	client := c.T()
	if err := client.Run(context.Background(), func(ctx context.Context) error {
		api := client.API()

		inputPeer, err := getInputPeerFromName(ctx, api, args.Name)
		if err != nil {
			return fmt.Errorf("get inputPeer from name: %w", err)
		}

		var selfID int64
		if _, ok := inputPeer.(*tg.InputPeerSelf); ok {
			self, err := client.Self(ctx)
			if err != nil {
				return fmt.Errorf("get self: %w", err)
			}
			selfID = self.ID
		}

		ids := make([]tg.InputMessageClass, 0, len(args.IDs))
		for _, id := range args.IDs {
			ids = append(ids, &tg.InputMessageID{ID: id})
		}

		var raw tg.MessagesMessagesClass
		if ch, ok := inputPeer.(*tg.InputPeerChannel); ok {
			raw, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
				Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
				ID:      ids,
			})
		} else {
			raw, err = api.MessagesGetMessages(ctx, ids)
		}
		if err != nil {
			return fmt.Errorf("get messages: %w", err)
		}

		h, err := newHistory(raw)
		if err != nil {
			return fmt.Errorf("process messages: %w", err)
		}

		byID := make(map[int]*tg.Message)
		for _, msg := range h.Messages {
			if m, ok := msg.(*tg.Message); ok && peerMatches(inputPeer, selfID, m.PeerID) {
				byID[m.ID] = m
			}
		}

		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create download dir: %w", err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("chmod download dir: %w", err)
		}

		dl := downloader.NewDownloader()
		for _, id := range args.IDs {
			res := DownloadResult{ID: id}
			m, ok := byID[id]
			if !ok {
				res.Error = "message not found in this dialog"
				rsp.Results = append(rsp.Results, res)
				continue
			}

			loc, fileName, skip := mediaLocation(m)
			if skip != "" {
				res.Skipped = skip
				rsp.Results = append(rsp.Results, res)
				continue
			}

			path := filepath.Join(dir, fileName)
			if !isInside(dir, path) {
				res.Error = "refusing to write outside download dir"
				rsp.Results = append(rsp.Results, res)
				continue
			}

			size, err := downloadTo(ctx, dl, api, loc, path)
			if err != nil {
				res.Error = err.Error()
			} else {
				res.Path = path
				res.Size = size
			}
			rsp.Results = append(rsp.Results, res)
		}

		return nil
	}); err != nil {
		return nil, errors.Wrap(err, "failed to download media")
	}

	jsonData, err := json.Marshal(rsp)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal response")
	}

	return mcp.NewToolResponse(mcp.NewTextContent(string(jsonData))), nil
}

func downloadTo(ctx context.Context, dl *downloader.Downloader, api *tg.Client, loc tg.InputFileLocationClass, path string) (int64, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, fmt.Errorf("create file: %w", err)
	}

	_, err = dl.Download(api, loc).Stream(ctx, f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return 0, fmt.Errorf("download: %w", err)
	}

	if err := os.Chmod(path, 0o600); err != nil {
		return 0, fmt.Errorf("chmod file: %w", err)
	}

	st, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("stat file: %w", err)
	}

	return st.Size(), nil
}

// mediaLocation returns the file location and target file name of a message's media,
// or a non-empty skip reason when the media cannot be downloaded.
func mediaLocation(m *tg.Message) (tg.InputFileLocationClass, string, string) {
	switch media := m.Media.(type) {
	case nil, *tg.MessageMediaEmpty:
		return nil, "", "no media"
	case *tg.MessageMediaPhoto:
		photo, ok := media.Photo.(*tg.Photo)
		if !ok {
			return nil, "", "photo is empty or expired"
		}
		best, ok := largestPhotoSize(photo.Sizes)
		if !ok {
			return nil, "", "photo has no downloadable size"
		}
		return &tg.InputPhotoFileLocation{
			ID:            photo.ID,
			AccessHash:    photo.AccessHash,
			FileReference: photo.FileReference,
			ThumbSize:     best,
		}, fmt.Sprintf("%d.jpg", m.ID), ""
	case *tg.MessageMediaDocument:
		doc, ok := media.Document.(*tg.Document)
		if !ok {
			return nil, "", "document is empty or expired"
		}
		return &tg.InputDocumentFileLocation{
			ID:            doc.ID,
			AccessHash:    doc.AccessHash,
			FileReference: doc.FileReference,
		}, documentFileName(m.ID, documentName(doc), doc.MimeType), ""
	default:
		return nil, "", fmt.Sprintf("unsupported media type: %s", describeMedia(media))
	}
}

// largestPhotoSize returns the type letter of the biggest downloadable photo size.
// Inline sizes (stripped, cached, path) are not downloadable files and are ignored.
func largestPhotoSize(sizes []tg.PhotoSizeClass) (string, bool) {
	var (
		bestType           string
		bestArea, bestSize int
		found              bool
	)

	for _, s := range sizes {
		var (
			typ        string
			area, size int
		)
		switch v := s.(type) {
		case *tg.PhotoSize:
			typ, area, size = v.Type, v.W*v.H, v.Size
		case *tg.PhotoSizeProgressive:
			typ, area = v.Type, v.W*v.H
			for _, n := range v.Sizes {
				if n > size {
					size = n
				}
			}
		default:
			continue
		}

		if !found || area > bestArea || (area == bestArea && size > bestSize) {
			bestType, bestArea, bestSize, found = typ, area, size, true
		}
	}

	return bestType, found
}

func documentName(doc *tg.Document) string {
	for _, attr := range doc.Attributes {
		if a, ok := attr.(*tg.DocumentAttributeFilename); ok {
			return a.FileName
		}
	}

	return ""
}

// documentFileName builds a safe local file name: "<msgid>_<name>", or "<msgid>.<ext>" when
// the original name is missing or unusable.
func documentFileName(msgID int, name, mimeType string) string {
	if clean := sanitizeFileName(name); clean != "" {
		return fmt.Sprintf("%d_%s", msgID, clean)
	}

	return fmt.Sprintf("%d.%s", msgID, extByMime(mimeType))
}

// sanitizeFileName keeps only the base name: no path separators, no leading dots,
// no control or reserved characters. Returns "" when nothing usable remains.
func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}

	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)

	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	name = strings.TrimSpace(name)

	const maxLen = 200
	if len(name) > maxLen {
		ext := filepath.Ext(name)
		if len(ext) > 16 {
			ext = ""
		}
		name = strings.ToValidUTF8(name[:maxLen-len(ext)], "") + ext
	}

	return name
}

// sanitizeDirName turns a dialog name like "chn[123:456]" into a single safe path segment.
func sanitizeDirName(name string) string {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, name)
	clean = strings.Trim(clean, "_")
	if clean == "" {
		return "dialog"
	}

	return clean
}

var mimeExt = map[string]string{
	"image/jpeg":       "jpg",
	"image/png":        "png",
	"image/gif":        "gif",
	"image/webp":       "webp",
	"image/heic":       "heic",
	"video/mp4":        "mp4",
	"video/quicktime":  "mov",
	"video/webm":       "webm",
	"audio/ogg":        "ogg",
	"audio/mpeg":       "mp3",
	"audio/mp4":        "m4a",
	"application/pdf":  "pdf",
	"application/zip":  "zip",
	"application/json": "json",
	"text/plain":       "txt",
}

func extByMime(mimeType string) string {
	if ext, ok := mimeExt[strings.ToLower(strings.TrimSpace(mimeType))]; ok {
		return ext
	}

	return "bin"
}

// describeMedia returns a short label for message media, or "" when there is none.
func describeMedia(media tg.MessageMediaClass) string {
	switch v := media.(type) {
	case nil, *tg.MessageMediaEmpty:
		return ""
	case *tg.MessageMediaPhoto:
		return "photo"
	case *tg.MessageMediaDocument:
		doc, ok := v.Document.(*tg.Document)
		if !ok {
			return "document"
		}
		return strings.TrimSpace(fmt.Sprintf("document:%s %s", doc.MimeType, documentName(doc)))
	default:
		return strings.ToLower(strings.TrimPrefix(media.TypeName(), "messageMedia"))
	}
}

// peerMatches reports whether a fetched message belongs to the requested dialog.
// messages.getMessages ignores the peer, so this guards against IDs from other chats.
func peerMatches(input tg.InputPeerClass, selfID int64, peer tg.PeerClass) bool {
	switch in := input.(type) {
	case *tg.InputPeerChannel:
		p, ok := peer.(*tg.PeerChannel)
		return ok && p.ChannelID == in.ChannelID
	case *tg.InputPeerChat:
		p, ok := peer.(*tg.PeerChat)
		return ok && p.ChatID == in.ChatID
	case *tg.InputPeerUser:
		p, ok := peer.(*tg.PeerUser)
		return ok && p.UserID == in.UserID
	case *tg.InputPeerSelf:
		p, ok := peer.(*tg.PeerUser)
		return ok && p.UserID == selfID
	default:
		return false
	}
}

func isInside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}

	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
