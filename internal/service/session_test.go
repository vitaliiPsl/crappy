package service

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

func TestGetSessionReadsStateWithoutConstructingRuntime(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	storage, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := storage.SessionStore().Save(ctx, state.Record{ID: "saved"}); err != nil {
		t.Fatal(err)
	}

	before, err := storage.EntryStore().Append(ctx, "saved", entry.Entry{
		ExecutionID: "unfinished", Type: execution.EntryType, Payload: json.RawMessage(`{"id":"unfinished","executor":"agent","input":null,"status":"running"}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(storage)
	t.Cleanup(func() { _ = h.Shutdown(ctx) })

	sessions := NewSessions(h, storage.SessionStore())

	if record, err := sessions.Get(ctx, "saved"); err != nil || record.ID != "saved" {
		t.Fatalf("session query = %+v, %v", record, err)
	}

	if err := h.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	if record, err := sessions.Get(ctx, "saved"); err != nil || record.ID != "saved" {
		t.Fatalf("state query depends on host lifetime: %+v, %v", record, err)
	}

	after, err := storage.EntryStore().List(ctx, "saved", 0)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("session query changed execution history: %+v, %v", after, err)
	}
}

func TestSessionPersistsWorkdirAtCreationAndPreservesItOnResume(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	storage, err := jsonl.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(storage)
	t.Cleanup(func() { _ = h.Shutdown(ctx) })

	sessions := NewSessions(h, storage.SessionStore())

	t.Chdir(t.TempDir())

	firstDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	first, err := sessions.Create(ctx, CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	assertSessionWorkdir(t, first, firstDirectory)

	t.Chdir(t.TempDir())

	secondDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	resumed, err := sessions.Get(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}

	assertSessionWorkdir(t, resumed, firstDirectory)

	second, err := sessions.Create(ctx, CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	assertSessionWorkdir(t, second, secondDirectory)
	assertSessionWorkdir(t, first, firstDirectory)

	updatedDirectory := t.TempDir()

	opened, err := h.Session(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err := opened.State().Set(ctx, workdir.StateKey, updatedDirectory); err != nil {
		t.Fatal(err)
	}

	if err := h.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	storage, err = jsonl.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}

	restarted := harness.New(storage)
	t.Cleanup(func() { _ = restarted.Shutdown(ctx) })

	sessions = NewSessions(restarted, storage.SessionStore())

	for _, test := range []struct {
		id      string
		workdir string
	}{
		{id: first.ID, workdir: updatedDirectory},
		{id: second.ID, workdir: secondDirectory},
	} {
		record, err := sessions.Get(ctx, test.id)
		if err != nil {
			t.Fatal(err)
		}

		assertSessionWorkdir(t, record, test.workdir)
	}
}

func TestSessionUpdateMergesMetadataAtomically(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	store, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(store)
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	sessions := NewSessions(h, store.SessionStore())
	directory := t.TempDir()

	record, err := sessions.Create(ctx, CreateSessionRequest{Directory: directory})
	if err != nil {
		t.Fatal(err)
	}

	if err := sessions.Update(ctx, record.ID, UpdateSessionRequest{}); !errors.Is(err, ErrEmptySessionUpdate) {
		t.Fatalf("empty update = %v", err)
	}

	update := UpdateSessionRequest{Metadata: map[string]string{"label": "first"}}
	if err := sessions.Update(ctx, "missing", update); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("missing session = %v", err)
	}

	want := map[string]string{"label": "Release  notes", "color": "blue", "description": "", workdir.StateKey: "/other"}

	var group sync.WaitGroup
	for key, value := range want {
		group.Go(func() {
			request := UpdateSessionRequest{Metadata: map[string]string{key: value}}
			if err := sessions.Update(ctx, record.ID, request); err != nil {
				t.Errorf("update %q: %v", key, err)
			}
		})
	}

	group.Wait()

	got, err := sessions.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}

	metadata, err := SessionMetadata(got)
	if err != nil || !maps.Equal(metadata, want) {
		t.Fatalf("metadata = %+v, %v, want %+v", metadata, err, want)
	}

	assertSessionWorkdir(t, got, directory)
}

func assertSessionWorkdir(t *testing.T, record state.Record, want string) {
	t.Helper()

	var directory string

	if err := json.Unmarshal(record.Values[workdir.StateKey], &directory); err != nil {
		t.Fatal(err)
	}

	if directory != want {
		t.Fatalf("session workdir = %q, want %q", directory, want)
	}
}
