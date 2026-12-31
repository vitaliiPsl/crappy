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
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/authorization"
	"github.com/vitaliipsl/crappy/internal/input"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
)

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

	check := func(store entry.Store) {
		t.Helper()

		got, err := authorization.NewResolver(store).Resolve(ctx, "session", "job")
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("evidence = %+v, want %+v", got, want)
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

func TestResolverKeepsAnswersScopedToTheirQuestions(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	defer events.Close()

	commit := func(kind string, value any) {
		t.Helper()

		if err := events.Commit(ctx, "current", kind, value); err != nil {
			t.Fatal(err)
		}
	}

	task := input.User(kit.NewTextContent("Check CI.")).Input.(kit.Message)
	question := interaction.Question{Text: "Check the staging branch?"}
	answer := interaction.Answer{Text: "yes"}

	commit(agent.MessageEntryType, task)
	commit(interaction.RequestedEntryType, interaction.Request{ID: "q1", Question: question})
	commit(interaction.RequestedEntryType, interaction.Request{ID: "q2", Question: interaction.Question{Text: "Push?"}})
	commit(interaction.CancelledEntryType, "q2")
	commit(interaction.AnsweredEntryType, interaction.Response{RequestID: "q1", Answer: answer})

	got, err := authorization.NewResolver(store).Resolve(ctx, "session", "current")
	if err != nil {
		t.Fatal(err)
	}

	want := []authorization.Evidence{
		{EntryID: 1, ExecutionID: "current", Message: &task},
		{EntryID: 5, ExecutionID: "current", Question: &question, Answer: &answer},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %+v, want %+v", got, want)
	}

	commit(interaction.AnsweredEntryType, interaction.Response{RequestID: "q2", Answer: answer})

	if got, err := authorization.NewResolver(store).Resolve(ctx, "session", "current"); err == nil || len(got) != 0 {
		t.Fatalf("accepted an answer to a cancelled question: %v, %v", got, err)
	}
}

func TestResolverDoesNotFollowBackgroundSteering(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	defer events.Close()

	other := input.User(kit.NewTextContent("Push the fix."))
	if err := events.Commit(ctx, "other", agent.MessageEntryType, other.Input); err != nil {
		t.Fatal(err)
	}

	task := input.Automated("Check CI.", map[string]string{
		"origin": "schedule", "created_by": "user", "schedule_id": "check", "scheduled_at": "2026-12-31T09:00:00Z",
	}).Input.(kit.Message)

	job := input.Automated("Job completed.", map[string]string{
		"origin": "background", "job_id": "job", "source_execution_id": "other",
	})
	if err := events.Commit(ctx, "current", agent.MessageEntryType, task, job.Input); err != nil {
		t.Fatal(err)
	}

	got, err := authorization.NewResolver(store).Resolve(ctx, "session", "current")
	if err != nil {
		t.Fatal(err)
	}

	want := []authorization.Evidence{{EntryID: 2, ExecutionID: "current", Message: &task}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %+v, want %+v", got, want)
	}
}

func TestResolverRejectsIncompleteOrigins(t *testing.T) {
	t.Parallel()

	for name, metadata := range map[string]map[string]string{
		"unknown":          {},
		"missing creator":  {"origin": "schedule"},
		"missing launcher": {"origin": "background"},
		"missing source":   {"origin": "schedule", "created_by": "agent", "source_execution_id": "missing"},
		"cycle":            {"origin": "background", "source_execution_id": "current"},
	} {
		t.Run(name, func(t *testing.T) {
			store := entry.NewMemoryStore()

			events := event.NewBroker("session", store)
			defer events.Close()

			message := input.Automated("Check CI.", metadata)
			if err := events.Commit(t.Context(), "current", agent.MessageEntryType, message.Input); err != nil {
				t.Fatal(err)
			}

			if got, err := authorization.NewResolver(store).Resolve(t.Context(), "session", "current"); err == nil || len(got) != 0 {
				t.Fatalf("incomplete origin returned %v, %v", got, err)
			}
		})
	}
}
