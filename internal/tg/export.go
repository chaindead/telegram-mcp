package tg

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

const (
	defaultExportMax = 5000
	maxExportMax     = 50000
	exportPageSize   = 100
	exportTimeout    = 15 * time.Minute
)

// nolint:lll
type ExportArguments struct {
	Chat        string `json:"chat" jsonschema:"required,description=Dialog name from tg_dialogs (username\\, usr[id:hash]\\, cht[id]\\, chn[id:hash]) or \"me\""`
	Since       string `json:"since,omitempty" jsonschema:"description=Start of the period: YYYY-MM-DD\\, 'YYYY-MM-DD HH:MM'\\, RFC3339 or 30m/24h/7d/2w back from now. Default 24h"`
	Until       string `json:"until,omitempty" jsonschema:"description=End of the period (same formats; a bare date includes that whole day). Default now"`
	Format      string `json:"format,omitempty" jsonschema:"enum=md,enum=jsonl,enum=csv,description=File format (default md)"`
	File        string `json:"file,omitempty" jsonschema:"description=File name inside the export folder (default is built from chat and period)"`
	MaxMessages int    `json:"max_messages,omitempty" jsonschema:"description=Stop after this many messages (default 5000\\, max 50000)"`
}

type ExportResponse struct {
	File     string `json:"file"`
	Messages int    `json:"messages"`
	First    string `json:"first,omitempty"`
	Last     string `json:"last,omitempty"`
	Partial  bool   `json:"partial,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// SetExportDir sets the folder export files are written to.
func (c *Client) SetExportDir(dir string) { c.exportDir = dir }

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func exportFileName(chat string, from, to time.Time, format string) string {
	base := strings.Trim(unsafeFileChars.ReplaceAllString(chat, "_"), "_")
	if base == "" {
		base = "chat"
	}
	return fmt.Sprintf("%s_%s_%s.%s", base, from.Format("20060102-1504"), to.Format("20060102-1504"), format)
}

// exportPath keeps the file inside the export folder.
func exportPath(dir, name string) (string, error) {
	if dir == "" {
		return "", errors.New("export folder is not configured")
	}
	clean := filepath.Base(filepath.Clean(name))
	if clean != name || clean == "." || clean == ".." || strings.HasPrefix(clean, ".") {
		return "", fmt.Errorf("file must be a plain file name, got %q", name)
	}
	return filepath.Join(dir, clean), nil
}

// Export writes the messages of one chat for a period to a file.
func (c *Client) Export(args ExportArguments) (*mcp.ToolResponse, error) {
	format := strings.ToLower(strings.TrimSpace(args.Format))
	if format == "" {
		format = "md"
	}
	if format != "md" && format != "jsonl" && format != "csv" {
		return nil, fmt.Errorf("unknown format %q (md, jsonl or csv)", args.Format)
	}

	now := time.Now()
	since := args.Since
	if since == "" {
		since = "24h"
	}
	from, to, err := parseRange(since, args.Until, now)
	if err != nil {
		return nil, err
	}
	if to.IsZero() {
		to = now
	}

	max := args.MaxMessages
	if max <= 0 {
		max = defaultExportMax
	}
	if max > maxExportMax {
		max = maxExportMax
	}

	name := args.File
	if name == "" {
		name = exportFileName(args.Chat, from, to, format)
	}
	path, err := exportPath(c.exportDir, name)
	if err != nil {
		return nil, err
	}

	var (
		collected []Message
		rsp       ExportResponse
	)
	err = c.doTimeout(exportTimeout, func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}

		// History comes newest first: start just after the end of the period
		// and page back until the start of the period.
		offsetDate := int(to.Unix()) + 1
		offsetID := 0
		for len(collected) < max {
			raw, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
				Peer:       peer,
				OffsetID:   offsetID,
				OffsetDate: offsetDate,
				Limit:      exportPageSize,
			})
			if err != nil {
				if len(collected) > 0 && (tgerr.Is(err, tgerr.ErrFloodWait) || errors.Is(err, context.DeadlineExceeded)) {
					rsp.Partial, rsp.Reason = true, err.Error()
					return nil
				}
				return fmt.Errorf("get history: %w", err)
			}

			msgs, users, chats, _, err := messagesOf(raw)
			if err != nil {
				return err
			}
			c.peers.Add(users, chats)
			e := newEntities(users, chats)

			done := len(msgs) == 0
			for _, mc := range msgs {
				offsetID, offsetDate = mc.GetID(), 0
				m, ok := mc.(*tg.Message)
				if !ok {
					continue
				}
				if m.Date < int(from.Unix()) {
					done = true
					break
				}
				if m.Date > int(to.Unix()) {
					continue
				}
				collected = append(collected, e.convert(m, false))
				if len(collected) >= max {
					rsp.Partial, rsp.Reason = true, fmt.Sprintf("stopped at max_messages=%d", max)
					break
				}
			}
			if done || len(msgs) < exportPageSize {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to export: %w", err)
	}

	// Oldest first in the file.
	for i, j := 0, len(collected)-1; i < j; i, j = i+1, j-1 {
		collected[i], collected[j] = collected[j], collected[i]
	}

	if err := writeExport(path, format, args.Chat, from, to, collected); err != nil {
		return nil, err
	}

	rsp.File = path
	rsp.Messages = len(collected)
	if len(collected) > 0 {
		rsp.First, rsp.Last = collected[0].Date, collected[len(collected)-1].Date
	}
	return jsonResponse(rsp)
}

func writeExport(path, format, chat string, from, to time.Time, msgs []Message) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create export folder: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("create export file: %w", err)
	}
	defer f.Close()

	switch format {
	case "jsonl":
		enc := json.NewEncoder(f)
		enc.SetEscapeHTML(false)
		for _, m := range msgs {
			if err := enc.Encode(m); err != nil {
				return err
			}
		}
	case "csv":
		w := csv.NewWriter(f)
		_ = w.Write([]string{"id", "date", "from", "from_title", "text", "reply_to", "forwarded_from", "media", "views", "forwards", "edited", "out"})
		for _, m := range msgs {
			_ = w.Write([]string{
				strconv.Itoa(m.ID), m.Date, m.From, m.FromTitle, m.Text, itoaOrEmpty(m.ReplyTo),
				m.Forwarded, m.Media, itoaOrEmpty(m.Views), itoaOrEmpty(m.Forwards), m.Edited, strconv.FormatBool(m.Out),
			})
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return err
		}
	default:
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n%s — %s · %d messages\n\n", chat, from.Format("2006-01-02 15:04"), to.Format("2006-01-02 15:04"), len(msgs))
		day := ""
		for _, m := range msgs {
			if d := m.Date[:10]; d != day {
				day = d
				fmt.Fprintf(&b, "## %s\n\n", day)
			}
			who := m.FromTitle
			if who == "" {
				who = m.From
			}
			fmt.Fprintf(&b, "**%s** · %s · #%d", who, m.Date[11:16], m.ID)
			if m.ReplyTo > 0 {
				fmt.Fprintf(&b, " · reply to #%d", m.ReplyTo)
			}
			if m.Forwarded != "" {
				fmt.Fprintf(&b, " · forwarded from %s", m.Forwarded)
			}
			if m.Views > 0 {
				fmt.Fprintf(&b, " · %d views", m.Views)
			}
			b.WriteString("\n")
			if m.Media != "" {
				fmt.Fprintf(&b, "[%s]\n", m.Media)
			}
			if m.Text != "" {
				b.WriteString(m.Text)
				b.WriteString("\n")
			}
			b.WriteString("\n")
		}
		if _, err := f.WriteString(b.String()); err != nil {
			return err
		}
	}

	return f.Close()
}

func itoaOrEmpty(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}
