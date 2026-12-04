package realtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func incoming(chat int64, id int) Event {
	return Event{ChatType: "private", ChatID: chat, MessageID: id, SenderName: "Ann"}
}

func TestBurstTracking(t *testing.T) {
	b := newBurstTracker()
	now := time.Unix(1_700_000_000, 0)
	b.now = func() time.Time { return now }

	b.add(Event{ChatType: "private", ChatID: 1, Out: true}, "")
	b.add(Event{ChatType: "private", ChatID: 1, SenderBot: true}, "")
	b.add(Event{ChatType: "supergroup", ChatID: 1}, "")
	if p, _ := b.peek(0); len(p) != 0 {
		t.Fatalf("outgoing, bot and group messages must not count: %+v", p)
	}

	b.add(incoming(7, 11), "ann")
	now = now.Add(2 * time.Second)
	b.add(incoming(7, 10), "ann") // out of order
	b.add(incoming(8, 20), "")

	if p, _ := b.peek(7); len(p) != 1 || p[0].Count != 2 || p[0].LastMessageID != 11 {
		t.Fatalf("peek: %+v", p)
	}
	// Peek does not take.
	if p, _ := b.peek(0); len(p) != 2 {
		t.Fatalf("peek must not consume: %+v", p)
	}

	if got, soonest, _ := b.popSettled(0, 5*time.Second); got != nil || soonest != 5*time.Second {
		t.Fatalf("nothing settled yet: %v %v", got, soonest)
	}
	now = now.Add(5 * time.Second)
	got, _, _ := b.popSettled(7, 5*time.Second)
	if got == nil || got.FirstID != 10 || got.LastID != 11 || got.Count != 2 || got.Username != "ann" {
		t.Fatalf("settled: %+v", got)
	}
	if p, _ := b.peek(0); len(p) != 1 || p[0].ChatID != 8 {
		t.Fatalf("the other chat stays pending: %+v", p)
	}
}

func TestWaitSettledWakesUp(t *testing.T) {
	b := newBurstTracker()
	go func() {
		time.Sleep(20 * time.Millisecond)
		b.add(incoming(7, 1), "")
	}()
	start := time.Now()
	got := b.waitSettled(context.Background(), 0, 50*time.Millisecond, 2*time.Second)
	if got == nil || got.ChatID != 7 || time.Since(start) < 70*time.Millisecond {
		t.Fatalf("%+v after %s", got, time.Since(start))
	}
	if b.waitSettled(context.Background(), 0, time.Millisecond, 30*time.Millisecond) != nil {
		t.Fatal("empty tracker must time out")
	}
}

func TestIncomingFeedWritesSettledBursts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "feed.jsonl")
	b := newBurstTracker()
	f := &incomingFeed{path: path}
	if err := f.start(b, 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	b.add(incoming(7, 5), "ann")
	deadline := time.Now().Add(2 * time.Second)
	for f.status().Written == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !f.stop() || f.stop() {
		t.Fatal("stop must report running once")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var line feedLine
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &line); err != nil || line.ChatID != 7 || line.LastMessageID != 5 {
		t.Fatalf("%s %v", data, err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0600 {
		t.Fatalf("feed file mode %v", fi.Mode())
	}
	if st := f.status(); st.Enabled || !strings.Contains(st.WatchCommand, "feed.jsonl") {
		t.Fatalf("%+v", st)
	}
}

func TestBurstToolsNeedEvents(t *testing.T) {
	c, _ := newMockClient(t)
	if _, err := c.WaitForSettledMessage(WaitSettledArguments{}); err == nil {
		t.Fatal("events off must fail")
	}
	if _, err := c.EnableIncomingFeed(EnableFeedArguments{}); err == nil {
		t.Fatal("events off must fail")
	}
}
