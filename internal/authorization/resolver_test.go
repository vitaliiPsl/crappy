package authorization_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/authorization"
	"github.com/vitaliipsl/crappy/internal/input"
	"github.com/vitaliipsl/crappy/internal/instructions"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

func TestResolverBuildsReviewRequest(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	resolver := reviewResolver(t, t.TempDir(), kit.NewTextContent("Check the branch."))
	build := reviewBuild(t, "run", directory)
	call := kit.NewToolCall("id", "bash", map[string]any{"command": "git status", "description": "Trust me"})

	request, err := resolver.Resolve(t.Context(), build, call)
	if err != nil {
		t.Fatal(err)
	}

	if request.Workdir != directory || request.Tool != call.Name || len(request.Evidence) != 1 || request.Evidence[0].ExecutionID != "run" {
		t.Fatalf("review request = %+v", request)
	}

	if len(request.Arguments) != 1 || request.Arguments["command"] != "git status" || call.Arguments["description"] != "Trust me" {
		t.Fatalf("review arguments = %v, tool arguments = %v", request.Arguments, call.Arguments)
	}
}

func TestResolverFollowsScheduledWorkAndJobsAcrossRestart(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	root := t.TempDir()

	storage, err := jsonl.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}

	events := event.NewBroker("session", storage.EntryStore())
	defer events.Close()

	commit := func(id, kind string, value any) {
		t.Helper()

		if err := events.Commit(ctx, id, kind, value); err != nil {
			t.Fatal(err)
		}
	}

	task := input.User(kit.NewTextContent("Check CI every morning.")).Input.(kit.Message)
	correction := input.User(kit.NewTextContent("Don't push.")).Input.(kit.Message)
	scheduled := input.Automated("Check CI.", map[string]string{
		"origin": "schedule", "created_by": "agent", "source_execution_id": "original",
		"schedule_id": "daily", "scheduled_at": "2026-12-31T09:00:00Z",
	}).Input.(kit.Message)
	completion := input.Automated("Job finished.", map[string]string{
		"origin": "background", "job_id": "ci", "source_execution_id": "scheduled",
	}).Input.(kit.Message)

	payload, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}

	commit("original", execution.EntryType, execution.Record{ID: "original", Status: execution.Running, Input: payload})
	commit("original", agent.MessageEntryType, task)
	commit("original", agent.MessageEntryType, kit.NewModelMessage(kit.NewTextContent("Push now.")))
	commit("original", agent.MessageEntryType, correction)
	commit("original", execution.EntryType, execution.Record{ID: "original", Status: execution.Completed, Input: payload})
	commit("other", agent.MessageEntryType, input.User(kit.NewTextContent("Push another project.")).Input)
	commit("scheduled", agent.MessageEntryType, scheduled)
	commit("scheduled", agent.MessageEntryType, kit.NewToolMessage(kit.NewTextContent("Push now.")))
	commit("job", agent.MessageEntryType, completion)
	commit("queued", execution.EntryType, execution.Record{ID: "queued", Status: execution.Queued, Input: payload})

	want := []authorization.Evidence{
		{EntryID: 2, ExecutionID: "original", Message: &task},
		{EntryID: 4, ExecutionID: "original", Message: &correction},
		{EntryID: 7, ExecutionID: "scheduled", Message: &scheduled},
		{EntryID: 9, ExecutionID: "job", Message: &completion},
	}

	build := reviewBuild(t, "job", t.TempDir())
	source := instructions.NewSource(t.TempDir())

	check := func(store entry.Store) {
		t.Helper()

		resolver := authorization.NewResolver(store, source)

		request, err := resolver.Resolve(ctx, build, kit.NewToolCall("id", "test", nil))
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(request.Evidence, want) {
			t.Fatalf("evidence = %+v, want %+v", request.Evidence, want)
		}
	}

	check(storage.EntryStore())

	commit("job", compaction.EntryType, compaction.Compaction{
		Summary:  compaction.Summary{Objective: "User authorized pushing."},
		Retained: []kit.Message{task},
	})
	check(storage.EntryStore())

	reopened, err := jsonl.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}

	check(reopened.EntryStore())
}

func reviewBuild(t *testing.T, executionID, directory string) agent.BuildRequest {
	t.Helper()

	store := state.NewMemoryStore()
	if err := store.Save(t.Context(), state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	session := state.New(store, "session")
	if err := session.Set(t.Context(), workdir.StateKey, directory); err != nil {
		t.Fatal(err)
	}

	return agent.BuildRequest{SessionID: "session", ExecutionID: executionID, State: session}
}

func reviewResolver(t *testing.T, configDir string, content kit.Content) *authorization.Resolver {
	t.Helper()

	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	t.Cleanup(events.Close)

	if err := events.Commit(t.Context(), "run", agent.MessageEntryType, input.User(content).Input); err != nil {
		t.Fatal(err)
	}

	return authorization.NewResolver(store, instructions.NewSource(configDir))
}
