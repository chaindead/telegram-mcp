package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// tg_press_inline_button (phase 3.6). A bot button can confirm an order, a
// payment or a vote, so pressing is destructive. Only callback buttons are
// pressed; links are returned, never opened, and buttons that need the 2FA
// password are refused.

// nolint:lll
type PressButtonArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat or bot: name from tg_dialogs\\, @username\\, link or marked id"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message with the buttons (from tg_list_inline_buttons)"`
	Text      string `json:"text" jsonschema:"required,description=Exact text of the button to press\\, as tg_list_inline_buttons shows it"`
	Index     *int   `json:"index,omitempty" jsonschema:"description=Button index from tg_list_inline_buttons\\, only needed when several buttons have the same text"`
	kernel.Confirm
}

type PressButtonResponse struct {
	Pressed     string `json:"pressed"`
	Answer      string `json:"answer,omitempty"`
	Alert       bool   `json:"alert,omitempty"`
	URL         string `json:"url,omitempty"`
	MessageText string `json:"message_text_now,omitempty"`
	Note        string `json:"note,omitempty"`
}

// pickButton finds the callback button to press.
// index is nil when not given; it is only needed when several buttons share the text.
func pickButton(m *tg.Message, text string, index *int) (*tg.KeyboardButtonCallback, error) {
	markup, ok := m.ReplyMarkup.(*tg.ReplyInlineMarkup)
	if !ok {
		return nil, errors.New("this message has no inline buttons")
	}
	var matches []int
	var buttons []tg.KeyboardButtonClass
	for _, row := range markup.Rows {
		for _, b := range row.Buttons {
			if b.GetText() == text {
				matches = append(matches, len(buttons))
			}
			buttons = append(buttons, b)
		}
	}
	pick := -1
	switch {
	case len(matches) == 0:
		return nil, fmt.Errorf("no button with the text %q (see tg_list_inline_buttons)", text)
	case index == nil && len(matches) == 1:
		pick = matches[0]
	case index == nil:
		return nil, fmt.Errorf("%d buttons have the text %q: give the index of the one to press (%v)", len(matches), text, matches)
	default:
		for _, i := range matches {
			if i == *index {
				pick = i
			}
		}
		if pick < 0 {
			return nil, fmt.Errorf("button %d does not have the text %q (buttons with it: %v)", *index, text, matches)
		}
	}
	switch b := buttons[pick].(type) {
	case *tg.KeyboardButtonCallback:
		if b.RequiresPassword {
			return nil, errors.New("refused: this button needs your 2FA password; press it in the Telegram app")
		}
		return b, nil
	case *tg.KeyboardButtonURL:
		return nil, fmt.Errorf("this button is a link, it is not pressed: %s", b.URL)
	default:
		return nil, fmt.Errorf("only callback buttons can be pressed; this one is %q", buttonInfo(b).Kind)
	}
}

func (c *Module) PressInlineButton(args PressButtonArguments) (*mcp.ToolResponse, error) {
	if strings.TrimSpace(args.Text) == "" {
		return nil, errors.New("text: give the button's text")
	}
	rsp := PressButtonResponse{Pressed: args.Text}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		msgs, _, err := kernel.GetMessagesByID(ctx, api, peer, []int{args.MessageID})
		if err != nil {
			return err
		}
		if len(msgs) == 0 {
			return fmt.Errorf("message %d not found in this chat", args.MessageID)
		}
		b, err := pickButton(msgs[0], args.Text, args.Index)
		if err != nil {
			return err
		}
		req := &tg.MessagesGetBotCallbackAnswerRequest{Peer: peer, MsgID: args.MessageID}
		req.SetData(b.Data)
		ans, err := api.MessagesGetBotCallbackAnswer(ctx, req)
		switch {
		case tgerr.Is(err, "BOT_RESPONSE_TIMEOUT"):
			rsp.Note = "the bot did not answer in time; the press may still have worked"
		case err != nil:
			return fmt.Errorf("press: %w", err)
		default:
			rsp.Answer, rsp.Alert = ans.Message, ans.Alert
			if ans.HasURL {
				rsp.URL = ans.URL
				rsp.Note = "the bot answered with a link; it was not opened"
			}
		}
		// The bot often edits the message in reply: show its text now.
		if now, _, err := kernel.GetMessagesByID(ctx, api, peer, []int{args.MessageID}); err == nil && len(now) == 1 {
			rsp.MessageText = kernel.Truncate(now[0].Message, 1000)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to press button: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
