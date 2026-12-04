// Package eventbus carries messages between the modules of one account.
//
// Modules never import each other. They talk through the bus in two ways:
//
//   - events: a module publishes a fact ("a tool ran"); any number of
//     modules subscribe to it. The publisher does not know who listens.
//   - queries: a module asks a question that exactly one module answers
//     ("which chat is the alias boss?").
//
// Delivery is synchronous and in subscription order, so a tool call sees the
// effects of its events before it returns. A subscriber that panics is
// logged and skipped; it never breaks the publisher.
package eventbus

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/rs/zerolog/log"
)

// ErrNoHandler is returned by Ask when no module answers the query.
var ErrNoHandler = errors.New("eventbus: no handler for query")

// Bus is safe for concurrent use. The zero value is not usable: call New.
type Bus struct {
	mu       sync.RWMutex
	handlers map[reflect.Type][]func(context.Context, any)
	queries  map[reflect.Type]func(context.Context, any) (any, error)
}

// New returns an empty bus.
func New() *Bus {
	return &Bus{
		handlers: map[reflect.Type][]func(context.Context, any){},
		queries:  map[reflect.Type]func(context.Context, any) (any, error){},
	}
}

func typeOf[T any]() reflect.Type { return reflect.TypeOf((*T)(nil)).Elem() }

// Subscribe calls fn for every event of type E published on b.
func Subscribe[E any](b *Bus, fn func(context.Context, E)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := typeOf[E]()
	b.handlers[t] = append(b.handlers[t], func(ctx context.Context, e any) { fn(ctx, e.(E)) })
}

// Publish delivers e to the subscribers of its type. A nil bus drops it.
func Publish[E any](ctx context.Context, b *Bus, e E) {
	if b == nil {
		return
	}
	b.mu.RLock()
	hs := b.handlers[typeOf[E]()]
	b.mu.RUnlock()
	for _, h := range hs {
		deliver(ctx, h, e)
	}
}

func deliver(ctx context.Context, h func(context.Context, any), e any) {
	defer func() {
		if r := recover(); r != nil {
			log.Error().Str("event", fmt.Sprintf("%T", e)).Interface("panic", r).Msg("Event subscriber failed")
		}
	}()
	h(ctx, e)
}

// Handle makes fn the answer to queries of type Q. A query has one handler:
// registering a second one panics, since that is a wiring mistake.
func Handle[Q, R any](b *Bus, fn func(context.Context, Q) (R, error)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := typeOf[Q]()
	if _, dup := b.queries[t]; dup {
		panic(fmt.Sprintf("eventbus: query %s already has a handler", t))
	}
	b.queries[t] = func(ctx context.Context, q any) (any, error) { return fn(ctx, q.(Q)) }
}

// Ask runs the handler of q. It returns ErrNoHandler when no module answers,
// for example when the module is not part of this server.
func Ask[Q, R any](ctx context.Context, b *Bus, q Q) (R, error) {
	var zero R
	if b == nil {
		return zero, ErrNoHandler
	}
	b.mu.RLock()
	h := b.queries[typeOf[Q]()]
	b.mu.RUnlock()
	if h == nil {
		return zero, fmt.Errorf("%w %T", ErrNoHandler, q)
	}
	r, err := h(ctx, q)
	if err != nil {
		return zero, err
	}
	out, ok := r.(R)
	if !ok {
		return zero, fmt.Errorf("eventbus: query %T answered with %T, want %s", q, r, typeOf[R]())
	}
	return out, nil
}
