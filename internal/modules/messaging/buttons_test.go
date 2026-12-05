package messaging

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func keyboardMessage(id int, buttons ...tg.KeyboardButtonClass) *tg.Message {
	return &tg.Message{ID: id, PeerID: &tg.PeerUser{UserID: 1}, Message: "Order #1",
		ReplyMarkup: &tg.ReplyInlineMarkup{Rows: []tg.KeyboardButtonRow{{Buttons: buttons}}}}
}

func TestPickButton(t *testing.T) {
	m := keyboardMessage(1,
		&tg.KeyboardButtonCallback{Text: "Yes", Data: []byte("y")},
		&tg.KeyboardButtonCallback{Text: "Pay", Data: []byte("p"), RequiresPassword: true},
		&tg.KeyboardButtonURL{Text: "Site", URL: "https://example.com"},
		&tg.KeyboardButtonCallback{Text: "Yes", Data: []byte("y2")},
	)
	if _, err := pickButton(m, "Yes", nil); err == nil || !strings.Contains(err.Error(), "[0 3]") {
		t.Fatalf("duplicate text without index must ask for it: %v", err)
	}
	if b, err := pickButton(m, "Yes", kerneltest.Ptr(3)); err != nil || string(b.Data) != "y2" {
		t.Fatalf("%v %v", b, err)
	}
	if _, err := pickButton(m, "Pay", nil); err == nil || !strings.Contains(err.Error(), "2FA") {
		t.Fatalf("password button: %v", err)
	}
	if _, err := pickButton(m, "Site", nil); err == nil || !strings.Contains(err.Error(), "not pressed") {
		t.Fatalf("url button: %v", err)
	}
	if _, err := pickButton(m, "No", nil); err == nil {
		t.Fatal("missing text must fail")
	}
	single := keyboardMessage(2, &tg.KeyboardButton{Text: "a"}, &tg.KeyboardButtonCallback{Text: "Go", Data: []byte("g")})
	if b, err := pickButton(single, "Go", nil); err != nil || string(b.Data) != "g" {
		t.Fatalf("single match at index 1 without index: %v %v", b, err)
	}
	if _, err := pickButton(single, "Go", kerneltest.Ptr(0)); err == nil {
		t.Fatal("an index whose button has other text must fail")
	}
	if _, err := pickButton(&tg.Message{}, "Go", nil); err == nil {
		t.Fatal("no keyboard must fail")
	}
}

func TestPressInlineButton(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 1, AccessHash: 10, Username: "shop_bot"})
	msg := keyboardMessage(5, &tg.KeyboardButtonCallback{Text: "Confirm", Data: []byte("ok")})
	page := &tg.MessagesMessages{Messages: []tg.MessageClass{msg}}
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(5)}).ThenResult(page)
	req := &tg.MessagesGetBotCallbackAnswerRequest{Peer: &tg.InputPeerUser{UserID: 1, AccessHash: 10}, MsgID: 5}
	req.SetData([]byte("ok"))
	mock.ExpectCall(req).ThenResult(&tg.MessagesBotCallbackAnswer{Message: "Done!", Alert: true})
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(5)}).ThenResult(page)

	rsp, err := c.PressInlineButton(PressButtonArguments{Chat: "@shop_bot", MessageID: 5, Text: "Confirm"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[PressButtonResponse](t, rsp.Content[0].TextContent.Text)
	if got.Answer != "Done!" || !got.Alert || got.MessageText != "Order #1" {
		t.Fatalf("%+v", got)
	}
}
