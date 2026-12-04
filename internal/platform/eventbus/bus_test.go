package eventbus

import (
	"context"
	"errors"
	"testing"
)

type ping struct{ N int }
type pong struct{ N int }
type double struct{ N int }

func TestPublishReachesEverySubscriberInOrder(t *testing.T) {
	b := New()
	var got []int
	Subscribe(b, func(_ context.Context, p ping) { got = append(got, p.N) })
	Subscribe(b, func(_ context.Context, p ping) { got = append(got, p.N*10) })
	Subscribe(b, func(_ context.Context, p pong) { t.Fatal("pong subscriber got a ping") })

	Publish(context.Background(), b, ping{N: 2})
	if len(got) != 2 || got[0] != 2 || got[1] != 20 {
		t.Fatalf("got %v", got)
	}
}

func TestPanickingSubscriberDoesNotStopOthers(t *testing.T) {
	b := New()
	reached := false
	Subscribe(b, func(context.Context, ping) { panic("boom") })
	Subscribe(b, func(context.Context, ping) { reached = true })
	Publish(context.Background(), b, ping{})
	if !reached {
		t.Fatal("second subscriber skipped")
	}
}

func TestAsk(t *testing.T) {
	b := New()
	ctx := context.Background()
	if _, err := Ask[double, int](ctx, b, double{N: 2}); !errors.Is(err, ErrNoHandler) {
		t.Fatalf("want ErrNoHandler, got %v", err)
	}
	Handle(b, func(_ context.Context, q double) (int, error) { return q.N * 2, nil })
	if n, err := Ask[double, int](ctx, b, double{N: 21}); err != nil || n != 42 {
		t.Fatalf("got %d, %v", n, err)
	}
	if _, err := Ask[double, string](ctx, b, double{N: 1}); err == nil {
		t.Fatal("wrong answer type must fail")
	}

	defer func() {
		if recover() == nil {
			t.Fatal("second handler must panic")
		}
	}()
	Handle(b, func(context.Context, double) (int, error) { return 0, nil })
}

func TestNilBus(t *testing.T) {
	Publish(context.Background(), nil, ping{})
	if _, err := Ask[double, int](context.Background(), nil, double{}); !errors.Is(err, ErrNoHandler) {
		t.Fatal(err)
	}
}
