package authorization

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/input"
)

func TestEvidenceKeepsAnswersScopedToTheirQuestions(t *testing.T) {
	t.Parallel()

	task := input.User(kit.NewTextContent("Check CI.")).Input.(kit.Message)
	question := interaction.Question{Text: "Check the staging branch?"}
	answer := interaction.Answer{Text: "yes"}

	entries := []entry.Entry{
		record(t, 1, agent.MessageEntryType, task),
		record(t, 2, interaction.RequestedEntryType, interaction.Request{ID: "q1", Question: question}),
		record(t, 3, interaction.RequestedEntryType, interaction.Request{ID: "q2", Question: interaction.Question{Text: "Push?"}}),
		record(t, 4, interaction.CancelledEntryType, "q2"),
		record(t, 5, interaction.AnsweredEntryType, interaction.Response{RequestID: "q1", Answer: answer}),
	}

	got, err := resolveEvidence(entries, "current")
	if err != nil {
		t.Fatal(err)
	}

	want := []Evidence{
		{EntryID: 1, ExecutionID: "current", Message: &task},
		{EntryID: 5, ExecutionID: "current", Question: &question, Answer: &answer},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %+v, want %+v", got, want)
	}

	entries = append(entries, record(t, 6, interaction.AnsweredEntryType, interaction.Response{RequestID: "q2", Answer: answer}))

	if got, err := resolveEvidence(entries, "current"); err == nil || len(got) != 0 {
		t.Fatalf("accepted an answer to a cancelled question: %v, %v", got, err)
	}
}

func TestEvidenceDoesNotFollowBackgroundSteering(t *testing.T) {
	t.Parallel()

	other := record(t, 1, agent.MessageEntryType, input.User(kit.NewTextContent("Push the fix.")).Input)
	other.ExecutionID = "other"

	task := input.Automated("Check CI.", map[string]string{
		"origin": "schedule", "created_by": "user", "schedule_id": "check", "scheduled_at": "2026-12-31T09:00:00Z",
	}).Input.(kit.Message)

	job := input.Automated("Job completed.", map[string]string{
		"origin": "background", "job_id": "job", "source_execution_id": "other",
	})
	entries := []entry.Entry{other, record(t, 2, agent.MessageEntryType, task), record(t, 3, agent.MessageEntryType, job.Input)}

	got, err := resolveEvidence(entries, "current")
	if err != nil {
		t.Fatal(err)
	}

	want := []Evidence{{EntryID: 2, ExecutionID: "current", Message: &task}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %+v, want %+v", got, want)
	}
}

func TestEvidenceRejectsIncompleteOrigins(t *testing.T) {
	t.Parallel()

	for name, metadata := range map[string]map[string]string{
		"unknown":          {},
		"missing creator":  {"origin": "schedule"},
		"missing launcher": {"origin": "background"},
		"missing source":   {"origin": "schedule", "created_by": "agent", "source_execution_id": "missing"},
		"cycle":            {"origin": "background", "source_execution_id": "current"},
	} {
		t.Run(name, func(t *testing.T) {
			message := input.Automated("Check CI.", metadata)
			entries := []entry.Entry{record(t, 1, agent.MessageEntryType, message.Input)}

			if got, err := resolveEvidence(entries, "current"); err == nil || len(got) != 0 {
				t.Fatalf("incomplete origin returned %v, %v", got, err)
			}
		})
	}
}

func record(t *testing.T, id uint64, kind string, value any) entry.Entry {
	t.Helper()

	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return entry.Entry{ID: id, ExecutionID: "current", Type: kind, Payload: payload}
}
