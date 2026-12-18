package entry_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/vitaliipsl/crappy/harness/entry"
)

func TestMemoryStoreAppendAndList(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()
	input := []entry.Entry{
		{
			ExecutionID: "execution-1",
			Type:        "user.message",
			Payload:     json.RawMessage(`{"text":"hello"}`),
		},
		{
			ExecutionID: "execution-1",
			Type:        "assistant.message",
			Payload:     json.RawMessage(`{"text":"hi"}`),
		},
	}

	appended, err := store.Append(t.Context(), "session-1", input...)
	if err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	if len(appended) != 2 {
		t.Fatalf("Append() returned %d entries, want 2", len(appended))
	}

	for i, entry := range appended {
		if entry.SessionID != "session-1" {
			t.Errorf("entry %d SessionID = %q, want %q", i, entry.SessionID, "session-1")
		}

		if entry.ID != uint64(i+1) {
			t.Errorf("entry %d ID = %d, want %d", i, entry.ID, i+1)
		}

		if entry.CreatedAt.IsZero() {
			t.Errorf("entry %d CreatedAt is zero", i)
		}
	}

	listed, err := store.List(t.Context(), "session-1", 1)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(listed) != 1 || listed[0].ID != 2 {
		t.Fatalf("List(after 1) = %#v, want ID 2", listed)
	}
}

func TestMemoryStoreListAtOrPastEnd(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()
	if _, err := store.Append(t.Context(), "session", entry.Entry{Type: "message"}); err != nil {
		t.Fatal(err)
	}

	for _, cursor := range []uint64{1, 2, math.MaxUint64} {
		entries, err := store.List(t.Context(), "session", cursor)
		if err != nil || len(entries) != 0 {
			t.Fatalf("List(after %d) = %+v, %v", cursor, entries, err)
		}
	}
}

func TestMemoryStoreKeepsSessionsSeparate(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()

	input := entry.Entry{Type: "compaction", Payload: json.RawMessage(`{}`)}
	if _, err := store.Append(t.Context(), "session-1", input); err != nil {
		t.Fatalf("Append(session-1) error = %v", err)
	}

	if _, err := store.Append(t.Context(), "session-2", input); err != nil {
		t.Fatalf("Append(session-2) error = %v", err)
	}

	for _, sessionID := range []string{"session-1", "session-2"} {
		entries, err := store.List(t.Context(), sessionID, 0)
		if err != nil {
			t.Fatalf("List(%s) error = %v", sessionID, err)
		}

		if len(entries) != 1 {
			t.Fatalf("List(%s) returned %d entries, want 1", sessionID, len(entries))
		}

		if entries[0].ID != 1 {
			t.Errorf("List(%s) ID = %d, want 1", sessionID, entries[0].ID)
		}
	}
}

func TestMemoryStoreOwnsPayloads(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()
	payload := json.RawMessage(`{"value":1}`)

	appended, err := store.Append(t.Context(), "session-1", entry.Entry{
		Type:    "value.changed",
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	payload[0] = '['
	appended[0].Payload[0] = '['

	listed, err := store.List(t.Context(), "session-1", 0)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if got, want := string(listed[0].Payload), `{"value":1}`; got != want {
		t.Fatalf("stored Payload = %s, want %s", got, want)
	}

	listed[0].Payload[0] = '['

	listedAgain, err := store.List(t.Context(), "session-1", 0)
	if err != nil {
		t.Fatalf("second List() error = %v", err)
	}

	if got, want := string(listedAgain[0].Payload), `{"value":1}`; got != want {
		t.Fatalf("stored Payload after List mutation = %s, want %s", got, want)
	}
}

func TestMemoryStoreHonorsCanceledContext(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := store.Append(ctx, "session-1", entry.Entry{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Append() error = %v, want context.Canceled", err)
	}

	if _, err := store.List(ctx, "session-1", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("List() error = %v, want context.Canceled", err)
	}

	if _, _, err := store.Latest(ctx, "session-1", "a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Latest() error = %v, want context.Canceled", err)
	}
}

func TestMemoryStoreConcurrentAppend(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()

	const count = 100

	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			_, err := store.Append(t.Context(), "session-1", entry.Entry{
				Type:    "test.entry",
				Payload: json.RawMessage(`{}`),
			})
			if err != nil {
				t.Errorf("Append() error = %v", err)
			}
		})
	}

	wg.Wait()

	entries, err := store.List(t.Context(), "session-1", 0)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(entries) != count {
		t.Fatalf("List() returned %d entries, want %d", len(entries), count)
	}

	for i, entry := range entries {
		if entry.ID != uint64(i+1) {
			t.Fatalf("entry %d ID = %d, want %d", i, entry.ID, i+1)
		}
	}
}

func TestMemoryStoreLatest(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()
	if _, err := store.Append(t.Context(), "session-1",
		entry.Entry{Type: "a", Payload: json.RawMessage(`1`)},
		entry.Entry{Type: "b", Payload: json.RawMessage(`2`)},
		entry.Entry{Type: "a", Payload: json.RawMessage(`3`)},
	); err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	latest, ok, err := store.Latest(t.Context(), "session-1", "a")
	if err != nil || !ok {
		t.Fatalf("Latest() = %v, %v, want entry", ok, err)
	}

	if latest.ID != 3 || string(latest.Payload) != `3` {
		t.Fatalf("Latest() = %#v, want entry 3", latest)
	}

	latest.Payload[0] = '9'

	again, ok, err := store.Latest(t.Context(), "session-1", "a")
	if err != nil || !ok || string(again.Payload) != "3" {
		t.Fatalf("Latest after result mutation = %+v, %v, %v", again, ok, err)
	}

	if _, ok, err := store.Latest(t.Context(), "session-1", "missing"); err != nil || ok {
		t.Fatalf("Latest(missing) = %v, %v, want not found", ok, err)
	}
}
