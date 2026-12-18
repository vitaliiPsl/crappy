package event_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
)

func TestBrokerEmitReachesEverySubscriber(t *testing.T) {
	t.Parallel()

	broker := event.NewBroker("session-1", entry.NewMemoryStore())

	first, err := broker.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatalf("first Subscribe() error = %v", err)
	}

	t.Cleanup(first.Close)

	second, err := broker.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatalf("second Subscribe() error = %v", err)
	}

	t.Cleanup(second.Close)

	if err := broker.Emit(t.Context(), "execution-1", "test.event", map[string]int{"value": 1}); err != nil {
		t.Fatalf("Emit() error = %v", err)
	}

	for _, subscription := range []event.Subscription{first, second} {
		got := receiveEvent(t, subscription)
		if got.SessionID != "session-1" {
			t.Fatalf("SessionID = %q, want session-1", got.SessionID)
		}

		if got.EntryID != 0 || got.ExecutionID != "execution-1" || got.Type != "test.event" {
			t.Fatalf("event = %#v, want transient test.event", got)
		}

		if string(got.Payload) != `{"value":1}` {
			t.Fatalf("Payload = %s, want encoded value", got.Payload)
		}

		got.Payload[0] = '['
	}
}

func TestBrokerCommitAppendsAndEmits(t *testing.T) {
	t.Parallel()

	entries := entry.NewMemoryStore()
	broker := event.NewBroker("session-1", entries)

	subscription, err := broker.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}

	t.Cleanup(subscription.Close)

	if err := broker.Commit(t.Context(), "execution-1", "test.entry", map[string]int{"value": 1}); err != nil {
		t.Fatalf("Commit() error = %v", err)
	}

	got := receiveEvent(t, subscription)
	if got.EntryID != 1 || got.SessionID != "session-1" || got.ExecutionID != "execution-1" {
		t.Fatalf("event = %#v, want durable entry 1", got)
	}

	stored, err := entries.List(t.Context(), "session-1", 0)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(stored) != 1 || stored[0].Type != "test.entry" || string(stored[0].Payload) != `{"value":1}` {
		t.Fatalf("entries = %#v, want published entry", stored)
	}
}

func TestBrokerRejectsUnencodableBatch(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()

	broker := event.NewBroker("session", store)
	defer broker.Close()

	err := broker.Commit(t.Context(), "execution", "test.entry", 1, func() {})

	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) {
		t.Fatalf("Commit() = %v, want unsupported type", err)
	}

	stored, err := store.List(t.Context(), "session", 0)
	if err != nil || len(stored) != 0 {
		t.Fatalf("List() = %+v, %v, want empty history", stored, err)
	}
}

func TestBrokerSubscribeReplaysEntries(t *testing.T) {
	t.Parallel()

	entries := entry.NewMemoryStore()

	appended, err := entries.Append(t.Context(), "session-1", entry.Entry{
		Type:    "test.entry",
		Payload: json.RawMessage(`{"value":1}`),
	})
	if err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	broker := event.NewBroker("session-1", entries)

	subscription, err := broker.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}

	t.Cleanup(subscription.Close)

	got := receiveEvent(t, subscription)
	if got.EntryID != appended[0].ID || got.Type != appended[0].Type {
		t.Fatalf("event = %#v, want entry %#v", got, appended[0])
	}
}

func TestBrokerSubscribeDeliversOverlappingCommitsOnce(t *testing.T) {
	t.Parallel()

	store := &replayStore{Store: entry.NewMemoryStore()}

	broker := event.NewBroker("session", store)
	defer broker.Close()

	commit := func(values ...any) {
		t.Helper()

		if err := broker.Commit(t.Context(), "execution", "test.entry", values...); err != nil {
			t.Fatal(err)
		}
	}

	commit(1)

	store.beforeSnapshot = func() { commit(2) }
	store.afterSnapshot = func() { commit(3, 4) }

	subscription, err := broker.Subscribe(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}

	commit(5)

	for id := uint64(2); id <= 5; id++ {
		if got := receiveEvent(t, subscription); got.EntryID != id {
			t.Fatalf("entry ID = %d, want %d", got.EntryID, id)
		}
	}
}

func TestBrokerCloseStopsSubscribers(t *testing.T) {
	t.Parallel()

	broker := event.NewBroker("session-1", entry.NewMemoryStore())

	subscription, err := broker.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}

	broker.Close()
	broker.Close()

	select {
	case <-subscription.Done():
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for subscription to stop")
	}

	if err := subscription.Err(); !errors.Is(err, event.ErrClosed) {
		t.Fatalf("subscription Err() = %v, want ErrClosed", err)
	}
}

func TestBrokerRejectsUseAfterClose(t *testing.T) {
	t.Parallel()

	entries := entry.NewMemoryStore()
	broker := event.NewBroker("session-1", entries)
	broker.Close()

	if _, err := broker.Subscribe(t.Context(), 0); !errors.Is(err, event.ErrClosed) {
		t.Fatalf("Subscribe() error = %v, want ErrClosed", err)
	}

	if err := broker.Emit(t.Context(), "execution-1", "test.event", 1); !errors.Is(err, event.ErrClosed) {
		t.Fatalf("Emit() error = %v, want ErrClosed", err)
	}

	if err := broker.Commit(t.Context(), "execution-1", "test.entry", 1); !errors.Is(err, event.ErrClosed) {
		t.Fatalf("Commit() error = %v, want ErrClosed", err)
	}

	stored, err := entries.List(t.Context(), "session-1", 0)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(stored) != 0 {
		t.Fatalf("entries = %#v, want none", stored)
	}
}

type replayStore struct {
	entry.Store
	beforeSnapshot func()
	afterSnapshot  func()
}

func (s *replayStore) List(ctx context.Context, sessionID string, afterID uint64) ([]entry.Entry, error) {
	s.beforeSnapshot()
	entries, err := s.Store.List(ctx, sessionID, afterID)
	s.afterSnapshot()

	return entries, err
}
