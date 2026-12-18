package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session"
)

func TestSessionOwnsExecutionInteractions(t *testing.T) {
	t.Parallel()

	for _, action := range []string{"answer", "cancel", "close"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()

			executor := execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
				if string(params.Input) == `"next"` {
					return nil
				}

				answer, err := params.Interactions.Ask(ctx, params.ExecutionID, interaction.Question{Text: "Which deadline?"})
				if err == nil && answer.Text != "Friday" {
					return fmt.Errorf("unexpected answer: %+v", answer)
				}

				return err
			})
			opened := newExecutorSession(t.Context(), t, "session", entry.NewMemoryStore(), "work", executor)

			subscription, err := opened.Subscribe(t.Context(), 0)
			if err != nil {
				t.Fatal(err)
			}
			defer subscription.Close()

			current, err := opened.Execute(t.Context(), execution.NewRequest("work", "question"))
			if err != nil {
				t.Fatal(err)
			}

			var request interaction.Request
			for request.ID == "" {
				value := receiveEvent(t, subscription)
				if value.Type == interaction.RequestedEntryType {
					if err := json.Unmarshal(value.Payload, &request); err != nil {
						t.Fatal(err)
					}
				}
			}

			if request.SessionID != opened.ID() || request.ExecutionID != current.ID() {
				t.Fatalf("incorrect interaction scope: %+v", request)
			}

			next, err := opened.Execute(t.Context(), execution.NewRequest("work", "next"))
			if err != nil {
				t.Fatal(err)
			}

			want := execution.Completed
			switch action {
			case "answer":
				if err := opened.Respond(t.Context(), request.ID, interaction.Answer{Text: "Friday"}); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				want = execution.Cancelled

				if err := opened.Cancel(t.Context(), current.ID()); err != nil {
					t.Fatal(err)
				}
			case "close":
				want = execution.Interrupted

				opened.Close()
			}

			waitExecution(t, current)

			if status, err := current.Status(); err != nil || status != want {
				t.Fatalf("status = %s, %v; want %s", status, err, want)
			}

			if action != "close" {
				waitExecution(t, next)

				if requests, err := opened.PendingPrompts(t.Context()); err != nil || len(requests) != 0 {
					t.Fatalf("pending interactions = %+v, %v", requests, err)
				}
			}
		})
	}
}

func TestExecuteRecordsEachExecutionSeparately(t *testing.T) {
	t.Parallel()

	executor := execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		return params.Events.Commit(ctx, params.ExecutionID, "work.output", params.Input)
	})
	opened := newExecutorSession(t.Context(), t, "session-1", entry.NewMemoryStore(), "work", executor)

	var ids []string

	for _, input := range []string{"first", "second"} {
		current, err := opened.Execute(t.Context(), execution.NewRequest("work", input))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}

		waitExecution(t, current)

		ids = append(ids, current.ID())
	}

	entries, err := opened.Entries(t.Context(), 0)
	if err != nil || len(entries) != 8 {
		t.Fatalf("Entries() = %+v, error = %v, want four per execution", entries, err)
	}

	wantTypes := []string{execution.EntryType, execution.EntryType, "work.output", execution.EntryType}

	wantStatuses := []execution.Status{execution.Queued, execution.Running, "", execution.Completed}
	for i, value := range entries {
		if value.Type != wantTypes[i%4] || value.ExecutionID != ids[i/4] {
			t.Fatalf("entry %d = %+v, want %s from %s", i, value, wantTypes[i%4], ids[i/4])
		}

		if value.Type == execution.EntryType {
			var saved execution.Record
			if err := json.Unmarshal(value.Payload, &saved); err != nil {
				t.Fatal(err)
			}

			wantInput := []string{`"first"`, `"second"`}[i/4]
			if saved.ID != ids[i/4] || saved.Executor != "work" || string(saved.Input) != wantInput || saved.Status != wantStatuses[i%4] || saved.Error != "" {
				t.Fatalf("execution revision %d lost state: %+v", i, saved)
			}
		}
	}
}

func TestExecutionFinishSeparatesWorkFailuresFromWaitErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		err     error
		status  execution.Status
		failure string
	}{
		{name: "completed", status: execution.Completed},
		{name: "failed", err: errors.New("work failed"), status: execution.Failed, failure: "work failed"},
		{name: "cancelled", err: context.Canceled, status: execution.Cancelled},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			executor := execution.Func(func(context.Context, execution.ExecuteParams) error {
				return test.err
			})

			opened := newExecutorSession(ctx, t, "session", entry.NewMemoryStore(), "work", executor)

			current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
			if err != nil {
				t.Fatal(err)
			}

			status, err := current.Wait(ctx)
			if err != nil || status != test.status {
				t.Fatalf("execution status = %q, wait error = %v", status, err)
			}

			loaded, err := current.Status()
			if err != nil || loaded != status {
				t.Fatalf("execution status = %q, error = %v; want %q", loaded, err, status)
			}

			entries, err := opened.Entries(ctx, 0)
			if err != nil {
				t.Fatal(err)
			}

			last := entries[len(entries)-1]
			if last.ExecutionID != current.ID() || last.Type != execution.EntryType {
				t.Fatalf("last entry = %#v, want finished execution %q", last, current.ID())
			}

			var finished execution.Record
			if err := json.Unmarshal(last.Payload, &finished); err != nil {
				t.Fatal(err)
			}

			if finished.Status != status || finished.Error != test.failure {
				t.Fatalf("persisted finish = %+v; want status %q and failure %q", finished, status, test.failure)
			}
		})
	}
}

func TestExecutionCompletesWhenExecutorSucceedsAfterCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	started := make(chan struct{})
	executor := execution.Func(func(ctx context.Context, _ execution.ExecuteParams) error {
		close(started)
		<-ctx.Done()

		return nil
	})
	opened := newExecutorSession(ctx, t, "session", entry.NewMemoryStore(), "work", executor)

	current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if err := opened.Cancel(ctx, current.ID()); err != nil {
		t.Fatal(err)
	}

	if status, err := current.Wait(ctx); err != nil || status != execution.Completed {
		t.Fatalf("Wait() = %q, %v, want completed", status, err)
	}
}

func TestExecutorCannotChangeRecordedInput(t *testing.T) {
	t.Parallel()

	executor := execution.Func(func(_ context.Context, params execution.ExecuteParams) error {
		params.Input[0] = '2'

		return nil
	})
	opened := newExecutorSession(t.Context(), t, "session", entry.NewMemoryStore(), "work", executor)

	current, err := opened.Execute(t.Context(), execution.NewRequest("work", 1))
	if err != nil {
		t.Fatal(err)
	}

	if status, err := current.Wait(t.Context()); err != nil || status != execution.Completed {
		t.Fatalf("Wait() = %q, %v", status, err)
	}

	entries, err := opened.Entries(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}

	var finished execution.Record
	if err := json.Unmarshal(entries[len(entries)-1].Payload, &finished); err != nil {
		t.Fatal(err)
	}

	if string(finished.Input) != "1" {
		t.Fatalf("recorded input = %s, want 1", finished.Input)
	}
}

func TestCancelActiveExecution(t *testing.T) {
	t.Parallel()

	executor := newBlockingExecutor()
	opened := newExecutorSession(t.Context(), t, "session-1", entry.NewMemoryStore(), "work", executor)

	current, err := opened.Execute(t.Context(), execution.NewRequest("work", nil))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	<-executor.started

	if err := opened.Cancel(t.Context(), "other-execution"); !errors.Is(err, session.ErrExecutionNotActive) {
		t.Fatalf("Cancel(other) error = %v, want ErrExecutionNotActive", err)
	}

	if err := opened.Cancel(t.Context(), current.ID()); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}

	waitExecution(t, current)

	entries, err := opened.Entries(t.Context(), 0)
	if err != nil {
		t.Fatalf("Entries() error = %v", err)
	}

	var finished execution.Record
	if err := json.Unmarshal(entries[len(entries)-1].Payload, &finished); err != nil {
		t.Fatalf("decode finished execution: %v", err)
	}

	if got, want := finished.Status, execution.Cancelled; got != want {
		t.Fatalf("execution status = %q, want %q", got, want)
	}

	if err := opened.Cancel(t.Context(), current.ID()); !errors.Is(err, session.ErrExecutionNotActive) {
		t.Fatalf("Cancel(completed) error = %v, want ErrExecutionNotActive", err)
	}
}

func TestSessionLifetimeInterruptsActiveExecution(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	executor := newBlockingExecutor()
	opened := newExecutorSession(ctx, t, "session-1", entry.NewMemoryStore(), "work", executor)

	current, err := opened.Execute(t.Context(), execution.NewRequest("work", nil))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	<-executor.started
	cancel()
	waitExecution(t, current)

	if status, err := current.Wait(t.Context()); err != nil || status != execution.Interrupted {
		t.Fatalf("interrupted execution = %q, %v", status, err)
	}

	entries, err := opened.Entries(t.Context(), 0)
	if err != nil {
		t.Fatalf("Entries() error = %v", err)
	}

	var finished execution.Record
	if err := json.Unmarshal(entries[len(entries)-1].Payload, &finished); err != nil {
		t.Fatalf("decode finished execution: %v", err)
	}

	if finished.Status != execution.Interrupted {
		t.Fatalf("execution status = %q, want %q", finished.Status, execution.Interrupted)
	}
}

func TestFunctionExecutionUsesSessionLifetimeAndDetachedInput(t *testing.T) {
	t.Parallel()

	started := make(chan execution.ExecuteParams, 1)
	release := make(chan struct{})
	store := entry.NewMemoryStore()

	executor := execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		started <- params

		<-release

		return params.Events.Commit(ctx, params.ExecutionID, "function.output", params.Input)
	})

	opened := newExecutorSession(t.Context(), t, "session-1", store, "function", executor)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	input := map[string]int{"value": 1}

	current, err := opened.Execute(ctx, execution.NewRequest("function", input))
	if err != nil {
		t.Fatal(err)
	}

	params := <-started
	if params.SessionID != opened.ID() || params.ExecutionID != current.ID() || params.Entries != store {
		t.Fatalf("executor parameters = %+v", params)
	}

	if current.ID() == "" {
		t.Fatal("submission returned an empty execution ID")
	}

	input["value"] = 2

	cancel()
	close(release)
	waitExecution(t, current)

	entries, err := opened.Entries(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 4 || string(entries[2].Payload) != `{"value":1}` {
		t.Fatalf("function journal = %+v", entries)
	}

	var queuedEntry execution.Record
	if err := json.Unmarshal(entries[0].Payload, &queuedEntry); err != nil {
		t.Fatal(err)
	}

	var startedEntry execution.Record
	if err := json.Unmarshal(entries[1].Payload, &startedEntry); err != nil {
		t.Fatal(err)
	}

	if string(queuedEntry.Input) != `{"value":1}` || entries[1].CreatedAt.IsZero() {
		t.Fatalf("mutated request = %+v", startedEntry)
	}

	var finished execution.Record
	if err := json.Unmarshal(entries[3].Payload, &finished); err != nil {
		t.Fatal(err)
	}

	if finished.Status != execution.Completed {
		t.Fatalf("client cancellation affected invocation: %+v", finished)
	}
}

func TestExecuteValidatesBeforeRecording(t *testing.T) {
	t.Parallel()

	executor := execution.Func(func(context.Context, execution.ExecuteParams) error {
		t.Error("invalid request reached executor")

		return nil
	})

	opened := newExecutorSession(t.Context(), t, "session-1", entry.NewMemoryStore(), "work", executor)

	for _, request := range []execution.Request{
		{},
		{Executor: "missing"},
		{Executor: "work", Input: json.RawMessage(`invalid`)},
		{Executor: "work", Input: make(chan int)},
	} {
		if _, err := opened.Execute(t.Context(), request); err == nil {
			t.Fatal("invalid request was accepted")
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := opened.Execute(ctx, execution.NewRequest("work", nil)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled submission = %v", err)
	}

	entries, err := opened.Entries(t.Context(), 0)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid request persisted: %+v, %v", entries, err)
	}
}

func TestExecutionWaitReturnsDurableStatusToIndependentClients(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	release := make(chan struct{})
	executor := execution.Func(func(ctx context.Context, _ execution.ExecuteParams) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	opened := newExecutorSession(ctx, t, "session-1", entry.NewMemoryStore(), "work", executor)
	defer opened.Close()

	current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
	if err != nil {
		t.Fatal(err)
	}

	attached, err := opened.Execution(ctx, current.ID())
	if err != nil || attached != current {
		t.Fatalf("live attachment = %v, %v", attached, err)
	}

	active, err := current.Status()
	if err != nil || active != execution.Running {
		t.Fatalf("running execution status = %q, %v", active, err)
	}

	clientCtx, disconnect := context.WithCancel(ctx)
	disconnect()

	if _, err := current.Wait(clientCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait = %v", err)
	}

	select {
	case <-current.Done():
		t.Fatal("client disconnection completed the execution")
	default:
	}

	var clients sync.WaitGroup
	for range 16 {
		clients.Go(func() {
			if _, err := current.Status(); err != nil {
				t.Errorf("client execution status: %v", err)
			}

			if status, err := attached.Wait(ctx); err != nil || status != execution.Completed {
				t.Errorf("client status = %q, %v", status, err)
			}
		})
	}

	close(release)
	clients.Wait()

	status, err := current.Wait(ctx)
	if err != nil || status != execution.Completed {
		t.Fatalf("status = %q, %v", status, err)
	}

	entries, err := opened.Entries(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}

	var stored execution.Record
	if err := json.Unmarshal(entries[len(entries)-1].Payload, &stored); err != nil {
		t.Fatal(err)
	}

	if stored.Status != status || entries[len(entries)-1].CreatedAt.IsZero() {
		t.Fatalf("persisted finish = %+v; want status %q and completion time", stored, status)
	}

	loaded, err := opened.Execution(ctx, current.ID())
	if err != nil {
		t.Fatal(err)
	}

	if restored, err := loaded.Status(); err != nil || restored != status {
		t.Fatalf("persisted execution status = %q, %v", restored, err)
	}
}

func TestExecutionLookupDoesNotRetryPersistence(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	store := newFinishFailingStore(errors.New("storage unavailable"))
	store.failing.Store(true)

	var calls atomic.Int32

	executor := execution.Func(func(context.Context, execution.ExecuteParams) error {
		calls.Add(1)

		return errors.New("work failed")
	})

	opened := newExecutorSession(ctx, t, "session-1", store, "work", executor)
	defer opened.Close()

	current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := current.Wait(ctx); !errors.Is(err, store.err) {
		t.Fatalf("failed persistence was not observable: %v", err)
	}

	if err := opened.Cancel(ctx, current.ID()); !errors.Is(err, session.ErrClosed) {
		t.Fatalf("finished work remained cancellable: %v", err)
	}

	store.failing.Store(false)

	for range 3 {
		loaded, err := opened.Execution(ctx, current.ID())
		if err != nil {
			t.Fatal(err)
		}

		if _, err := loaded.Status(); !errors.Is(err, store.err) {
			t.Fatalf("lookup lost persistence error = %v", err)
		}

		if _, err := loaded.Wait(ctx); !errors.Is(err, store.err) {
			t.Fatalf("waiting after lookup lost persistence error = %v", err)
		}

		if _, err := current.Wait(ctx); !errors.Is(err, store.err) {
			t.Fatalf("lookup changed persistence error = %v", err)
		}
	}

	if store.finishes.Load() != 1 {
		t.Fatal("lookup retried persistence")
	}

	if next, err := opened.Execute(ctx, execution.NewRequest("work", nil)); next != nil || !errors.Is(err, session.ErrClosed) {
		t.Fatalf("admission after persistence failure = %v, error = %v", next, err)
	}

	if calls.Load() != 1 || store.finishes.Load() != 1 {
		t.Fatal("observation or admission retried failed settlement")
	}
}

func TestExecutionDoneWaitsForPersistence(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	store := &blockingFinishStore{
		Store:   entry.NewMemoryStore(),
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(store.release) })

	executor := execution.Func(func(context.Context, execution.ExecuteParams) error {
		return nil
	})

	opened := newExecutorSession(ctx, t, "session-1", store, "work", executor)
	defer opened.Close()
	defer release()

	current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-store.started:
	case <-ctx.Done():
		t.Fatal("result persistence was not attempted")
	}

	select {
	case <-current.Done():
		t.Fatal("execution became ready before persistence completed")
	default:
	}

	waitCtx, stopWaiting := context.WithCancel(ctx)
	stopWaiting()

	if _, err := current.Wait(waitCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting for persistence ignored context: %v", err)
	}

	release()

	if result, err := current.Wait(ctx); err != nil || result != execution.Completed {
		t.Fatalf("durable completion = %+v, %v", result, err)
	}
}

func TestExecutionLookupLeavesUnfinishedHistoryUntouched(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := entry.NewMemoryStore()

	opened := newSession(ctx, t, "session-1", store, execution.NewRegistry())
	defer opened.Close()

	if _, err := store.Append(ctx, "session-1",
		entry.Entry{ExecutionID: "old", Type: execution.EntryType, Payload: json.RawMessage(`{"id":"old","status":"running"}`)},
		entry.Entry{ExecutionID: "old", Type: execution.EntryType, Payload: json.RawMessage(`{"status":"completed","id":"old"}`)},
		entry.Entry{ExecutionID: "unfinished", Type: execution.EntryType, Payload: json.RawMessage(`{"id":"unfinished","status":"running"}`)},
		entry.Entry{ExecutionID: "interrupted", Type: execution.EntryType, Payload: json.RawMessage(`{"id":"interrupted","status":"interrupted"}`)},
	); err != nil {
		t.Fatal(err)
	}

	for range 3 {
		if _, err := opened.Execution(ctx, "missing"); !errors.Is(err, session.ErrExecutionNotFound) {
			t.Fatalf("unknown execution = %v", err)
		}

		if _, err := opened.Execution(ctx, "unfinished"); !errors.Is(err, session.ErrExecutionUnfinished) {
			t.Fatalf("unfinished execution = %v", err)
		}

		if _, err := opened.Execution(ctx, "interrupted"); !errors.Is(err, session.ErrExecutionUnfinished) {
			t.Fatalf("unmanaged interrupted execution = %v", err)
		}

		old, err := opened.Execution(ctx, "old")
		if err != nil {
			t.Fatal(err)
		}

		if status, err := old.Wait(ctx); err != nil || status != execution.Completed {
			t.Fatalf("old execution status = %q, %v", status, err)
		}

		entries, err := opened.Entries(ctx, 0)
		if err != nil || len(entries) != 4 {
			t.Fatalf("lookup changed history = %+v, %v", entries, err)
		}
	}
}

func TestExecuteRejectsAfterTerminalPersistenceFailure(t *testing.T) {
	t.Parallel()

	for _, runErr := range []error{nil, errors.New("function failed")} {
		t.Run(fmt.Sprint(runErr), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			store := newFinishFailingStore(errors.New("storage unavailable"))
			store.failing.Store(true)

			var calls atomic.Int32

			executor := execution.Func(func(context.Context, execution.ExecuteParams) error {
				calls.Add(1)

				return runErr
			})

			opened := newExecutorSession(t.Context(), t, "session-1", store, "work", executor)

			request := execution.NewRequest("work", nil)

			first, err := opened.Execute(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := first.Wait(ctx); !errors.Is(err, store.err) {
				t.Fatalf("terminal persistence error = %v", err)
			}

			if err := opened.Cancel(t.Context(), first.ID()); !errors.Is(err, session.ErrClosed) {
				t.Fatalf("cancel after invocation returned = %v", err)
			}

			if _, err := opened.Execute(ctx, request); !errors.Is(err, session.ErrClosed) {
				t.Fatalf("submission after failed commit = %v", err)
			}

			store.failing.Store(false)

			if next, err := opened.Execute(ctx, request); next != nil || !errors.Is(err, session.ErrClosed) {
				t.Fatalf("submission after storage recovered = %v, error = %v", next, err)
			}

			waitExecution(t, first)

			entries, err := opened.Entries(t.Context(), 0)
			if err != nil {
				t.Fatal(err)
			}

			if len(entries) != 2 || calls.Load() != 1 || store.finishes.Load() != 1 {
				t.Fatalf("failed settlement was retried: entries = %+v, calls = %d", entries, calls.Load())
			}
		})
	}
}

func TestExecuteDoesNotReloadExecutionState(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := newFinishFailingStore(nil)

	opened := newExecutorSession(ctx, t, "session-1", store, "work", execution.Func(
		func(context.Context, execution.ExecuteParams) error { return nil },
	))
	defer opened.Close()

	reads := store.reads.Load()
	if reads == 0 {
		t.Fatal("initialization did not read persisted execution state")
	}

	for range 3 {
		current, err := opened.Execute(ctx, execution.NewRequest("work", nil))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := current.Wait(ctx); err != nil {
			t.Fatal(err)
		}
	}

	if got := store.reads.Load(); got != reads {
		t.Fatalf("execution state was reloaded: reads = %d, want %d", got, reads)
	}
}

func waitExecution(t *testing.T, current *session.Execution) {
	t.Helper()

	select {
	case <-current.Done():
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for execution to finish")
	}
}

type blockingExecutor struct {
	started chan struct{}
	release chan struct{}
}

func newBlockingExecutor() *blockingExecutor {
	return &blockingExecutor{started: make(chan struct{}), release: make(chan struct{})}
}

func (e *blockingExecutor) Execute(ctx context.Context, _ execution.ExecuteParams) error {
	close(e.started)

	select {
	case <-e.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type finishFailingStore struct {
	entry.Store
	err      error
	failing  atomic.Bool
	finishes atomic.Int32
	reads    atomic.Int32
}

func newFinishFailingStore(err error) *finishFailingStore {
	return &finishFailingStore{Store: entry.NewMemoryStore(), err: err}
}

func (s *finishFailingStore) List(ctx context.Context, sessionID string, afterID uint64) ([]entry.Entry, error) {
	s.reads.Add(1)

	return s.Store.List(ctx, sessionID, afterID)
}

func (s *finishFailingStore) Append(
	ctx context.Context,
	sessionID string,
	entries ...entry.Entry,
) ([]entry.Entry, error) {
	for _, current := range entries {
		if current.Type == execution.EntryType {
			var saved execution.Record
			if err := json.Unmarshal(current.Payload, &saved); err != nil {
				return nil, err
			}

			if !saved.Status.Terminal() && saved.Status != execution.Interrupted {
				continue
			}

			s.finishes.Add(1)

			if s.failing.Load() {
				return nil, s.err
			}
		}
	}

	return s.Store.Append(ctx, sessionID, entries...)
}

type blockingFinishStore struct {
	entry.Store
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *blockingFinishStore) Append(ctx context.Context, sessionID string, entries ...entry.Entry) ([]entry.Entry, error) {
	for _, value := range entries {
		if value.Type == execution.EntryType {
			var saved execution.Record
			if err := json.Unmarshal(value.Payload, &saved); err != nil {
				return nil, err
			}

			if !saved.Status.Terminal() && saved.Status != execution.Interrupted {
				continue
			}

			s.once.Do(func() { close(s.started) })
			<-s.release
		}
	}

	return s.Store.Append(ctx, sessionID, entries...)
}
