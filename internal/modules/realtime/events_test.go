package realtime

import (
	"context"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestEventLogReadAndGaps(t *testing.T) {
	l := newEventLog(3)
	for i := 0; i < 5; i++ {
		l.add(Event{ChatID: int64(i % 2), MessageID: i})
	}
	// Seqs 1..5, ring keeps 3..5.
	rsp, _ := l.read(0, "", 0, 100)
	if !rsp.Gap || len(rsp.Events) != 3 || rsp.Events[0].Seq != 3 || rsp.LastSeq != 5 {
		t.Fatalf("overflow: %+v", rsp)
	}
	rsp, _ = l.read(2, l.boot, 0, 100)
	if rsp.Gap || len(rsp.Events) != 3 {
		t.Fatalf("no gap right after the oldest kept: %+v", rsp)
	}
	rsp, _ = l.read(3, l.boot, 1, 100)
	if len(rsp.Events) != 1 || rsp.Events[0].Seq != 4 {
		t.Fatalf("chat filter: %+v", rsp)
	}
	rsp, _ = l.read(2, l.boot, 0, 2)
	if len(rsp.Events) != 2 || rsp.LastSeq != 4 {
		t.Fatalf("limit must set last_seq to the last returned: %+v", rsp)
	}
	for _, bad := range []EventsResponse{first(l.read(1, "other", 0, 10)), first(l.read(9, l.boot, 0, 10))} {
		if !bad.Reset || !bad.Gap || len(bad.Events) != 0 || bad.LastSeq != 5 {
			t.Fatalf("reset: %+v", bad)
		}
	}
}

func first(r EventsResponse, _ <-chan struct{}) EventsResponse { return r }

func TestEventLogWait(t *testing.T) {
	l := newEventLog(10)
	l.add(Event{MessageID: 1})

	start := time.Now()
	rsp := l.wait(context.Background(), -1, "", 0, 10, 50*time.Millisecond)
	if len(rsp.Events) != 0 || time.Since(start) < 50*time.Millisecond {
		t.Fatalf("-1 must skip the backlog and wait: %+v", rsp)
	}

	go func() {
		time.Sleep(20 * time.Millisecond)
		l.add(Event{MessageID: 2})
	}()
	rsp = l.wait(context.Background(), 1, l.boot, 0, 10, 2*time.Second)
	if len(rsp.Events) != 1 || rsp.Events[0].MessageID != 2 {
		t.Fatalf("wake on add: %+v", rsp)
	}
}

func TestRecordMessage(t *testing.T) {
	c, _ := newMockClient(t)
	c.EnableEvents(10)
	ctx := context.Background()
	ann := &tg.User{ID: 7, AccessHash: 70, FirstName: "Ann"}
	ents := tg.Entities{
		Users:    map[int64]*tg.User{7: ann},
		Channels: map[int64]*tg.Channel{3: {ID: 3, Megagroup: true}, 4: {ID: 4, Broadcast: true}},
	}

	c.recordMessage(ctx, ents, &tg.Message{ID: 1, PeerID: &tg.PeerUser{UserID: 7}, Date: 1_700_000_000, Message: "secret"})
	c.recordMessage(ctx, ents, &tg.Message{ID: 2, PeerID: &tg.PeerChannel{ChannelID: 4}, Date: 1_700_000_000})
	c.recordMessage(ctx, ents, &tg.Message{ID: 3, PeerID: &tg.PeerChannel{ChannelID: 3}, FromID: &tg.PeerUser{UserID: 7}, Mentioned: true, Date: 1_700_000_000})
	c.recordMessage(ctx, ents, &tg.Message{ID: 4, PeerID: &tg.PeerChannel{ChannelID: 3}, FromID: &tg.PeerUser{UserID: 7}, Date: 1_700_000_000})
	c.recordMessage(ctx, ents, &tg.Message{ID: 5, PeerID: &tg.PeerChannel{ChannelID: 9}, Date: 1_700_000_000})

	rsp, _ := c.events.read(0, "", 0, 100)
	if len(rsp.Events) != 3 {
		t.Fatalf("want private + 2 supergroup events (no channel posts, no unknown channels): %+v", rsp.Events)
	}
	p := rsp.Events[0]
	if p.ChatType != "private" || !p.Addressed || p.SenderName != "Ann" || p.SenderID != 7 || p.Date != "2023-11-14T22:13:20Z" {
		t.Fatalf("private: %+v", p)
	}
	if g := rsp.Events[1]; g.ChatType != "supergroup" || !g.Addressed || g.ChatID != kernel.MarkedID(kernel.PeerKindChannel, 3) {
		t.Fatalf("mentioned: %+v", g)
	}
	if rsp.Events[2].Addressed {
		t.Fatal("a group message without mention is not addressed")
	}

	// Blocked chats are never recorded.
	c.SetChatAccess(nil, []string{"cht[2]"})
	c.recordMessage(ctx, ents, &tg.Message{ID: 6, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000})
	if rsp, _ := c.events.read(0, "", 0, 100); len(rsp.Events) != 3 {
		t.Fatal("blocked chat was recorded")
	}
}

func TestGetMessagesAfter(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.GetMessagesAfter(MessagesAfterArguments{Chat: "cht[2]", AfterID: -1}); err == nil {
		t.Fatal("negative after_id must fail")
	}
	msg := func(id int) tg.MessageClass {
		return &tg.Message{ID: id, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000, Message: "m"}
	}
	mock.ExpectCall(&tg.MessagesGetHistoryRequest{Peer: &tg.InputPeerChat{ChatID: 2}, OffsetID: 11, AddOffset: -3, Limit: 3, MinID: 10}).
		ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{msg(13), msg(12), msg(11)}})
	rsp, err := c.GetMessagesAfter(MessagesAfterArguments{Chat: "cht[2]", AfterID: 10, Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MessagesAfterResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Messages) != 3 || got.Messages[0].ID != 11 || got.NextAfterID != 13 || !got.HasMore {
		t.Fatalf("%+v", got)
	}
}

func TestWaitForEventsNeedsFlag(t *testing.T) {
	c, _ := newMockClient(t)
	if _, err := c.WaitForEvents(WaitEventsArguments{}); err == nil {
		t.Fatal("events off must fail")
	}
	for _, tool := range c.Tools() {
		if tool.Name == "tg_wait_for_events" {
			t.Fatal("tg_wait_for_events must only exist with TG_EVENTS=1")
		}
	}
}
