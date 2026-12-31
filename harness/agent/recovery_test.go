package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
)

func TestFinishSurvivesRestartBeforeExecutionStatusIsSaved(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		reason  kit.FinishReason
		stored  kit.FinishReason
		failure string
	}{
		{kit.FinishReasonStop, kit.FinishReasonStop, ""},
		{kit.FinishReasonMaxTokens, kit.FinishReasonMaxTokens, "truncated"},
		{kit.FinishReasonSafety, kit.FinishReasonSafety, "blocked"},
		{kit.FinishReasonUnknown, kit.FinishReasonUnknown, "unknown"},
		{"", kit.FinishReasonUnknown, "unknown"},
		{"unexpected", "unexpected", "unrecognized"},
	} {
		t.Run(string(test.reason), func(t *testing.T) {
			root := t.TempDir()
			model := reportModel(t, test.reason)
			executor := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))

			params := startReport(t, root)

			wantStatus := execution.Completed
			wantError := ""

			runErr := executor.Execute(t.Context(), params)
			if test.failure != "" {
				if runErr == nil || !strings.Contains(runErr.Error(), test.failure) {
					t.Fatalf("Execute() = %v, want %q", runErr, test.failure)
				}

				wantStatus = execution.Failed
				wantError = runErr.Error()
			} else if runErr != nil {
				t.Fatal(runErr)
			}

			store := resumeReport(t, root, executor)
			model.AssertCallCount(t, 1)

			record := reportEntry[execution.Record](t, store, execution.EntryType)
			if record.Status != wantStatus || record.Error != wantError {
				t.Fatalf("resumed status = %s, error = %q", record.Status, record.Error)
			}

			if reason := reportEntry[kit.FinishReason](t, store, agent.FinishEntryType); reason != test.stored {
				t.Fatalf("saved finish = %q, want %q", reason, test.stored)
			}

			message := reportEntry[kit.Message](t, store, agent.MessageEntryType)
			if kit.ContentsText(message.Content) != "report so far" {
				t.Fatalf("saved message = %+v", message)
			}
		})
	}
}

func TestExecutorRepairsOnlyMissingToolResults(t *testing.T) {
	t.Parallel()

	firstCall := kit.NewToolCall("call-1", "first", nil)
	secondCall := kit.NewToolCall("call-2", "second", nil)
	toolCalls := kit.NewModelMessage(
		kit.NewToolCallContent(firstCall),
		kit.NewToolCallContent(secondCall),
	)
	firstResult := kit.NewToolMessage(kit.NewToolResultContent(
		kit.NewToolResult(firstCall, kit.ToolOutput{}, nil),
	))
	secondResult := kit.NewToolMessage(kit.NewToolResultContent(
		kit.NewToolResult(secondCall, kit.ToolOutput{}, nil),
	))

	tests := []struct {
		name     string
		messages []kit.Message
		resume   bool
		want     []string
	}{
		{
			name:     "no results",
			messages: []kit.Message{toolCalls},
			want:     []string{firstCall.ID, secondCall.ID},
		},
		{
			name:     "partial results",
			messages: []kit.Message{toolCalls, firstResult},
			want:     []string{secondCall.ID},
		},
		{
			name:     "resume with partial results",
			messages: []kit.Message{kit.NewUserMessage(kit.NewTextContent("continue")), toolCalls, firstResult},
			resume:   true,
			want:     []string{secondCall.ID},
		},
		{
			name:     "all results",
			messages: []kit.Message{toolCalls, firstResult, secondResult},
		},
		{
			name:     "final model response",
			messages: []kit.Message{toolCalls, kit.NewModelMessage(kit.NewTextContent("done"))},
		},
		{
			name:     "non-tool boundary",
			messages: []kit.Message{toolCalls, firstResult, kit.NewUserMessage(kit.NewTextContent("next"))},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			store := entry.NewMemoryStore()

			events := event.NewBroker("session", store)
			defer events.Close()

			previous := agent.NewHistory("session", "previous", store, events)
			if err := previous.Append(ctx, test.messages...); err != nil {
				t.Fatal(err)
			}

			model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
				Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
			}})
			executor := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))

			executionID := "next"
			if test.resume {
				executionID = "previous"
			}

			err := executor.Execute(ctx, execution.ExecuteParams{
				SessionID: "session", ExecutionID: executionID, Input: agentInput(t, "continue"), Entries: store, Events: events,
			})
			if err != nil {
				t.Fatal(err)
			}

			entries, err := store.List(ctx, "session", uint64(len(test.messages)))
			if err != nil {
				t.Fatal(err)
			}

			wantEntries := len(test.want) + 2
			if !test.resume {
				wantEntries++
			}

			if len(entries) != wantEntries {
				t.Fatalf("expected %d new entries, got %+v", wantEntries, entries)
			}

			for i, id := range test.want {
				if entries[i].Type != agent.MessageEntryType || entries[i].ExecutionID != "previous" {
					t.Fatalf("unexpected repair entry: %+v", entries[i])
				}

				var message kit.Message
				if err := json.Unmarshal(entries[i].Payload, &message); err != nil {
					t.Fatal(err)
				}

				results := message.ToolResults()
				if len(results) != 1 || results[0].Call.ID != id || !strings.Contains(results[0].Error, "verify it before retrying") {
					t.Fatalf("expected missing result warning for %s, got %+v", id, results)
				}
			}
		})
	}
}

func TestExecutorRepairsToolHistoryBeforeBuilding(t *testing.T) {
	t.Parallel()

	store := &failingStore{Store: entry.NewMemoryStore(), failingType: agent.MessageEntryType, failure: errors.New("storage unavailable")}
	broker := event.NewBroker("session-1", store)
	call := kit.NewToolCall("call-1", "write", nil)

	payload, err := json.Marshal(kit.NewModelMessage(kit.NewToolCallContent(call)))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Store.Append(t.Context(), "session-1", entry.Entry{
		ExecutionID: "previous", Type: agent.MessageEntryType, Payload: payload,
	}); err != nil {
		t.Fatal(err)
	}

	var builds int

	model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
	}})
	configured := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}, agent.WithContributors(
		agent.ContributorFunc(func(context.Context, agent.BuildContext) (agent.Contribution, error) {
			builds++

			return agent.Contribution{}, nil
		}),
	)))

	params := execution.ExecuteParams{SessionID: "session-1", ExecutionID: "next", Input: agentInput(t, "continue"), Entries: store, Events: broker}
	if err := configured.Execute(t.Context(), params); !errors.Is(err, store.failure) {
		t.Fatalf("failed history repair = %v", err)
	}

	if builds != 0 {
		t.Fatal("agent was built before its history was usable")
	}

	store.failingType = ""

	if err := configured.Execute(t.Context(), params); err != nil {
		t.Fatal(err)
	}

	if builds != 1 {
		t.Fatalf("agent builds = %d", builds)
	}

	entries, err := store.List(t.Context(), "session-1", 0)
	if err != nil {
		t.Fatal(err)
	}

	var repaired kit.Message
	if err := json.Unmarshal(entries[1].Payload, &repaired); err != nil {
		t.Fatal(err)
	}

	if entries[1].ExecutionID != "previous" || len(repaired.ToolResults()) != 1 || repaired.ToolResults()[0].Call.ID != call.ID {
		t.Fatalf("repaired history entry = %+v", entries[1])
	}

	for _, value := range entries[2:] {
		if value.ExecutionID != "next" {
			t.Fatalf("repair changed attribution of subsequent entries: %+v", value)
		}
	}
}

func TestExecutorRetriesInputWithMetadataAfterFailedWrite(t *testing.T) {
	t.Parallel()

	failure := errors.New("message write failed")
	store := &failingStore{Store: entry.NewMemoryStore(), failingType: agent.MessageEntryType, failure: failure}
	params := reportParams(t, store)
	model := reportModel(t, kit.FinishReasonStop)
	executor := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))

	input := kit.NewUserMessage(kit.NewTextContent("check CI"))
	input.Metadata = map[string]string{"reference": "task-1"}

	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	params.Input = encoded
	if err := executor.Execute(t.Context(), params); !errors.Is(err, failure) {
		t.Fatalf("first attempt = %v", err)
	}

	model.AssertNeverCalled(t)

	store.failingType = ""

	for range 2 {
		if err := executor.Execute(t.Context(), params); err != nil {
			t.Fatal(err)
		}
	}

	model.AssertCallCount(t, 1)

	sent := model.CallAt(0).Messages
	if len(sent) != 1 || sent[0].Metadata["reference"] != "task-1" || kit.ContentsText(sent[0].Content) != "check CI" {
		t.Fatalf("model input = %+v", sent)
	}

	stored, err := agent.NewHistory(params.SessionID, params.ExecutionID, store, params.Events).Messages(t.Context())
	if err != nil || len(stored) != 2 || stored[0].Metadata["reference"] != "task-1" {
		t.Fatalf("history after retry = %+v, %v", stored, err)
	}
}

func TestExecutorResumesWithoutDuplicatingInputOrCompletedTools(t *testing.T) {
	t.Parallel()

	call := kit.NewToolCall("call-1", "write", nil)
	tool := kittest.NewTool(t, "write", "Write a file", kittest.ToolResult{Result: "written"})
	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewToolCallContent(call)), FinishReason: kit.FinishReasonToolCall,
		}},
		kittest.ModelResult{Error: context.Canceled},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
		}},
	)
	store := entry.NewMemoryStore()
	broker := event.NewBroker("session", store)
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model}, agent.WithContributors(
		agent.ContributorFunc(func(context.Context, agent.BuildContext) (agent.Contribution, error) {
			return agent.Contribution{Tools: []kit.Tool{tool}}, nil
		}),
	))
	params := execution.ExecuteParams{
		SessionID: "session", ExecutionID: "work", Input: agentInput(t, "write the file"), Entries: store, Events: broker,
	}

	if err := agent.NewExecutor(factory).Execute(t.Context(), params); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted execution = %v", err)
	}

	if err := agent.NewExecutor(factory).Execute(t.Context(), params); err != nil {
		t.Fatal(err)
	}

	tool.AssertCallCount(t, 1)
	model.AssertCallCount(t, 3)

	messages := model.CallAt(2).Messages
	if len(messages) != 3 || messages[0].TextContent().Text != "write the file" || len(messages[2].ToolResults()) != 1 {
		t.Fatalf("resumed model request = %+v", messages)
	}

	entries, err := store.List(t.Context(), "session", 0)
	if err != nil || len(entries) != 5 || entries[4].Type != agent.FinishEntryType {
		t.Fatalf("resumed history = %+v, %v", entries, err)
	}

	for _, value := range entries[:4] {
		if value.ExecutionID != params.ExecutionID || value.Type != agent.MessageEntryType {
			t.Fatalf("resumed history changed execution identity: %+v", value)
		}
	}
}

func TestExecutorSkipsBuildWhenResumingFinishedRun(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
	}})
	store := entry.NewMemoryStore()
	builds := 0
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model},
		agent.WithContributors(agent.ContributorFunc(func(context.Context, agent.BuildContext) (agent.Contribution, error) {
			builds++

			return agent.Contribution{}, nil
		})),
	)
	params := execution.ExecuteParams{
		SessionID: "session", ExecutionID: "work", Input: agentInput(t, "hi"), Entries: store, Events: event.NewBroker("session", store),
	}

	for range 2 {
		if err := agent.NewExecutor(factory).Execute(t.Context(), params); err != nil {
			t.Fatal(err)
		}
	}

	model.AssertCallCount(t, 1)

	if builds != 1 {
		t.Fatalf("built %d agents, want 1", builds)
	}

	entries, err := store.List(t.Context(), "session", 0)
	if err != nil || len(entries) != 3 || entries[2].Type != agent.FinishEntryType {
		t.Fatalf("history after resume = %+v, %v", entries, err)
	}
}

func startReport(t *testing.T, root string) execution.ExecuteParams {
	t.Helper()

	storage, err := jsonl.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}

	if err := storage.SessionStore().Save(t.Context(), state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	params := reportParams(t, storage.EntryStore())

	record := execution.Record{ID: params.ExecutionID, Executor: agent.ExecutorName, Status: execution.Running, Input: params.Input}
	if err := params.Events.Commit(t.Context(), record.ID, execution.EntryType, record); err != nil {
		t.Fatal(err)
	}

	return params
}

func resumeReport(t *testing.T, root string, executor *agent.Executor) entry.Store {
	t.Helper()

	ctx := t.Context()

	reopened, err := jsonl.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(reopened, harness.WithExecutor(agent.ExecutorName, executor))
	defer func() { _ = h.Shutdown(ctx) }()

	session, err := h.Session(ctx, "session")
	if err != nil {
		t.Fatal(err)
	}

	resumed, err := session.Resume(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := resumed.Wait(ctx); err != nil {
		t.Fatal(err)
	}

	return reopened.EntryStore()
}

func reportEntry[T any](t *testing.T, store entry.Store, kind string) T {
	t.Helper()

	value, found, err := store.Latest(t.Context(), "session", kind)
	if err != nil || !found || value.ExecutionID != "report" {
		t.Fatalf("latest %s = %+v, %v", kind, value, err)
	}

	var target T
	if err := json.Unmarshal(value.Payload, &target); err != nil {
		t.Fatal(err)
	}

	return target
}
