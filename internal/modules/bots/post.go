package bots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	mcp "github.com/metoro-io/mcp-golang"
)

// nolint:lll
const (
	maxCaptionLen  = 1024
	maxPollOptions = 12
)

// guard runs a post or change others will see under the send policy.
func (c *Module) guard(chat botChat, contentKey string, fn func() (int, error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), kernel.CallTimeout)
	defer cancel()
	return c.Client.GuardedBotAction(ctx, chat.kind, chat.id, contentKey, fn)
}

// postOptions sets the options every post takes.
func postOptions(params map[string]any, silent, protect bool, topicID, replyTo int) {
	if silent {
		params["disable_notification"] = true
	}
	if protect {
		params["protect_content"] = true
	}
	if topicID > 0 {
		params["message_thread_id"] = topicID
	}
	if replyTo > 0 {
		params["reply_parameters"] = map[string]any{"message_id": replyTo, "allow_sending_without_reply": true}
	}
}

// ---- tg_bot_send_message ----

// nolint:lll
type BotSendMessageArguments struct {
	Bot           string        `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat          string        `json:"chat" jsonschema:"required,description=Chat: channel or group @username\\, t.me link or id (-100… for channels and supergroups)\\, or the id of a user who started the bot. The bot must be in the chat (in a channel: an admin who can post)"`
	Text          string        `json:"text" jsonschema:"required,description=Message text (up to 4096 characters after formatting)"`
	Format        string        `json:"format,omitempty" jsonschema:"enum=plain,enum=markdown,enum=html,enum=markdownv2,description=Text format: plain (default)\\, markdown (everyday Markdown: **bold** _italic_ ~~strike~~ ||spoiler|| [text](url) > quote and code in backticks; nothing to escape)\\, html (<b> <i> <u> <s> <a href> <code> <pre> <blockquote> <tg-spoiler>) or markdownv2 (Telegram's own syntax: every _*[]()~>#+-=|{}.! outside formatting must be escaped with a backslash)"`
	Buttons       [][]BotButton `json:"buttons,omitempty" jsonschema:"description=Inline keyboard under the message: a list of rows\\, each a list of buttons (up to 8 per row\\, 100 in all). Each button has text and exactly one of url\\, callback_data\\, copy_text or web_app"`
	NoLinkPreview bool          `json:"no_link_preview,omitempty" jsonschema:"description=Do not show a preview of the first link"`
	PreviewAbove  bool          `json:"preview_above_text,omitempty" jsonschema:"description=Show the link preview above the text"`
	Silent        bool          `json:"silent,omitempty" jsonschema:"description=Post without a notification sound"`
	Protect       bool          `json:"protect_content,omitempty" jsonschema:"description=Forbid forwarding and saving the message"`
	TopicID       int           `json:"topic_id,omitempty" jsonschema:"description=Forum topic to post in (supergroups with topics)"`
	ReplyTo       int           `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
}

// SendMessage posts a text message as the bot, with formatting and buttons.
func (c *Module) SendMessage(args BotSendMessageArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Text) == "" {
		return nil, errors.New("text is empty")
	}
	text, mode, err := botText(args.Text, args.Format)
	if err != nil {
		return nil, err
	}
	kb, err := inlineKeyboard(args.Buttons, false)
	if err != nil {
		return nil, err
	}
	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}

	params := map[string]any{"chat_id": chat.param, "text": text}
	if mode != "" {
		params["parse_mode"] = mode
	}
	if kb != nil {
		params["reply_markup"] = kb
	}
	switch {
	case args.NoLinkPreview:
		params["link_preview_options"] = map[string]any{"is_disabled": true}
	case args.PreviewAbove:
		params["link_preview_options"] = map[string]any{"show_above_text": true}
	}
	postOptions(params, args.Silent, args.Protect, args.TopicID, args.ReplyTo)

	var msg botMessage
	err = c.guard(chat, kernel.TextHash(args.Text), func() (int, error) {
		raw, err := c.callTimeout(b, "sendMessage", params)
		if err != nil {
			return 0, err
		}
		_ = json.Unmarshal(raw, &msg)
		return msg.MessageID, nil
	})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(postResponse(b, msg))
}

// ---- tg_bot_send_media ----

var mediaTypes = map[string]bool{"photo": true, "video": true, "animation": true, "audio": true, "document": true, "voice": true}

// mediaSource is one of: a file from the upload folder, a URL, a file_id.
type mediaSource struct {
	value string // URL or file_id
	file  *kernel.UploadFile
}

func (c *Module) mediaSource(file, url, fileID string) (mediaSource, error) {
	n := 0
	for _, s := range []string{file, url, fileID} {
		if strings.TrimSpace(s) != "" {
			n++
		}
	}
	if n != 1 {
		return mediaSource{}, errors.New("give exactly one of file (upload folder), url or file_id")
	}
	switch {
	case file != "":
		f, err := c.UploadPath(file)
		if err != nil {
			return mediaSource{}, err
		}
		return mediaSource{file: &f}, nil
	case url != "":
		u := strings.TrimSpace(url)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			return mediaSource{}, errors.New("url must start with https:// or http://")
		}
		return mediaSource{value: u}, nil
	}
	return mediaSource{value: strings.TrimSpace(fileID)}, nil
}

// mediaType picks the media type: as given, or from the file extension.
func mediaType(given string, src mediaSource) (string, error) {
	t := strings.ToLower(strings.TrimSpace(given))
	if t != "" && t != "auto" {
		if !mediaTypes[t] {
			return "", fmt.Errorf("type %q: use photo, video, animation, audio, document or voice", given)
		}
		return t, nil
	}
	name := src.value
	if src.file != nil {
		name = src.file.Name
	} else if i := strings.IndexAny(name, "?#"); i >= 0 {
		name = name[:i]
	}
	if src.file == nil && !strings.Contains(name, "://") {
		return "", errors.New("type is needed with file_id")
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return "photo", nil
	case ".mp4", ".mov", ".m4v", ".webm":
		return "video", nil
	case ".gif":
		return "animation", nil
	case ".mp3", ".m4a", ".flac", ".wav":
		return "audio", nil
	case ".ogg", ".oga", ".opus":
		return "voice", nil
	}
	return "document", nil
}

// nolint:lll
type BotSendMediaArguments struct {
	Bot          string        `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat         string        `json:"chat" jsonschema:"required,description=Chat: channel or group @username\\, t.me link or id (-100… for channels and supergroups)\\, or the id of a user who started the bot. The bot must be in the chat (in a channel: an admin who can post)"`
	Type         string        `json:"type,omitempty" jsonschema:"enum=auto,enum=photo,enum=video,enum=animation,enum=audio,enum=document,enum=voice,description=How to send it. auto (default) picks from the file extension: jpg/png/webp photo\\, mp4/mov video\\, gif animation\\, mp3/m4a audio\\, ogg voice\\, anything else document"`
	File         string        `json:"file,omitempty" jsonschema:"description=File in the upload folder (see tg_list_upload_files). Bots can upload up to 50 MB (photos 10 MB)"`
	URL          string        `json:"url,omitempty" jsonschema:"description=Public http(s) URL Telegram fetches the file from (photos up to 5 MB\\, other files up to 20 MB)"`
	FileID       string        `json:"file_id,omitempty" jsonschema:"description=file_id of a file this bot sent before (needs type)"`
	Caption      string        `json:"caption,omitempty" jsonschema:"description=Caption (up to 1024 characters after formatting)"`
	Format       string        `json:"format,omitempty" jsonschema:"enum=plain,enum=markdown,enum=html,enum=markdownv2,description=Caption format: plain (default)\\, markdown (everyday Markdown: **bold** _italic_ ~~strike~~ ||spoiler|| [text](url); nothing to escape)\\, html or markdownv2"`
	Buttons      [][]BotButton `json:"buttons,omitempty" jsonschema:"description=Inline keyboard under the post: a list of rows\\, each a list of buttons. Each button has text and exactly one of url\\, callback_data\\, copy_text or web_app"`
	Spoiler      bool          `json:"spoiler,omitempty" jsonschema:"description=Blur a photo\\, video or animation until tapped"`
	CaptionAbove bool          `json:"caption_above,omitempty" jsonschema:"description=Show the caption above the media"`
	Silent       bool          `json:"silent,omitempty" jsonschema:"description=Post without a notification sound"`
	Protect      bool          `json:"protect_content,omitempty" jsonschema:"description=Forbid forwarding and saving the post"`
	TopicID      int           `json:"topic_id,omitempty" jsonschema:"description=Forum topic to post in"`
	ReplyTo      int           `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
}

var mediaMethods = map[string]string{
	"photo": "sendPhoto", "video": "sendVideo", "animation": "sendAnimation",
	"audio": "sendAudio", "document": "sendDocument", "voice": "sendVoice",
}

// SendMedia posts a photo, video, GIF, audio, voice note or file as the bot.
func (c *Module) SendMedia(args BotSendMediaArguments) (*mcp.ToolResponse, error) {
	caption, mode, err := botText(args.Caption, args.Format)
	if err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(args.Caption) > maxCaptionLen {
		return nil, fmt.Errorf("caption is %d characters; Telegram allows %d", utf8.RuneCountInString(args.Caption), maxCaptionLen)
	}
	kb, err := inlineKeyboard(args.Buttons, false)
	if err != nil {
		return nil, err
	}
	src, err := c.mediaSource(args.File, args.URL, args.FileID)
	if err != nil {
		return nil, err
	}
	typ, err := mediaType(args.Type, src)
	if err != nil {
		return nil, err
	}
	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}

	params := map[string]any{"chat_id": chat.param}
	if caption != "" {
		params["caption"] = caption
		if mode != "" {
			params["parse_mode"] = mode
		}
	}
	if kb != nil {
		params["reply_markup"] = kb
	}
	if args.Spoiler && (typ == "photo" || typ == "video" || typ == "animation") {
		params["has_spoiler"] = true
	}
	if args.CaptionAbove {
		params["show_caption_above_media"] = true
	}
	postOptions(params, args.Silent, args.Protect, args.TopicID, args.ReplyTo)

	var files map[string]kernel.UploadFile
	if src.file != nil {
		files = map[string]kernel.UploadFile{typ: *src.file}
	} else {
		params[typ] = src.value
	}

	key := kernel.TextHash(typ + ":" + args.File + args.URL + args.FileID + ":" + args.Caption)
	var msg botMessage
	err = c.guard(chat, key, func() (int, error) {
		raw, err := c.send(b, mediaMethods[typ], params, files)
		if err != nil {
			return 0, err
		}
		_ = json.Unmarshal(raw, &msg)
		return msg.MessageID, nil
	})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(postResponse(b, msg))
}

// send uses multipart when there are files to upload, with a longer timeout.
func (c *Module) send(b bot, method string, params map[string]any, files map[string]kernel.UploadFile) (json.RawMessage, error) {
	if len(files) == 0 {
		return c.callTimeout(b, method, params)
	}
	ctx, cancel := context.WithTimeout(context.Background(), botUploadTimout)
	defer cancel()
	return c.bots.callFiles(ctx, b.token, method, params, files)
}

// ---- tg_bot_send_album ----

// nolint:lll
type BotAlbumItem struct {
	Type    string `json:"type,omitempty" jsonschema:"enum=auto,enum=photo,enum=video,enum=audio,enum=document,description=auto (default) picks from the file extension"`
	File    string `json:"file,omitempty" jsonschema:"description=File in the upload folder"`
	URL     string `json:"url,omitempty" jsonschema:"description=Public http(s) URL"`
	FileID  string `json:"file_id,omitempty" jsonschema:"description=file_id of a file this bot sent before (needs type)"`
	Caption string `json:"caption,omitempty" jsonschema:"description=Caption of this item (the first item's caption shows as the album's)"`
}

// nolint:lll
type BotSendAlbumArguments struct {
	Bot     string         `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat    string         `json:"chat" jsonschema:"required,description=Chat: channel or group @username\\, t.me link or id (-100… for channels and supergroups)\\, or the id of a user who started the bot"`
	Items   []BotAlbumItem `json:"items" jsonschema:"required,description=2 to 10 items. Photos and videos can mix; documents and audio only with their own kind"`
	Format  string         `json:"format,omitempty" jsonschema:"enum=plain,enum=markdown,enum=html,enum=markdownv2,description=Format of the captions: plain (default)\\, markdown\\, html or markdownv2"`
	Silent  bool           `json:"silent,omitempty" jsonschema:"description=Post without a notification sound"`
	Protect bool           `json:"protect_content,omitempty" jsonschema:"description=Forbid forwarding and saving"`
	TopicID int            `json:"topic_id,omitempty" jsonschema:"description=Forum topic to post in"`
	ReplyTo int            `json:"reply_to,omitempty" jsonschema:"description=Message id to reply to"`
}

// SendAlbum posts 2-10 photos, videos, files or audio as one album.
func (c *Module) SendAlbum(args BotSendAlbumArguments) (*mcp.ToolResponse, error) {
	if len(args.Items) < 2 || len(args.Items) > 10 {
		return nil, fmt.Errorf("an album has 2 to 10 items, not %d", len(args.Items))
	}
	media := make([]map[string]any, 0, len(args.Items))
	files := map[string]kernel.UploadFile{}
	kinds := map[string]bool{}
	var keyParts []string
	for i, it := range args.Items {
		src, err := c.mediaSource(it.File, it.URL, it.FileID)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		typ, err := mediaType(it.Type, src)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		switch typ {
		case "photo", "video":
			kinds["visual"] = true
		case "document", "audio":
			kinds[typ] = true
		default:
			return nil, fmt.Errorf("item %d: %s cannot be in an album", i+1, typ)
		}
		m := map[string]any{"type": typ}
		if src.file != nil {
			field := "file" + strconv.Itoa(i)
			files[field] = *src.file
			m["media"] = "attach://" + field
		} else {
			m["media"] = src.value
		}
		if it.Caption != "" {
			if utf8.RuneCountInString(it.Caption) > maxCaptionLen {
				return nil, fmt.Errorf("item %d: caption is longer than %d characters", i+1, maxCaptionLen)
			}
			caption, mode, err := botText(it.Caption, args.Format)
			if err != nil {
				return nil, err
			}
			m["caption"] = caption
			if mode != "" {
				m["parse_mode"] = mode
			}
		}
		media = append(media, m)
		keyParts = append(keyParts, it.File+it.URL+it.FileID+":"+it.Caption)
	}
	if len(kinds) > 1 {
		return nil, errors.New("an album mixes photos and videos, or holds only documents, or only audio")
	}

	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}
	params := map[string]any{"chat_id": chat.param, "media": media}
	postOptions(params, args.Silent, args.Protect, args.TopicID, args.ReplyTo)

	var msgs []botMessage
	err = c.guard(chat, kernel.TextHash("album:"+strings.Join(keyParts, "|")), func() (int, error) {
		raw, err := c.send(b, "sendMediaGroup", params, files)
		if err != nil {
			return 0, err
		}
		_ = json.Unmarshal(raw, &msgs)
		if len(msgs) == 0 {
			return 0, nil
		}
		return msgs[0].MessageID, nil
	})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(postResponse(b, msgs...))
}

// ---- tg_bot_send_poll ----

// nolint:lll
type BotSendPollArguments struct {
	Bot           string   `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat          string   `json:"chat" jsonschema:"required,description=Chat: channel or group @username\\, t.me link or id (-100… for channels and supergroups)"`
	Question      string   `json:"question" jsonschema:"required,description=Question (1-300 characters)"`
	Options       []string `json:"options" jsonschema:"required,description=2 to 12 answers (1-100 characters each)"`
	Public        bool     `json:"public_votes,omitempty" jsonschema:"description=Show who voted (not possible in channels). Default: anonymous"`
	Multiple      bool     `json:"multiple_answers,omitempty" jsonschema:"description=Let people pick several answers"`
	Quiz          bool     `json:"quiz,omitempty" jsonschema:"description=Quiz: one answer is right (set correct_option)"`
	CorrectOption int      `json:"correct_option,omitempty" jsonschema:"description=Quiz: index of the right answer\\, from 0"`
	Explanation   string   `json:"explanation,omitempty" jsonschema:"description=Quiz: shown after a wrong answer (up to 200 characters)"`
	Silent        bool     `json:"silent,omitempty" jsonschema:"description=Post without a notification sound"`
	TopicID       int      `json:"topic_id,omitempty" jsonschema:"description=Forum topic to post in"`
}

// SendPoll posts a poll or quiz as the bot.
func (c *Module) SendPoll(args BotSendPollArguments) (*mcp.ToolResponse, error) {
	q := strings.TrimSpace(args.Question)
	if n := utf8.RuneCountInString(q); n == 0 || n > 300 {
		return nil, errors.New("question must be 1-300 characters")
	}
	if len(args.Options) < 2 || len(args.Options) > maxPollOptions {
		return nil, fmt.Errorf("a poll has 2 to %d options", maxPollOptions)
	}
	opts := make([]map[string]string, len(args.Options))
	for i, o := range args.Options {
		o = strings.TrimSpace(o)
		if n := utf8.RuneCountInString(o); n == 0 || n > 100 {
			return nil, fmt.Errorf("option %d must be 1-100 characters", i+1)
		}
		opts[i] = map[string]string{"text": o}
	}
	if args.Quiz && (args.CorrectOption < 0 || args.CorrectOption >= len(opts)) {
		return nil, errors.New("correct_option is not one of the options")
	}
	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}

	params := map[string]any{"chat_id": chat.param, "question": q, "options": opts, "is_anonymous": !args.Public}
	if args.Multiple {
		params["allows_multiple_answers"] = true
	}
	if args.Quiz {
		params["type"] = "quiz"
		params["correct_option_id"] = args.CorrectOption
		if args.Explanation != "" {
			params["explanation"] = args.Explanation
		}
	}
	postOptions(params, args.Silent, false, args.TopicID, 0)

	var msg botMessage
	err = c.guard(chat, kernel.TextHash("poll:"+q), func() (int, error) {
		raw, err := c.callTimeout(b, "sendPoll", params)
		if err != nil {
			return 0, err
		}
		_ = json.Unmarshal(raw, &msg)
		return msg.MessageID, nil
	})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(postResponse(b, msg))
}

// ---- tg_bot_edit_message ----

// nolint:lll
type BotEditMessageArguments struct {
	Bot           string        `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat          string        `json:"chat" jsonschema:"required,description=Chat of the message: @username\\, t.me link or id (-100…)"`
	MessageID     int           `json:"message_id" jsonschema:"required,description=Id of a message this bot sent"`
	Text          string        `json:"text,omitempty" jsonschema:"description=New text of a text message"`
	Caption       string        `json:"caption,omitempty" jsonschema:"description=New caption of a media post"`
	Format        string        `json:"format,omitempty" jsonschema:"enum=plain,enum=markdown,enum=html,enum=markdownv2,description=Format of text or caption: plain (default)\\, markdown\\, html or markdownv2"`
	Buttons       [][]BotButton `json:"buttons,omitempty" jsonschema:"description=New inline keyboard. When text or caption changes\\, give the buttons again or they are removed"`
	RemoveButtons bool          `json:"remove_buttons,omitempty" jsonschema:"description=Remove the inline keyboard"`
	NoLinkPreview bool          `json:"no_link_preview,omitempty" jsonschema:"description=Do not show a link preview (text messages)"`
}

// EditMessage changes the text, caption or buttons of a message the bot sent.
func (c *Module) EditMessage(args BotEditMessageArguments) (*mcp.ToolResponse, error) {
	if args.MessageID <= 0 {
		return nil, errors.New("message_id is required")
	}
	if args.Text != "" && args.Caption != "" {
		return nil, errors.New("give text (text message) or caption (media post), not both")
	}
	kb, err := inlineKeyboard(args.Buttons, args.RemoveButtons)
	if err != nil {
		return nil, err
	}
	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}

	params := map[string]any{"chat_id": chat.param, "message_id": args.MessageID}
	if kb != nil {
		params["reply_markup"] = kb
	}
	var method, content string
	switch {
	case args.Text != "":
		text, mode, err := botText(args.Text, args.Format)
		if err != nil {
			return nil, err
		}
		method, content, params["text"] = "editMessageText", args.Text, text
		if mode != "" {
			params["parse_mode"] = mode
		}
		if args.NoLinkPreview {
			params["link_preview_options"] = map[string]any{"is_disabled": true}
		}
	case args.Caption != "":
		caption, mode, err := botText(args.Caption, args.Format)
		if err != nil {
			return nil, err
		}
		method, content, params["caption"] = "editMessageCaption", args.Caption, caption
		if mode != "" {
			params["parse_mode"] = mode
		}
	case kb != nil:
		method, content = "editMessageReplyMarkup", "buttons"
	default:
		return nil, errors.New("nothing to change: give text, caption, buttons or remove_buttons")
	}

	key := kernel.TextHash(fmt.Sprintf("edit:%d:%s", args.MessageID, content))
	var msg botMessage
	err = c.guard(chat, key, func() (int, error) {
		raw, err := c.callTimeout(b, method, params)
		if err != nil {
			return 0, err
		}
		_ = json.Unmarshal(raw, &msg) // true for inline messages, a Message otherwise
		return args.MessageID, nil
	})
	if err != nil {
		return nil, err
	}
	if msg.MessageID == 0 {
		msg.MessageID = args.MessageID
	}
	return kernel.JSONResponse(postResponse(b, msg))
}

// ---- tg_bot_delete_messages ----

// nolint:lll
type BotDeleteMessagesArguments struct {
	Bot        string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat       string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…)"`
	MessageIDs []int  `json:"message_ids" jsonschema:"required,description=1 to 100 message ids. The bot deletes its own messages\\, and others' where it is an admin who can delete (only messages less than 48 hours old in groups)"`
	kernel.Confirm
}

// DeleteMessages deletes messages for everyone.
func (c *Module) DeleteMessages(args BotDeleteMessagesArguments) (*mcp.ToolResponse, error) {
	if len(args.MessageIDs) == 0 || len(args.MessageIDs) > 100 {
		return nil, errors.New("give 1 to 100 message ids")
	}
	b, chat, err := c.botChatAccess(args.Bot, args.Chat, kernel.TierDestructive)
	if err != nil {
		return nil, err
	}
	if _, err := c.callTimeout(b, "deleteMessages", map[string]any{"chat_id": chat.param, "message_ids": args.MessageIDs}); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotPostResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat), MessageIDs: args.MessageIDs})
}

// botChatAccess picks the bot, resolves the chat and applies the access lists.
func (c *Module) botChatAccess(botName, chatName string, tier kernel.Tier) (bot, botChat, error) {
	b, err := c.botFor(botName)
	if err != nil {
		return bot{}, botChat{}, err
	}
	chat, err := c.resolveChat(b, chatName)
	if err != nil {
		return bot{}, botChat{}, err
	}
	if err := c.Client.BotChatAccess(chat.kind, chat.id, tier); err != nil {
		return bot{}, botChat{}, err
	}
	return b, chat, nil
}

// markedID is the Bot API id of a chat (-100… for channels).
func markedID(chat botChat) int64 {
	return kernel.MarkedID(chat.kind, chat.id)
}

// ---- tg_bot_pin_message ----

// nolint:lll
type BotPinMessageArguments struct {
	Bot       string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Chat      string `json:"chat" jsonschema:"required,description=Chat: @username\\, t.me link or id (-100…). The bot must be an admin who can pin (in a channel: edit messages)"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message to pin or unpin"`
	Unpin     bool   `json:"unpin,omitempty" jsonschema:"description=Unpin instead of pin"`
	Notify    bool   `json:"notify,omitempty" jsonschema:"description=Notify members about the pin (default: silent)"`
}

// PinMessage pins or unpins a message.
func (c *Module) PinMessage(args BotPinMessageArguments) (*mcp.ToolResponse, error) {
	if args.MessageID <= 0 {
		return nil, errors.New("message_id is required")
	}
	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}
	method, params := "pinChatMessage", map[string]any{"chat_id": chat.param, "message_id": args.MessageID}
	if args.Unpin {
		method = "unpinChatMessage"
	} else if !args.Notify {
		params["disable_notification"] = true
	}
	err = c.guard(chat, kernel.TextHash(fmt.Sprintf("%s:%d", method, args.MessageID)), func() (int, error) {
		_, err := c.callTimeout(b, method, params)
		return args.MessageID, err
	})
	if err != nil {
		return nil, err
	}
	return kernel.JSONResponse(BotPostResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat), MessageIDs: []int{args.MessageID}})
}

// ---- tg_bot_copy_messages ----

// nolint:lll
type BotCopyMessagesArguments struct {
	Bot           string `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	FromChat      string `json:"from_chat" jsonschema:"required,description=Chat the messages are in (the bot must be able to see them): @username\\, t.me link or id"`
	MessageIDs    []int  `json:"message_ids" jsonschema:"required,description=1 to 100 message ids"`
	Chat          string `json:"chat" jsonschema:"required,description=Chat to post the copies in: @username\\, t.me link or id (-100…)"`
	Forward       bool   `json:"forward,omitempty" jsonschema:"description=Forward with the 'Forwarded from' header instead of posting copies"`
	RemoveCaption bool   `json:"remove_caption,omitempty" jsonschema:"description=Copies: drop the captions"`
	Silent        bool   `json:"silent,omitempty" jsonschema:"description=Post without a notification sound"`
	Protect       bool   `json:"protect_content,omitempty" jsonschema:"description=Forbid forwarding and saving"`
	TopicID       int    `json:"topic_id,omitempty" jsonschema:"description=Forum topic to post in"`
}

// CopyMessages reposts messages into another chat, as copies or forwards.
func (c *Module) CopyMessages(args BotCopyMessagesArguments) (*mcp.ToolResponse, error) {
	if len(args.MessageIDs) == 0 || len(args.MessageIDs) > 100 {
		return nil, errors.New("give 1 to 100 message ids")
	}
	b, from, err := c.botChatAccess(args.Bot, args.FromChat, kernel.TierRead)
	if err != nil {
		return nil, err
	}
	chat, err := c.resolveChat(b, args.Chat)
	if err != nil {
		return nil, err
	}
	ids := append([]int(nil), args.MessageIDs...)
	sort.Ints(ids) // the Bot API wants them in increasing order

	method := "copyMessages"
	params := map[string]any{"chat_id": chat.param, "from_chat_id": from.param, "message_ids": ids}
	if args.Forward {
		method = "forwardMessages"
	} else if args.RemoveCaption {
		params["remove_caption"] = true
	}
	postOptions(params, args.Silent, args.Protect, args.TopicID, 0)

	var got []struct {
		MessageID int `json:"message_id"`
	}
	key := kernel.TextHash(fmt.Sprintf("%s:%s:%v", method, from.param, ids))
	err = c.guard(chat, key, func() (int, error) {
		raw, err := c.callTimeout(b, method, params)
		if err != nil {
			return 0, err
		}
		_ = json.Unmarshal(raw, &got)
		if len(got) == 0 {
			return 0, nil
		}
		return got[0].MessageID, nil
	})
	if err != nil {
		return nil, err
	}
	rsp := BotPostResponse{Done: true, Bot: b.handle(), ChatID: markedID(chat)}
	for _, m := range got {
		rsp.MessageIDs = append(rsp.MessageIDs, m.MessageID)
	}
	if len(rsp.MessageIDs) > 0 {
		username := ""
		if strings.HasPrefix(chat.param, "@") {
			username = chat.param[1:]
		}
		rsp.Link = messageLink(rsp.ChatID, username, rsp.MessageIDs[0])
	}
	return kernel.JSONResponse(rsp)
}
