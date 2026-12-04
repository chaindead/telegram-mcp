package messaging

import (
	"context"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

func TestScopeOf(t *testing.T) {
	s := kernel.ScopeOf(SendArguments{Name: "chn[5:55]", Text: "hi", ReplyTo: 9})
	if s.Chat != "chn[5:55]" || len(s.MsgIDs) != 1 || s.MsgIDs[0] != 9 {
		t.Fatalf("send: %+v", s)
	}
	s = kernel.ScopeOf(ForwardArguments{FromChat: "a", MessageIDs: []int{1, 2}, To: "b"})
	if s.Chat != "" || len(s.Others) != 1 || s.Others[0] != "b" {
		t.Fatalf("forward: source chat must not count, destination must: %+v", s)
	}
	s = kernel.ScopeOf(kernel.TopicArguments{Chat: "x", TopicID: 4})
	if s.Chat != "x" || s.Topic != 4 {
		t.Fatalf("topic: %+v", s)
	}
}

func TestSplitTopicEntry(t *testing.T) {
	cases := []struct {
		in    string
		name  string
		topic int
		ok    bool
	}{
		{"Team chat#12", "Team chat", 12, true},
		{"chn[5:55]#3", "chn[5:55]", 3, true},
		{"Room #A", "", 0, false},
		{"#12", "", 0, false},
		{"chat#0", "", 0, false},
		{"plain", "", 0, false},
	}
	for _, cs := range cases {
		name, topic, ok := kernel.SplitTopicEntry(cs.in)
		if ok != cs.ok || name != cs.name || topic != cs.topic {
			t.Errorf("%q: got %q %d %v", cs.in, name, topic, ok)
		}
	}
}

func topicMsg(id int, hdr *tg.MessageReplyHeader) *tg.Message {
	m := &tg.Message{ID: id, PeerID: &tg.PeerChannel{ChannelID: 5}}
	if hdr != nil {
		m.SetReplyTo(hdr)
	}
	return m
}

func TestTopicScope(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess([]string{"chn[5:55]#12", "chn[6:66]"}, nil)
	ch := &tg.InputChannel{ChannelID: 5, AccessHash: 55}

	refused := func(args any) {
		t.Helper()
		if err := c.CheckTopicScope(args); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Fatalf("%T %+v: want refusal, got %v", args, args, err)
		}
	}
	allowed := func(args any) {
		t.Helper()
		if err := c.CheckTopicScope(args); err != nil {
			t.Fatalf("%T %+v: %v", args, args, err)
		}
	}

	allowed(kernel.TopicArguments{Chat: "chn[5:55]", TopicID: 12})
	refused(kernel.TopicArguments{Chat: "chn[5:55]", TopicID: 13})
	refused(SendArguments{Name: "chn[5:55]", Text: "no topic"})
	refused(ForwardArguments{FromChat: "chn[6:66]", MessageIDs: []int{1}, To: "chn[5:55]"})
	allowed(SendArguments{Name: "chn[6:66]", Text: "whole chat allowed"})
	allowed(ExportArguments{Chat: "chn[5:55]"}) // only reads the chat

	// Reply to a message in topic 12, to the topic's first message, and to
	// a message in another topic.
	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: ch, ID: kerneltest.InIDs(100)}).
		ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{
			topicMsg(100, &tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 99, ReplyToTopID: 12}),
		}})
	allowed(SendArguments{Name: "chn[5:55]", Text: "hi", ReplyTo: 100})

	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: ch, ID: kerneltest.InIDs(12)}).
		ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{
			&tg.MessageService{ID: 12, PeerID: &tg.PeerChannel{ChannelID: 5}, Action: &tg.MessageActionTopicCreate{Title: "t"}},
		}})
	allowed(SendArguments{Name: "chn[5:55]", Text: "hi", ReplyTo: 12})

	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: ch, ID: kerneltest.InIDs(200)}).
		ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{
			topicMsg(200, &tg.MessageReplyHeader{ForumTopic: true, ReplyToMsgID: 13}),
		}})
	refused(SendArguments{Name: "chn[5:55]", Text: "hi", ReplyTo: 200})

	// A message without a forum header is in General (topic 1).
	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: ch, ID: kerneltest.InIDs(300)}).
		ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{topicMsg(300, nil)}})
	refused(SendArguments{Name: "chn[5:55]", Text: "hi", ReplyTo: 300})

	// Chat-level checks: the limited forum passes, other chats are outside
	// the allow list.
	ctx := context.Background()
	if _, err := c.ResolveTarget(ctx, c.TestAPI, "chn[5:55]", kernel.TierWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResolveTarget(ctx, c.TestAPI, "chn[7:77]", kernel.TierWrite); err == nil {
		t.Fatal("chat outside the allow list must be refused")
	}
}

func TestTopicScopeRunsBeforeTool(t *testing.T) {
	c, _ := newMockClient(t)
	c.SetChatAccess([]string{"chn[5:55]#12"}, nil)

	ran := false
	tool := kernel.NewTool(c.Client, "tg_test_send", "", kernel.TierWrite, func(SendArguments) (*mcp.ToolResponse, error) {
		ran = true
		return nil, nil
	}).Handler.(func(SendArguments) (*mcp.ToolResponse, error))

	if _, err := tool(SendArguments{Name: "chn[5:55]", Text: "x"}); err == nil || ran {
		t.Fatalf("tool must not run: err=%v ran=%v", err, ran)
	}
}
