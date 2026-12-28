package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
)

func TestInteractionsDoNotRecoverInactiveSession(t *testing.T) {
	ctx := t.Context()

	store, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := store.SessionStore().Save(ctx, state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	entries := store.EntryStore()

	events := event.NewBroker("session", entries)
	defer events.Close()

	if err := events.Commit(ctx, "run", execution.EntryType, execution.Record{ID: "run", Status: execution.Running}); err != nil {
		t.Fatal(err)
	}

	if err := events.Commit(ctx, "run", interaction.NotifiedEntryType, interaction.Notification{Message: "First"}, interaction.Notification{Message: "Second"}); err != nil {
		t.Fatal(err)
	}

	if err := events.Commit(ctx, "run", interaction.RequestedEntryType, interaction.Request{ID: "stale"}); err != nil {
		t.Fatal(err)
	}

	h := harness.New(store)
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	interactions := service.NewInteractions(h, entries)

	current, err := interactions.Get(ctx, "session")
	if err != nil || len(current.Pending) != 0 || current.Latest == nil || current.Latest.Message != "Second" {
		t.Fatalf("interactions = %+v, %v", current, err)
	}

	if err := interactions.Respond(ctx, "session", "stale", interaction.Answer{Text: "yes"}); !errors.Is(err, interaction.ErrNotFound) {
		t.Fatalf("stale answer = %v", err)
	}

	if added, err := entries.List(ctx, "session", 4); err != nil || len(added) != 0 {
		t.Fatalf("interactions triggered recovery: %+v, %v", added, err)
	}

	if _, err := interactions.Get(ctx, "missing"); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("unknown session error = %v", err)
	}
}
