package tg

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// Messaging write tools (phase 2.1). Everything other people can see goes
// through guardedAction, so it shares the send policy, the recipient check
// and the hourly limit with tg_send_message.

const (
	maxForwardIDs     = 20
	maxPollOptions    = 10
	maxPollQuestion   = 255
	maxPollOptionText = 100
)

type ActionResponse struct {
	Done      bool   `json:"done"`
	Chat      string `json:"chat"`
	MessageID int    `json:"message_id,omitempty"`
	Note      string `json:"note,omitempty"`
}

// sentMessageIDs returns the new ids for the given random ids, in order
// (0 where the update did not say).
func sentMessageIDs(u tg.UpdatesClass, randomIDs []int64) []int {
	var list []tg.UpdateClass
	switch v := u.(type) {
	case *tg.Updates:
		list = v.Updates
	case *tg.UpdatesCombined:
		list = v.Updates
	}
	byRandom := map[int64]int{}
	for _, up := range list {
		if m, ok := up.(*tg.UpdateMessageID); ok {
			byRandom[m.RandomID] = m.ID
		}
	}
	out := make([]int, len(randomIDs))
	for i, r := range randomIDs {
		out[i] = byRandom[r]
	}
	return out
}

// ---- tg_forward_messages ----

// nolint:lll
type ForwardArguments struct {
	FromChat   string `json:"from_chat" jsonschema:"required,description=Chat the messages are in: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageIDs []int  `json:"message_ids" jsonschema:"required,description=Ids of the messages to forward (max 20)"`
	To         string `json:"to" jsonschema:"required,description=Chat to forward them to"`
	HideAuthor bool   `json:"hide_author,omitempty" jsonschema:"description=Send as a copy without the 'Forwarded from' header"`
	Silent     bool   `json:"silent,omitempty" jsonschema:"description=Send without notification sound"`
}

type ForwardResponse struct {
	Forwarded  bool   `json:"forwarded"`
	To         string `json:"to"`
	MessageIDs []int  `json:"message_ids"`
}

func (c *Client) ForwardMessages(args ForwardArguments) (*mcp.ToolResponse, error) {
	if len(args.MessageIDs) == 0 || len(args.MessageIDs) > maxForwardIDs {
		return nil, fmt.Errorf("message_ids: give 1 to %d ids", maxForwardIDs)
	}
	ids := make([]string, len(args.MessageIDs))
	for i, id := range args.MessageIDs {
		ids[i] = strconv.Itoa(id)
	}

	rsp := ForwardResponse{To: args.To}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		from, err := c.resolvePeer(ctx, api, args.FromChat)
		if err != nil {
			return err
		}
		key := textHash("forward:" + inputPeerKey(from) + ":" + strings.Join(ids, ","))
		return c.guardedAction(ctx, api, args.To, key, false, func(to tg.InputPeerClass) (int, error) {
			rids := make([]int64, len(args.MessageIDs))
			for i := range rids {
				if rids[i], err = randomID(); err != nil {
					return 0, err
				}
			}
			updates, err := api.MessagesForwardMessages(ctx, &tg.MessagesForwardMessagesRequest{
				FromPeer: from, ID: args.MessageIDs, RandomID: rids, ToPeer: to,
				Silent: args.Silent, DropAuthor: args.HideAuthor,
			})
			if err != nil {
				return 0, fmt.Errorf("forward: %w", err)
			}
			rsp.Forwarded = true
			rsp.MessageIDs = sentMessageIDs(updates, rids)
			return rsp.MessageIDs[0], nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to forward: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_edit_message ----

// nolint:lll
type EditMessageArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Id of your own message"`
	Text      string `json:"text" jsonschema:"required,description=New plain text (up to 4096 characters)"`
}

func (c *Client) EditMessage(args EditMessageArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Text) == "" {
		return nil, errors.New("text is empty")
	}
	if n := utf8.RuneCountInString(args.Text); n > maxMessageLength {
		return nil, fmt.Errorf("text is %d characters; Telegram allows %d", n, maxMessageLength)
	}

	rsp := ActionResponse{Chat: args.Chat, MessageID: args.MessageID}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, textHash(args.Text), false, func(peer tg.InputPeerClass) (int, error) {
			if _, err := ownMessage(ctx, api, peer, args.MessageID); err != nil {
				return 0, err
			}
			req := &tg.MessagesEditMessageRequest{Peer: peer, ID: args.MessageID}
			req.SetMessage(args.Text)
			if _, err := api.MessagesEditMessage(ctx, req); err != nil {
				return 0, fmt.Errorf("edit: %w", err)
			}
			rsp.Done = true
			return args.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to edit message: %w", err)
	}
	return jsonResponse(rsp)
}

// ownMessage fetches a message and refuses it unless this account wrote it.
func ownMessage(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, id int) (*tg.Message, error) {
	msgs, _, err := getMessagesByID(ctx, api, peer, []int{id})
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, fmt.Errorf("message %d not found in this chat", id)
	}
	// Saved Messages are not marked outgoing, but they are all yours.
	if _, self := peer.(*tg.InputPeerSelf); !self && !msgs[0].Out {
		return nil, errors.New("refused: only your own messages can be edited")
	}
	return msgs[0], nil
}

// ---- tg_pin_message / tg_unpin_message ----

// nolint:lll
type PinArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message id (from tg_dialog)"`
	Notify    bool   `json:"notify,omitempty" jsonschema:"description=Notify members about the pin (default: silent)"`
}

func (c *Client) pin(args PinArguments, unpin bool) (*mcp.ToolResponse, error) {
	verb := "pin"
	if unpin {
		verb = "unpin"
	}
	rsp := ActionResponse{Chat: args.Chat, MessageID: args.MessageID}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		key := textHash(fmt.Sprintf("%s:%s:%d", verb, args.Chat, args.MessageID))
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			if _, err := api.MessagesUpdatePinnedMessage(ctx, &tg.MessagesUpdatePinnedMessageRequest{
				Peer: peer, ID: args.MessageID, Silent: !args.Notify, Unpin: unpin,
			}); err != nil {
				return 0, fmt.Errorf("%s: %w", verb, err)
			}
			rsp.Done = true
			return args.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to %s message: %w", verb, err)
	}
	return jsonResponse(rsp)
}

func (c *Client) PinMessage(args PinArguments) (*mcp.ToolResponse, error) {
	return c.pin(args, false)
}

func (c *Client) UnpinMessage(args MessageRefArguments) (*mcp.ToolResponse, error) {
	return c.pin(PinArguments{Chat: args.Chat, MessageID: args.MessageID}, true)
}

// ---- tg_send_reaction / tg_remove_reaction ----

// nolint:lll
type ReactionArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message id (from tg_dialog)"`
	Emoji     string `json:"emoji" jsonschema:"required,description=One reaction emoji allowed in this chat\\, e.g. 👍 ❤ 🔥"`
	Big       bool   `json:"big,omitempty" jsonschema:"description=Play the big animation"`
}

func (c *Client) react(chat string, msgID int, emoji string, big bool) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: chat, MessageID: msgID}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		key := textHash(fmt.Sprintf("react:%s:%d:%s", chat, msgID, emoji))
		return c.guardedAction(ctx, api, chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			req := &tg.MessagesSendReactionRequest{Peer: peer, MsgID: msgID, Big: big}
			if emoji != "" {
				req.SetReaction([]tg.ReactionClass{&tg.ReactionEmoji{Emoticon: emoji}})
			}
			if _, err := api.MessagesSendReaction(ctx, req); err != nil {
				return 0, fmt.Errorf("reaction: %w", err)
			}
			rsp.Done = true
			return msgID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to set reaction: %w", err)
	}
	return jsonResponse(rsp)
}

func (c *Client) SendReaction(args ReactionArguments) (*mcp.ToolResponse, error) {
	emoji := strings.TrimSpace(args.Emoji)
	if emoji == "" || utf8.RuneCountInString(emoji) > 8 {
		return nil, errors.New("emoji: give one reaction emoji")
	}
	return c.react(args.Chat, args.MessageID, emoji, args.Big)
}

// RemoveReaction removes this account's reactions from a message.
func (c *Client) RemoveReaction(args MessageRefArguments) (*mcp.ToolResponse, error) {
	return c.react(args.Chat, args.MessageID, "", false)
}

// ---- tg_create_poll ----

// nolint:lll
type CreatePollArguments struct {
	Chat          string   `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Question      string   `json:"question" jsonschema:"required,description=Poll question (up to 255 characters)"`
	Options       []string `json:"options" jsonschema:"required,description=2 to 10 answer options (up to 100 characters each)"`
	Multiple      bool     `json:"multiple,omitempty" jsonschema:"description=Allow choosing several options"`
	PublicVoters  bool     `json:"public_voters,omitempty" jsonschema:"description=Show who voted for what (not allowed in channels)"`
	Quiz          bool     `json:"quiz,omitempty" jsonschema:"description=Quiz mode with one correct answer"`
	CorrectOption int      `json:"correct_option,omitempty" jsonschema:"description=Quiz only: index of the correct option\\, starting at 0"`
}

func validatePoll(args CreatePollArguments) error {
	if q := strings.TrimSpace(args.Question); q == "" || utf8.RuneCountInString(q) > maxPollQuestion {
		return fmt.Errorf("question: 1 to %d characters", maxPollQuestion)
	}
	if len(args.Options) < 2 || len(args.Options) > maxPollOptions {
		return fmt.Errorf("options: give 2 to %d", maxPollOptions)
	}
	seen := map[string]bool{}
	for _, o := range args.Options {
		o = strings.TrimSpace(o)
		if o == "" || utf8.RuneCountInString(o) > maxPollOptionText {
			return fmt.Errorf("each option needs 1 to %d characters", maxPollOptionText)
		}
		if seen[o] {
			return fmt.Errorf("option %q is repeated", o)
		}
		seen[o] = true
	}
	if args.Quiz {
		if args.Multiple {
			return errors.New("a quiz cannot allow multiple answers")
		}
		if args.CorrectOption < 0 || args.CorrectOption >= len(args.Options) {
			return fmt.Errorf("correct_option must be 0 to %d", len(args.Options)-1)
		}
	}
	return nil
}

func (c *Client) CreatePoll(args CreatePollArguments) (*mcp.ToolResponse, error) {
	if err := validatePoll(args); err != nil {
		return nil, err
	}

	rsp := ActionResponse{Chat: args.Chat}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		key := textHash("poll:" + args.Question + "\n" + strings.Join(args.Options, "\n"))
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			pollID, err := randomID()
			if err != nil {
				return 0, err
			}
			poll := tg.Poll{
				ID:             pollID,
				Question:       tg.TextWithEntities{Text: strings.TrimSpace(args.Question)},
				MultipleChoice: args.Multiple,
				PublicVoters:   args.PublicVoters,
				Quiz:           args.Quiz,
			}
			for i, o := range args.Options {
				poll.Answers = append(poll.Answers, tg.PollAnswer{
					Text: tg.TextWithEntities{Text: strings.TrimSpace(o)}, Option: []byte{byte(i)},
				})
			}
			media := &tg.InputMediaPoll{Poll: poll}
			if args.Quiz {
				media.SetCorrectAnswers([][]byte{{byte(args.CorrectOption)}})
			}
			rid, err := randomID()
			if err != nil {
				return 0, err
			}
			updates, err := api.MessagesSendMedia(ctx, &tg.MessagesSendMediaRequest{Peer: peer, Media: media, RandomID: rid})
			if err != nil {
				return 0, fmt.Errorf("send poll: %w", err)
			}
			rsp.Done = true
			rsp.MessageID = sentMessageID(updates, rid)
			return rsp.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create poll: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_vote_poll ----

// nolint:lll
type VotePollArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Id of the poll message"`
	Options   []int  `json:"options" jsonschema:"description=Indexes of the chosen options\\, starting at 0 (see tg_get_media_info). Empty takes your vote back"`
}

// pollOptions maps option indexes to the poll's option bytes.
func pollOptions(m *tg.Message, picks []int) ([][]byte, error) {
	media, ok := m.Media.(*tg.MessageMediaPoll)
	if !ok {
		return nil, errors.New("this message is not a poll")
	}
	p := media.Poll
	if p.Closed {
		return nil, errors.New("this poll is closed")
	}
	if len(picks) > 1 && !p.MultipleChoice {
		return nil, errors.New("this poll allows only one option")
	}
	out := make([][]byte, 0, len(picks))
	seen := map[int]bool{}
	for _, i := range picks {
		if i < 0 || i >= len(p.Answers) {
			return nil, fmt.Errorf("option %d does not exist (0 to %d)", i, len(p.Answers)-1)
		}
		if seen[i] {
			return nil, fmt.Errorf("option %d is repeated", i)
		}
		seen[i] = true
		out = append(out, p.Answers[i].Option)
	}
	return out, nil
}

func (c *Client) VotePoll(args VotePollArguments) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: args.Chat, MessageID: args.MessageID}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		key := textHash(fmt.Sprintf("vote:%s:%d:%v", args.Chat, args.MessageID, args.Options))
		return c.guardedAction(ctx, api, args.Chat, key, false, func(peer tg.InputPeerClass) (int, error) {
			msgs, _, err := getMessagesByID(ctx, api, peer, []int{args.MessageID})
			if err != nil {
				return 0, err
			}
			if len(msgs) == 0 {
				return 0, fmt.Errorf("message %d not found in this chat", args.MessageID)
			}
			opts, err := pollOptions(msgs[0], args.Options)
			if err != nil {
				return 0, err
			}
			if _, err := api.MessagesSendVote(ctx, &tg.MessagesSendVoteRequest{Peer: peer, MsgID: args.MessageID, Options: opts}); err != nil {
				return 0, fmt.Errorf("vote: %w", err)
			}
			rsp.Done = true
			if len(opts) == 0 {
				rsp.Note = "vote taken back"
			}
			return args.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to vote: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_send_typing ----

// nolint:lll
type TypingArguments struct {
	Chat   string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	Action string `json:"action,omitempty" jsonschema:"enum=typing,enum=cancel,enum=record_voice,enum=upload_photo,enum=upload_document,enum=choose_sticker,description=What the others see (default typing); cancel stops it"`
}

var typingActions = map[string]tg.SendMessageActionClass{
	"":                &tg.SendMessageTypingAction{},
	"typing":          &tg.SendMessageTypingAction{},
	"cancel":          &tg.SendMessageCancelAction{},
	"record_voice":    &tg.SendMessageRecordAudioAction{},
	"upload_photo":    &tg.SendMessageUploadPhotoAction{},
	"upload_document": &tg.SendMessageUploadDocumentAction{},
	"choose_sticker":  &tg.SendMessageChooseStickerAction{},
}

func (c *Client) SendTyping(args TypingArguments) (*mcp.ToolResponse, error) {
	action, ok := typingActions[strings.ToLower(strings.TrimSpace(args.Action))]
	if !ok {
		return nil, fmt.Errorf("unknown action %q", args.Action)
	}
	rsp := ActionResponse{Chat: args.Chat, Note: "shown for about 5 seconds"}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		// Not counted toward the send limit (empty content key).
		return c.guardedAction(ctx, api, args.Chat, "", false, func(peer tg.InputPeerClass) (int, error) {
			if _, err := api.MessagesSetTyping(ctx, &tg.MessagesSetTypingRequest{Peer: peer, Action: action}); err != nil {
				return 0, fmt.Errorf("typing: %w", err)
			}
			rsp.Done = true
			return 0, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send typing: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_send_contact ----

// nolint:lll
type SendContactArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Phone     string `json:"phone" jsonschema:"required,description=Phone number in international format (+380…)"`
	FirstName string `json:"first_name" jsonschema:"required,description=First name on the contact card"`
	LastName  string `json:"last_name,omitempty" jsonschema:"description=Last name on the contact card"`
}

func (c *Client) SendContact(args SendContactArguments) (*mcp.ToolResponse, error) {
	phone, err := normalizePhone(args.Phone)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.FirstName) == "" {
		return nil, errors.New("first_name is empty")
	}

	rsp := ActionResponse{Chat: args.Chat}
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Chat, textHash("contact:"+phone), false, func(peer tg.InputPeerClass) (int, error) {
			rid, err := randomID()
			if err != nil {
				return 0, err
			}
			updates, err := api.MessagesSendMedia(ctx, &tg.MessagesSendMediaRequest{
				Peer:     peer,
				Media:    &tg.InputMediaContact{PhoneNumber: phone, FirstName: strings.TrimSpace(args.FirstName), LastName: strings.TrimSpace(args.LastName)},
				RandomID: rid,
			})
			if err != nil {
				return 0, fmt.Errorf("send contact: %w", err)
			}
			rsp.Done = true
			rsp.MessageID = sentMessageID(updates, rid)
			return rsp.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send contact: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_clear_draft ----

func (c *Client) ClearDraft(args ChatArguments) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: args.Chat}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolveTarget(ctx, api, args.Chat, TierWrite)
		if err != nil {
			return err
		}
		ok, err := api.MessagesSaveDraft(ctx, &tg.MessagesSaveDraftRequest{Peer: peer, Message: ""})
		if err != nil {
			return fmt.Errorf("clear draft: %w", err)
		}
		rsp.Done = ok
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to clear draft: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_set_default_send_as ----

// nolint:lll
type SendAsArguments struct {
	Chat   string `json:"chat" jsonschema:"required,description=Group or channel with comments: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	SendAs string `json:"send_as" jsonschema:"required,description=Identity to post as: me or one of your channels from tg_get_send_as"`
}

func (c *Client) SetDefaultSendAs(args SendAsArguments) (*mcp.ToolResponse, error) {
	rsp := ActionResponse{Chat: args.Chat}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.resolveTarget(ctx, api, args.Chat, TierWrite)
		if err != nil {
			return err
		}
		if _, ok := peer.(*tg.InputPeerChannel); !ok {
			return errors.New("send-as identities exist only in supergroups and channels")
		}
		as, err := c.resolveTarget(ctx, api, args.SendAs, TierWrite)
		if err != nil {
			return err
		}
		ok, err := api.MessagesSaveDefaultSendAs(ctx, &tg.MessagesSaveDefaultSendAsRequest{Peer: peer, SendAs: as})
		if err != nil {
			return fmt.Errorf("save send-as: %w", err)
		}
		rsp.Done = ok
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to set send-as: %w", err)
	}
	return jsonResponse(rsp)
}
