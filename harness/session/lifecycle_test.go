package session

import (
	"context"
	"errors"
	"testing"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session/state"
)

func TestExecutionRetainsStatusWhenCompletionCannotBeCommitted(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	entries := entry.NewMemoryStore()
	events := event.NewBroker("session", entries)
	interactions := interaction.NewBroker(ctx, "session", events)
	values := state.New(state.NewMemoryStore(), "session")
	registry := execution.NewRegistry()
	registry.Register("work", execution.Func(func(context.Context, execution.ExecuteParams) error {
		events.Close()

		return errors.New("work failed")
	}))

	opened, err := New(ctx, "session", values, entries, events, interactions, registry)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()

	current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := current.Wait(ctx); !errors.Is(err, event.ErrClosed) {
		t.Fatalf("finish error = %v", err)
	}

	for range 3 {
		loaded, err := opened.Execution(ctx, current.ID())
		if err != nil {
			t.Fatal(err)
		}

		if _, err := loaded.Status(); !errors.Is(err, event.ErrClosed) {
			t.Fatalf("lookup lost finish error = %v", err)
		}

		if _, err := current.Wait(ctx); !errors.Is(err, event.ErrClosed) {
			t.Fatalf("finish error changed = %v", err)
		}
	}

	if record := current.snapshot(); record.Status != execution.Running || record.Error != "" {
		t.Fatalf("uncommitted completion changed the execution: %+v", record)
	}
}
