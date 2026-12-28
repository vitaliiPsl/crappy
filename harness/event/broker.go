package event

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/vitaliipsl/crappy/harness/entry"
)

var (
	ErrClosed = errors.New("event broker is closed")

	_ Broker = (*Broadcaster)(nil)
)

type Broker interface {
	Publisher
	Subscribe(ctx context.Context, afterID uint64) (Subscription, error)
	Close()
}

type Broadcaster struct {
	sessionID string
	entries   entry.Store

	commitMu sync.Mutex

	mu          sync.Mutex
	subscribers []Subscriber
	streams     map[*Stream]struct{}
	closed      bool
}

func NewBroker(sessionID string, entries entry.Store, subscribers ...Subscriber) *Broadcaster {
	return &Broadcaster{
		sessionID:   sessionID,
		entries:     entries,
		subscribers: slices.Clone(subscribers),
		streams:     make(map[*Stream]struct{}),
	}
}

func (b *Broadcaster) Subscribe(ctx context.Context, afterID uint64) (Subscription, error) {
	stream, err := b.register(ctx)
	if err != nil {
		return nil, err
	}

	entries, err := b.entries.List(ctx, b.sessionID, afterID)
	if err != nil {
		stream.Close()

		return nil, err
	}

	stream.Start(afterID, entries)

	if err := stream.Err(); err != nil {
		return nil, err
	}

	return stream, nil
}

func (b *Broadcaster) Emit(ctx context.Context, executionID, eventType string, payload any) error {
	if b.isClosed() {
		return ErrClosed
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	encoded, err := encodePayload(eventType, payload)
	if err != nil {
		return err
	}

	b.publish(Event{
		SessionID:   b.sessionID,
		ExecutionID: executionID,
		Type:        eventType,
		Payload:     encoded,
	})

	return nil
}

func (b *Broadcaster) Commit(ctx context.Context, executionID, entryType string, payloads ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if len(payloads) == 0 {
		return nil
	}

	batch := make([]entry.Entry, len(payloads))
	for i, payload := range payloads {
		encoded, err := encodePayload(entryType, payload)
		if err != nil {
			return err
		}

		batch[i] = entry.Entry{
			SessionID:   b.sessionID,
			ExecutionID: executionID,
			Type:        entryType,
			Payload:     encoded,
		}
	}

	b.commitMu.Lock()
	defer b.commitMu.Unlock()

	if b.isClosed() {
		return ErrClosed
	}

	appended, err := b.entries.Append(ctx, b.sessionID, batch...)
	if err != nil {
		return err
	}

	if len(appended) != len(batch) {
		return fmt.Errorf("append %s entries: got %d entries for %d payloads", entryType, len(appended), len(batch))
	}

	for _, stored := range appended {
		b.publish(FromEntry(stored))
	}

	return nil
}

func (b *Broadcaster) Close() {
	b.commitMu.Lock()
	defer b.commitMu.Unlock()

	b.mu.Lock()
	defer b.mu.Unlock()

	b.closed = true
	b.subscribers = nil

	for stream := range b.streams {
		stream.stop(ErrClosed)
	}

	clear(b.streams)
}

func (b *Broadcaster) register(ctx context.Context) (*Stream, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil, ErrClosed
	}

	stream := NewSubscription(ctx)
	b.streams[stream] = struct{}{}

	context.AfterFunc(stream.ctx, func() {
		b.mu.Lock()
		defer b.mu.Unlock()

		delete(b.streams, stream)
	})

	return stream, nil
}

func (b *Broadcaster) publish(event Event) {
	b.mu.Lock()

	subscribers := b.subscribers
	for stream := range b.streams {
		stream.Publish(event)
	}

	b.mu.Unlock()

	for _, subscriber := range subscribers {
		subscriber(event.clone())
	}
}

func (b *Broadcaster) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.closed
}
