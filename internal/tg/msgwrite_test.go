package tg

import (
	"strings"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgmock"
)

func enabledMock(t *testing.T, perHour int) (*Client, *tgmock.Mock) {
	c, mock := newMockClient(t)
	c.SetSendPolicy(SendPolicy{Enabled: true, MaxPerHour: perHour, MaxSameText: 2})
	return c, mock
}

func selfMessage(id int, out bool, media tg.MessageMediaClass) *tg.MessagesMessages {
	m := &tg.Message{ID: id, PeerID: &tg.PeerUser{UserID: 1}, Date: 1_700_000_000, Out: out, Message: "hi"}
	if media != nil {
		m.Media = media
	}
	return &tg.MessagesMessages{Messages: []tg.MessageClass{m}, Users: []tg.UserClass{&tg.User{ID: 1, Self: true}}}
}

func TestWriteToolsNeedSending(t *testing.T) {
	c, _ := newMockClient(t)
	calls := map[string]func() error{
		"forward": func() error {
			_, err := c.ForwardMessages(ForwardArguments{FromChat: "me", To: "me", MessageIDs: []int{1}})
			return err
		},
		"edit": func() error {
			_, err := c.EditMessage(EditMessageArguments{Chat: "me", MessageID: 1, Text: "x"})
			return err
		},
		"pin": func() error { _, err := c.PinMessage(PinArguments{Chat: "me", MessageID: 1}); return err },
		"react": func() error {
			_, err := c.SendReaction(ReactionArguments{Chat: "me", MessageID: 1, Emoji: "👍"})
			return err
		},
		"typing": func() error { _, err := c.SendTyping(TypingArguments{Chat: "me"}); return err },
		"poll": func() error {
			_, err := c.CreatePoll(CreatePollArguments{Chat: "me", Question: "Q", Options: []string{"a", "b"}})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Errorf("%s: want disabled, got %v", name, err)
		}
	}

	for _, tool := range c.Tools() {
		switch tool.Name {
		case "tg_forward_messages", "tg_edit_message", "tg_pin_message", "tg_send_reaction", "tg_create_poll", "tg_vote_poll", "tg_send_contact", "tg_send_typing":
			t.Errorf("%s must only exist when sending is enabled", tool.Name)
		}
	}
}

func TestForwardMessages(t *testing.T) {
	c, mock := enabledMock(t, 20)
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.MessagesForwardMessagesRequest)
		if !ok || len(r.ID) != 2 || len(r.RandomID) != 2 || !r.DropAuthor || r.RandomID[0] == r.RandomID[1] {
			t.Fatalf("unexpected request %#v", b)
		}
	}).ThenResult(&tg.Updates{})

	if _, err := c.ForwardMessages(ForwardArguments{FromChat: "me", To: "me", MessageIDs: []int{3, 4}, HideAuthor: true}); err != nil {
		t.Fatal(err)
	}
	if len(c.sends.recent) != 1 {
		t.Fatalf("a forward must count as a send, log has %d", len(c.sends.recent))
	}
	if _, err := c.ForwardMessages(ForwardArguments{FromChat: "me", To: "me", MessageIDs: make([]int, 21)}); err == nil {
		t.Fatal("more than 20 ids must be refused")
	}
}

func TestEditOnlyOwnMessages(t *testing.T) {
	c, mock := enabledMock(t, 20)
	c.peers.put(Peer{Kind: PeerKindChat, ID: 2})
	mock.ExpectCall(&tg.MessagesGetPeerDialogsRequest{Peers: []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: &tg.InputPeerChat{ChatID: 2}}}}).
		ThenResult(&tg.MessagesPeerDialogs{Chats: []tg.ChatClass{&tg.Chat{ID: 2, Photo: &tg.ChatPhotoEmpty{}}}})
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: inIDs(5)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		&tg.Message{ID: 5, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000}}})
	if _, err := c.EditMessage(EditMessageArguments{Chat: "cht[2]", MessageID: 5, Text: "new"}); err == nil || !strings.Contains(err.Error(), "own") {
		t.Fatalf("want own-message refusal, got %v", err)
	}

	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: inIDs(6)}).ThenResult(selfMessage(6, true, nil))
	edit := &tg.MessagesEditMessageRequest{Peer: &tg.InputPeerSelf{}, ID: 6}
	edit.SetMessage("new")
	mock.ExpectCall(edit).ThenResult(&tg.Updates{})
	if _, err := c.EditMessage(EditMessageArguments{Chat: "me", MessageID: 6, Text: "new"}); err != nil {
		t.Fatal(err)
	}
}

func TestSendLimitAppliesToActions(t *testing.T) {
	c, mock := enabledMock(t, 1)
	mock.ExpectCall(&tg.MessagesUpdatePinnedMessageRequest{Peer: &tg.InputPeerSelf{}, ID: 2, Silent: true}).ThenResult(&tg.Updates{})
	if _, err := c.PinMessage(PinArguments{Chat: "me", MessageID: 2}); err != nil {
		t.Fatal(err)
	}
	// The hourly limit of 1 is used up: no request may be made.
	if _, err := c.SendReaction(ReactionArguments{Chat: "me", MessageID: 2, Emoji: "👍"}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("want limit refusal, got %v", err)
	}
	// Typing is not counted.
	mock.ExpectCall(&tg.MessagesSetTypingRequest{Peer: &tg.InputPeerSelf{}, Action: &tg.SendMessageTypingAction{}}).ThenTrue()
	if _, err := c.SendTyping(TypingArguments{Chat: "me"}); err != nil {
		t.Fatal(err)
	}
}

func TestReactions(t *testing.T) {
	c, mock := enabledMock(t, 20)
	add := &tg.MessagesSendReactionRequest{Peer: &tg.InputPeerSelf{}, MsgID: 2}
	add.SetReaction([]tg.ReactionClass{&tg.ReactionEmoji{Emoticon: "🔥"}})
	mock.ExpectCall(add).ThenResult(&tg.Updates{})
	mock.ExpectCall(&tg.MessagesSendReactionRequest{Peer: &tg.InputPeerSelf{}, MsgID: 2}).ThenResult(&tg.Updates{})

	if _, err := c.SendReaction(ReactionArguments{Chat: "me", MessageID: 2, Emoji: " 🔥 "}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RemoveReaction(MessageRefArguments{Chat: "me", MessageID: 2}); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePoll(t *testing.T) {
	ok := CreatePollArguments{Question: "Lunch?", Options: []string{"Yes", "No"}}
	if err := validatePoll(ok); err != nil {
		t.Fatal(err)
	}
	bad := []CreatePollArguments{
		{Question: "", Options: []string{"a", "b"}},
		{Question: "Q", Options: []string{"a"}},
		{Question: "Q", Options: []string{"a", "a"}},
		{Question: "Q", Options: []string{"a", " "}},
		{Question: "Q", Options: []string{"a", "b"}, Quiz: true, Multiple: true},
		{Question: "Q", Options: []string{"a", "b"}, Quiz: true, CorrectOption: 2},
	}
	for i, a := range bad {
		if err := validatePoll(a); err == nil {
			t.Errorf("case %d must fail", i)
		}
	}
}

func TestCreateQuiz(t *testing.T) {
	c, mock := enabledMock(t, 20)
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.MessagesSendMediaRequest)
		if !ok {
			t.Fatalf("unexpected %T", b)
		}
		m, ok := r.Media.(*tg.InputMediaPoll)
		if !ok || !m.Poll.Quiz || len(m.Poll.Answers) != 3 || len(m.CorrectAnswers) != 1 || m.CorrectAnswers[0][0] != 1 {
			t.Fatalf("unexpected media %#v", r.Media)
		}
	}).ThenResult(&tg.UpdateShortSentMessage{ID: 77})

	rsp, err := c.CreatePoll(CreatePollArguments{Chat: "me", Question: "2+2?", Options: []string{"3", "4", "5"}, Quiz: true, CorrectOption: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[ActionResponse](t, rsp.Content[0].TextContent.Text); got.MessageID != 77 {
		t.Fatalf("%+v", got)
	}
}

func TestVotePoll(t *testing.T) {
	poll := func(multi, closed bool) *tg.MessageMediaPoll {
		return &tg.MessageMediaPoll{Poll: tg.Poll{MultipleChoice: multi, Closed: closed, Answers: []tg.PollAnswer{
			{Text: tg.TextWithEntities{Text: "a"}, Option: []byte("x")}, {Text: tg.TextWithEntities{Text: "b"}, Option: []byte("y")}}}}
	}
	msg := func(media tg.MessageMediaClass) *tg.Message { return &tg.Message{Media: media} }

	if _, err := pollOptions(msg(nil), []int{0}); err == nil {
		t.Error("not a poll")
	}
	if _, err := pollOptions(msg(poll(false, true)), []int{0}); err == nil {
		t.Error("closed poll")
	}
	if _, err := pollOptions(msg(poll(false, false)), []int{0, 1}); err == nil {
		t.Error("single-choice poll with two picks")
	}
	if _, err := pollOptions(msg(poll(true, false)), []int{2}); err == nil {
		t.Error("index out of range")
	}
	if got, err := pollOptions(msg(poll(true, false)), []int{1, 0}); err != nil || string(got[0]) != "y" || string(got[1]) != "x" {
		t.Errorf("%q %v", got, err)
	}

	c, mock := enabledMock(t, 20)
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: inIDs(8)}).ThenResult(selfMessage(8, false, poll(false, false)))
	mock.ExpectCall(&tg.MessagesSendVoteRequest{Peer: &tg.InputPeerSelf{}, MsgID: 8, Options: [][]byte{[]byte("y")}}).ThenResult(&tg.Updates{})
	if _, err := c.VotePoll(VotePollArguments{Chat: "me", MessageID: 8, Options: []int{1}}); err != nil {
		t.Fatal(err)
	}
}

func TestSendContactValidates(t *testing.T) {
	c, _ := enabledMock(t, 20)
	if _, err := c.SendContact(SendContactArguments{Chat: "me", Phone: "12", FirstName: "A"}); err == nil {
		t.Fatal("bad phone must fail before any request")
	}
	if _, err := c.SendContact(SendContactArguments{Chat: "me", Phone: "+380501234567"}); err == nil {
		t.Fatal("missing first name must fail")
	}
}

func TestSentMessageIDs(t *testing.T) {
	u := &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateMessageID{ID: 11, RandomID: 2}, &tg.UpdateMessageID{ID: 10, RandomID: 1}}}
	if got := sentMessageIDs(u, []int64{1, 2, 3}); got[0] != 10 || got[1] != 11 || got[2] != 0 {
		t.Fatal(got)
	}
}
