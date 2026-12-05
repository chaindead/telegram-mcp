package bots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// botFor picks the bot under a timeout (getMe may run once per token).
func (c *Module) botFor(name string) (bot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*botAPITimeout)
	defer cancel()
	return c.pickBot(ctx, name)
}

// botChat is a chat as the Bot API names it.
type botChat struct {
	param string // chat_id: "@username" or a number
	kind  string // kernel peer kind, once known
	id    int64  // kernel peer id, once known
}

var usernameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{3,31}$`)

// parseBotChat accepts the names other tools use: @username, t.me links,
// marked ids (-100…, -…, user id) and chn[…]/cht[…]/usr[…].
func parseBotChat(chat string) (botChat, error) {
	s := strings.TrimSpace(chat)
	if s == "" {
		return botChat{}, errors.New("chat is empty")
	}
	if ref, ok := kernel.ParseLink(s); ok {
		if ref.Username == "" {
			if id, ok := linkChannelID(s); ok {
				return markedChat(kernel.PeerKindChannel, id)
			}
			return botChat{}, fmt.Errorf("%q is an invite link: a bot needs the chat's @username or id (-100…)", chat)
		}
		s = "@" + ref.Username
	}

	var id, hash int64
	switch {
	case strings.HasPrefix(s, "chn[") && scan(s, "chn[%d:%d]", &id, &hash):
		return markedChat(kernel.PeerKindChannel, id)
	case strings.HasPrefix(s, "cht[") && scan(s, "cht[%d]", &id):
		return markedChat(kernel.PeerKindChat, id)
	case strings.HasPrefix(s, "usr[") && scan(s, "usr[%d:%d]", &id, &hash):
		return markedChat(kernel.PeerKindUser, id)
	}

	if _, _, ok := kernel.ParseNumericID(s); ok {
		return numericChat(s)
	}
	name := strings.TrimPrefix(s, "@")
	if !usernameRe.MatchString(name) {
		return botChat{}, fmt.Errorf("chat %q: use the chat's @username, t.me link or id (-100… for channels and supergroups)", chat)
	}
	return botChat{param: "@" + name}, nil
}

func scan(s, format string, args ...any) bool {
	n, err := fmt.Sscanf(s, format, args...)
	return err == nil && n == len(args)
}

// linkChannelID reads the id of a t.me/c/<id> link.
func linkChannelID(s string) (int64, bool) {
	i := strings.Index(s, "t.me/c/")
	if i < 0 {
		return 0, false
	}
	part := strings.SplitN(s[i+len("t.me/c/"):], "/", 2)[0]
	id, err := strconv.ParseInt(part, 10, 64)
	return id, err == nil && id > 0
}

// markedChat is a chat by kind and id, in the Bot API's id form
// (-1000000000000 - id for channels).
func markedChat(kind string, id int64) (botChat, error) {
	if id <= 0 {
		return botChat{}, fmt.Errorf("bad chat id %d", id)
	}
	return botChat{param: strconv.FormatInt(kernel.MarkedID(kind, id), 10), kind: kind, id: id}, nil
}

func numericChat(s string) (botChat, error) {
	kind, id, ok := kernel.ParseNumericID(s)
	if !ok {
		return botChat{}, fmt.Errorf("bad chat id %q", s)
	}
	return botChat{param: s, kind: kind, id: id}, nil
}

// resolveChat parses a chat and, for an @username, asks the Bot API for its
// id once, so the access lists and limits see the same chat every time.
func (c *Module) resolveChat(b bot, chat string) (botChat, error) {
	bc, err := parseBotChat(chat)
	if err != nil || bc.kind != "" {
		return bc, err
	}
	key := strings.ToLower(bc.param)
	c.mu.Lock()
	id, ok := c.chatIDs[key]
	c.mu.Unlock()
	if !ok {
		raw, err := c.callTimeout(b, "getChat", map[string]any{"chat_id": bc.param})
		if err != nil {
			return botChat{}, err
		}
		var info struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(raw, &info); err != nil || info.ID == 0 {
			return botChat{}, fmt.Errorf("getChat %s: no chat id in the answer", bc.param)
		}
		id = info.ID
		c.mu.Lock()
		c.chatIDs[key] = id
		c.mu.Unlock()
	}
	bc.kind, bc.id, _ = kernel.ParseNumericID(strconv.FormatInt(id, 10))
	return bc, nil
}

// botText returns the text and the Bot API parse_mode for a format.
func botText(text, format string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "plain":
		return text, "", nil
	case "markdown", "md":
		return kernel.MarkdownToHTML(text), "HTML", nil
	case "html":
		return text, "HTML", nil
	case "markdownv2":
		return text, "MarkdownV2", nil
	}
	return "", "", fmt.Errorf("format %q: use plain, markdown, html or markdownv2", format)
}

// BotButton is one inline keyboard button.
//
// nolint:lll
type BotButton struct {
	Text         string `json:"text" jsonschema:"required,description=Button label"`
	URL          string `json:"url,omitempty" jsonschema:"description=Open this link (https://\\, http:// or tg://)"`
	CallbackData string `json:"callback_data,omitempty" jsonschema:"description=Data sent to the bot when pressed (1-64 bytes). Only useful if your bot's own backend answers it: this server does not\\, so the button just spins"`
	CopyText     string `json:"copy_text,omitempty" jsonschema:"description=Copy this text to the clipboard when pressed (1-256 characters)"`
	WebApp       string `json:"web_app,omitempty" jsonschema:"description=Open this https:// URL as a Mini App (private chats only)"`
}

const (
	maxButtons      = 100
	maxButtonsInRow = 8
)

// inlineKeyboard turns rows of buttons into reply_markup. remove gives an
// empty keyboard (removes the buttons on edit).
func inlineKeyboard(rows [][]BotButton, remove bool) (map[string]any, error) {
	if remove {
		if len(rows) > 0 {
			return nil, errors.New("give buttons or remove_buttons, not both")
		}
		return map[string]any{"inline_keyboard": [][]any{}}, nil
	}
	if len(rows) == 0 {
		return nil, nil
	}
	total := 0
	out := make([][]map[string]any, 0, len(rows))
	for i, row := range rows {
		if len(row) == 0 {
			return nil, fmt.Errorf("button row %d is empty", i+1)
		}
		if len(row) > maxButtonsInRow {
			return nil, fmt.Errorf("button row %d has %d buttons; at most %d fit in a row", i+1, len(row), maxButtonsInRow)
		}
		var r []map[string]any
		for _, btn := range row {
			total++
			b, err := btn.markup()
			if err != nil {
				return nil, fmt.Errorf("button %q: %w", btn.Text, err)
			}
			r = append(r, b)
		}
		out = append(out, r)
	}
	if total > maxButtons {
		return nil, fmt.Errorf("%d buttons; Telegram allows %d", total, maxButtons)
	}
	return map[string]any{"inline_keyboard": out}, nil
}

func (b BotButton) markup() (map[string]any, error) {
	text := strings.TrimSpace(b.Text)
	if text == "" {
		return nil, errors.New("text is empty")
	}
	m := map[string]any{"text": text}
	actions := 0
	if b.URL != "" {
		actions++
		u, err := url.Parse(b.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "tg") {
			return nil, errors.New("url must start with https://, http:// or tg://")
		}
		m["url"] = b.URL
	}
	if b.CallbackData != "" {
		actions++
		if len(b.CallbackData) > 64 {
			return nil, errors.New("callback_data is longer than 64 bytes")
		}
		m["callback_data"] = b.CallbackData
	}
	if b.CopyText != "" {
		actions++
		if len([]rune(b.CopyText)) > 256 {
			return nil, errors.New("copy_text is longer than 256 characters")
		}
		m["copy_text"] = map[string]string{"text": b.CopyText}
	}
	if b.WebApp != "" {
		actions++
		if !strings.HasPrefix(b.WebApp, "https://") {
			return nil, errors.New("web_app must be an https:// URL")
		}
		m["web_app"] = map[string]string{"url": b.WebApp}
	}
	if actions != 1 {
		return nil, errors.New("give exactly one of url, callback_data, copy_text or web_app")
	}
	return m, nil
}

// botMessage is the part of a Bot API Message the tools report.
type botMessage struct {
	MessageID int `json:"message_id"`
	Chat      struct {
		ID       int64  `json:"id"`
		Type     string `json:"type"`
		Title    string `json:"title"`
		Username string `json:"username"`
	} `json:"chat"`
}

// BotPostResponse is the answer of the tools that post or change messages.
type BotPostResponse struct {
	Done       bool   `json:"done"`
	Bot        string `json:"bot"`
	Chat       string `json:"chat,omitempty"`
	ChatID     int64  `json:"chat_id,omitempty"`
	MessageIDs []int  `json:"message_ids,omitempty"`
	Link       string `json:"link,omitempty"`
	Note       string `json:"note,omitempty"`
}

func postResponse(b bot, msgs ...botMessage) BotPostResponse {
	rsp := BotPostResponse{Done: true, Bot: b.handle()}
	for _, m := range msgs {
		rsp.MessageIDs = append(rsp.MessageIDs, m.MessageID)
	}
	if len(msgs) == 0 {
		return rsp
	}
	m := msgs[0]
	rsp.ChatID = m.Chat.ID
	rsp.Chat = m.Chat.Title
	if rsp.Chat == "" && m.Chat.Username != "" {
		rsp.Chat = "@" + m.Chat.Username
	}
	rsp.Link = messageLink(m.Chat.ID, m.Chat.Username, m.MessageID)
	return rsp
}

// messageLink is the t.me link of a message in a channel or supergroup.
func messageLink(chatID int64, username string, msgID int) string {
	if msgID == 0 {
		return ""
	}
	if username != "" {
		return fmt.Sprintf("https://t.me/%s/%d", username, msgID)
	}
	if chatID < -kernel.MarkedChannelBase {
		return fmt.Sprintf("https://t.me/c/%d/%d", -chatID-kernel.MarkedChannelBase, msgID)
	}
	return ""
}
