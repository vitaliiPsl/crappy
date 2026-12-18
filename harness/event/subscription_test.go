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

func TestSubscriptionReplaysEntriesBeforeLiveEvents(t *testing.T) {
	t.Parallel()

	subscription := event.NewSubscription(t.Context())
	t.Cleanup(subscription.Close)

	stored := entry.Entry{ID: 1, SessionID: "session-1"}

	if !subscription.Publish(event.Event{Type: "test.transient", Payload: json.RawMessage(`"during replay"`)}) {
		t.Fatal("Publish() closed subscription for transient event")
	}

	if !subscription.Publish(event.FromEntry(stored)) {
		t.Fatal("Publish() closed subscription for durable event")
	}

	subscription.Start(0, []entry.Entry{stored})

	if !subscription.Publish(event.Event{Type: "test.transient", Payload: json.RawMessage(`"live"`)}) {
		t.Fatal("Publish() closed subscription for live event")
	}

	first := receiveEvent(t, subscription)
	if first.EntryID != 1 {
		t.Fatalf("first event = %#v, want entry 1", first)
	}

	second := receiveEvent(t, subscription)
	if second.EntryID != 0 || string(second.Payload) != `"live"` {
		t.Fatalf("second event = %#v, want live event", second)
	}
}

func TestSubscriptionClose(t *testing.T) {
	t.Parallel()

	subscription := event.NewSubscription(t.Context())

	subscription.Close()
	subscription.Close()

	select {
	case _, ok := <-subscription.Events():
		if ok {
			t.Fatal("Events() remained open after Close()")
		}
	case <-time.After(time.Second):
		t.Fatal("Events() did not close")
	}

	if err := subscription.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}
}

func TestSubscriptionOverflow(t *testing.T) {
	t.Parallel()

	const capacity = 64

	subscription := event.NewSubscription(t.Context())
	for id := uint64(1); id <= capacity; id++ {
		if !subscription.Publish(event.Event{EntryID: id}) {
			t.Fatalf("Publish(entry %d) closed subscription", id)
		}
	}

	subscription.Start(0, []entry.Entry{{ID: 1}})

	if !subscription.Publish(event.Event{Type: "test.transient"}) {
		t.Fatal("transient event closed a slow subscription")
	}

	if subscription.Publish(event.Event{EntryID: capacity + 1}) {
		t.Fatal("Publish() kept lagging subscription open")
	}

	subscription.Close()

	if !errors.Is(subscription.Err(), event.ErrSubscriptionLagged) {
		t.Fatalf("Err() = %v, want ErrSubscriptionLagged", subscription.Err())
	}
}

func TestSubscriptionCancellationDuringReplay(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	subscription := event.NewSubscription(ctx)
	subscription.Start(0, []entry.Entry{{ID: 1}, {ID: 2}})
	receiveEvent(t, subscription)
	cancel()

	select {
	case <-subscription.Done():
	case <-time.After(time.Second):
		t.Fatal("subscription blocked on replay after cancellation")
	}

	if subscription.Publish(event.Event{EntryID: 3}) || subscription.Err() != nil {
		t.Fatalf("expected a closed subscription without error, got %v", subscription.Err())
	}
}

func receiveEvent(t *testing.T, subscription event.Subscription) event.Event {
	t.Helper()

	select {
	case value, ok := <-subscription.Events():
		if !ok {
			t.Fatalf("subscription closed: %v", subscription.Err())
		}

		return value
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for subscription event")

		return event.Event{}
	}
}
