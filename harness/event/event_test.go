package event_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
)

func TestFromEntry(t *testing.T) {
	t.Parallel()

	payload := json.RawMessage(`{"value":1}`)
	stored := entry.Entry{
		ID:          7,
		SessionID:   "session-1",
		ExecutionID: "execution-1",
		Type:        "test.entry",
		Payload:     payload,
		CreatedAt:   time.Now().UTC(),
	}

	got := event.FromEntry(stored)
	payload[0] = '['

	want := event.Event{
		EntryID:     7,
		SessionID:   "session-1",
		ExecutionID: "execution-1",
		Type:        "test.entry",
		Payload:     json.RawMessage(`{"value":1}`),
		CreatedAt:   stored.CreatedAt,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("event.FromEntry() = %#v, want %#v", got, want)
	}
}

func TestTransientEventOmitsDurableFields(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(event.Event{
		SessionID: "session-1",
		Type:      "test.transient",
		Payload:   json.RawMessage(`{"type":"text","text":{"text":"hi"}}`),
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if _, ok := fields["entry_id"]; ok {
		t.Fatalf("encoded transient event contains entry_id: %s", encoded)
	}

	if _, ok := fields["created_at"]; ok {
		t.Fatalf("encoded transient event contains created_at: %s", encoded)
	}
}
