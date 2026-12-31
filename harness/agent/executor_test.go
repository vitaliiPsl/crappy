package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
	adktool "github.com/vitaliiPsl/crappy-adk/x/tool"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session"
	"github.com/vitaliipsl/crappy/harness/session/state"
)

func TestExecutorUsesSessionInteractions(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	call := kit.NewToolCall("question", "ask", map[string]any{"text": "Which deadline?"})
	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewToolCallContent(call)), FinishReason: kit.FinishReasonToolCall,
		}},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
		}},
	)
	contributor := agent.ContributorFunc(func(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
		return agent.Contribution{Tools: []kit.Tool{
			adktool.MustNew("ask", "Ask a question", func(run *kit.RunContext, question interaction.Question) (interaction.Answer, error) {
				return build.Interactions.Ask(run.Context, build.ExecutionID, question)
			}),
		}}, nil
	})
	opened, _ := newSteeringAgentSession(ctx, t, model, contributor)

	subscription, err := opened.Subscribe(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	current, err := opened.Execute(ctx, execution.NewRequest(agent.ExecutorName, kit.NewUserMessage(kit.NewTextContent("prepare a report"))))
	if err != nil {
		t.Fatal(err)
	}

	var request interaction.Request
	for request.ID == "" {
		select {
		case value, open := <-subscription.Events():
			if !open {
				t.Fatalf("subscription closed while waiting for a request: %v", subscription.Err())
			}

			if value.Type == interaction.RequestedEntryType {
				if err := json.Unmarshal(value.Payload, &request); err != nil {
					t.Fatal(err)
				}
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}

	if request.ExecutionID != current.ID() || request.SessionID != opened.ID() {
		t.Fatalf("request = %+v", request)
	}

	if err := opened.Respond(ctx, request.ID, interaction.Answer{Text: "Friday"}); err != nil {
		t.Fatal(err)
	}

	if status, err := current.Wait(ctx); err != nil || status != execution.Completed {
		t.Fatalf("execution = %s, %v", status, err)
	}

	if model.CallCount() != 2 {
		t.Fatalf("model calls = %d, want a follow-up after answering", model.CallCount())
	}

	for _, message := range model.CallAt(1).Messages {
		for _, result := range message.ToolResults() {
			if result.Call.ID == call.ID && result.Error == "" && reflect.DeepEqual(result.Output.Structured, map[string]any{"text": "Friday"}) {
				return
			}
		}
	}

	t.Fatal("the next model call did not receive the user's answer")
}

func TestExecutorConsumesSteeringBeforeNextModelCall(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	started := make(chan struct{})
	releaseTool := make(chan struct{})

	release := sync.OnceFunc(func() { close(releaseTool) })
	defer release()

	wait := adktool.MustNew("wait", "Wait for release", func(run *kit.RunContext, _ struct{}) (string, error) {
		close(started)

		select {
		case <-releaseTool:
			return "tool finished", nil
		case <-run.Done():
			return "", run.Err()
		}
	})
	call := kit.NewToolCall("call", "wait", nil)
	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewToolCallContent(call)), FinishReason: kit.FinishReasonToolCall,
		}},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("steering handled")), FinishReason: kit.FinishReasonStop,
		}},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("queued work handled")), FinishReason: kit.FinishReasonStop,
		}},
	)
	opened, store := newSteeringAgentSession(ctx, t, model, contribute(agent.Contribution{Tools: []kit.Tool{wait}}))

	first, err := opened.Execute(ctx, execution.NewRequest(agent.ExecutorName, kit.NewUserMessage(kit.NewTextContent("initial"))))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	ordinary, err := opened.Execute(ctx, execution.NewRequest(agent.ExecutorName, kit.NewUserMessage(kit.NewTextContent("later"))))
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{"focus on scheduling", "also inspect cancellation"} {
		message := kit.NewUserMessage(kit.NewTextContent(text))
		message.Metadata = map[string]string{"reference": text}

		if err := opened.Steer(ctx, execution.NewRequest(agent.ExecutorName, message)); err != nil {
			t.Fatal(err)
		}
	}

	release()

	if status, err := ordinary.Wait(ctx); err != nil || status != execution.Completed {
		t.Fatalf("queued execution = %s, %v", status, err)
	}

	if status, err := first.Status(); err != nil || status != execution.Completed {
		t.Fatalf("original execution = %s, %v", status, err)
	}

	model.AssertCallCount(t, 3)

	messages := model.CallAt(1).Messages
	if len(messages) != 5 || messages[2].Role != kit.RoleTool || messages[3].TextContent().Text != "focus on scheduling" || messages[4].TextContent().Text != "also inspect cancellation" {
		t.Fatalf("steering was not delivered after tool results: %+v", messages)
	}

	stored, err := store.List(ctx, "session", 0)
	if err != nil {
		t.Fatal(err)
	}

	deliveries := 0

	executionIDs := make(map[string]bool)
	for _, value := range stored {
		if value.Type == execution.EntryType {
			executionIDs[value.ExecutionID] = true
		}

		if value.Type != agent.MessageEntryType {
			continue
		}

		var message kit.Message
		if err := json.Unmarshal(value.Payload, &message); err != nil {
			t.Fatal(err)
		}

		text := kit.ContentsText(message.Content)
		if text == "focus on scheduling" || text == "also inspect cancellation" {
			deliveries++

			if message.Metadata["reference"] != text {
				t.Fatalf("steering metadata = %v for %q", message.Metadata, text)
			}

			if value.ExecutionID != first.ID() {
				t.Fatalf("steering changed execution identity: %+v", value)
			}
		}
	}

	if deliveries != 2 || len(executionIDs) != 2 {
		t.Fatalf("steering deliveries = %d, executions = %d", deliveries, len(executionIDs))
	}
}

func TestExecutorQueuesSteeringThatMissesLastBoundary(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	started := make(chan struct{})
	releaseModel := make(chan struct{})

	release := sync.OnceFunc(func() { close(releaseModel) })
	defer release()

	firstRequest := true
	gate := adkagent.WithOnModelRequestReady(func(run *kit.RunContext, _ kit.ModelRequest) (bool, error) {
		if firstRequest {
			firstRequest = false

			close(started)

			select {
			case <-releaseModel:
			case <-run.Done():
				return false, run.Err()
			}
		}

		return false, nil
	})
	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("first finished")), FinishReason: kit.FinishReasonStop,
		}},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("follow-up finished")), FinishReason: kit.FinishReasonStop,
		}},
	)
	opened, _ := newSteeringAgentSession(ctx, t, model, contribute(agent.Contribution{Options: []adkagent.Option{gate}}))

	first, err := opened.Execute(ctx, execution.NewRequest(agent.ExecutorName, kit.NewUserMessage(kit.NewTextContent("initial"))))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	late := kit.NewUserMessage(kit.NewTextContent("late steering"))
	late.Metadata = map[string]string{"reference": "late"}

	if err := opened.Steer(ctx, execution.NewRequest(agent.ExecutorName, late)); err != nil {
		t.Fatal(err)
	}

	release()

	if status, err := first.Wait(ctx); err != nil || status != execution.Completed {
		t.Fatalf("first execution = %s, %v", status, err)
	}

	records, err := opened.Entries(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}

	var queued execution.Record
	for _, value := range records {
		if value.Type == execution.EntryType && value.ExecutionID != first.ID() {
			if err := json.Unmarshal(value.Payload, &queued); err != nil {
				t.Fatal(err)
			}

			break
		}
	}

	var input kit.Message
	if err := json.Unmarshal(queued.Input, &input); err != nil || !reflect.DeepEqual(input, late) {
		t.Fatalf("fallback input = %+v, %v", input, err)
	}

	next, err := opened.Execution(ctx, queued.ID)
	if err != nil {
		t.Fatal(err)
	}

	if status, err := next.Wait(ctx); err != nil || status != execution.Completed {
		t.Fatalf("fallback execution = %s, %v", status, err)
	}

	model.AssertCallCount(t, 2)

	if messages := model.CallAt(1).Messages; len(messages) != 3 || messages[1].TextContent().Text != "first finished" || messages[2].TextContent().Text != "late steering" {
		t.Fatalf("late steering did not use normal queue delivery: %+v", messages)
	}
}

func newSteeringAgentSession(ctx context.Context, t *testing.T, model kit.Model, contributors ...agent.Contributor) (*session.Session, *entry.MemoryStore) {
	t.Helper()

	states := state.NewMemoryStore()
	if err := states.Save(ctx, state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	store := entry.NewMemoryStore()
	registry := execution.NewRegistry()
	registry.Register(agent.ExecutorName, agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}, agent.WithContributors(contributors...))))

	events := event.NewBroker("session", store)
	interactions := interaction.NewBroker(ctx, "session", events)

	opened, err := session.New(ctx, "session", state.New(states, "session"), store, events, interactions, registry)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(opened.Close)

	return opened, store
}

func TestExecutorContinuesConversationAcrossExecutions(t *testing.T) {
	t.Parallel()

	usages := []kit.Usage{{InputTokens: 10, OutputTokens: 2}, {InputTokens: 20, OutputTokens: 4}}
	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("first response")), FinishReason: kit.FinishReasonStop, Usage: usages[0],
		}},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("second response")), FinishReason: kit.FinishReasonStop, Usage: usages[1],
		}},
	)
	store := &countingStore{Store: entry.NewMemoryStore()}
	broker := event.NewBroker("session-1", store)
	executor := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))

	executionIDs := []string{"execution-1", "execution-2"}
	for i, input := range []string{"first input", "second input"} {
		params := execution.ExecuteParams{SessionID: "session-1", ExecutionID: executionIDs[i], Input: agentInput(t, input), Entries: store, Events: broker}
		if err := executor.Execute(t.Context(), params); err != nil {
			t.Fatal(err)
		}
	}

	if store.lists != len(executionIDs) {
		t.Fatalf("history scans = %d, want one per model request", store.lists)
	}

	var sent []string
	for _, message := range model.CallAt(1).Messages {
		sent = append(sent, message.TextContent().Text)
	}

	if !slices.Equal(sent, []string{"first input", "first response", "second input"}) {
		t.Fatalf("second request messages = %q", sent)
	}

	entries, err := store.List(t.Context(), "session-1", 0)
	if err != nil || len(entries) != 6 {
		t.Fatalf("entries = %+v, error = %v, want input, response and finish per execution", entries, err)
	}

	types := []string{agent.MessageEntryType, agent.MessageEntryType, agent.FinishEntryType}
	for i, value := range entries {
		if value.Type != types[i%3] || value.ExecutionID != executionIDs[i/3] {
			t.Fatalf("entry %d = %+v, want %s from %s", i, value, types[i%3], executionIDs[i/3])
		}
	}

	for i, value := range []entry.Entry{entries[1], entries[4]} {
		var response kit.Message
		if err := json.Unmarshal(value.Payload, &response); err != nil || response.Usage != usages[i] {
			t.Fatalf("%s response = %s, error = %v, want usage %+v", executionIDs[i], value.Payload, err, usages[i])
		}
	}
}

func TestExecutorPublishesAgentEvents(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t, kittest.ModelResult{
		Events: []kit.ModelEvent{kit.NewModelContentDeltaEvent(kit.NewTextContent("hello"))},
		Response: kit.ModelResponse{
			Message:      kit.NewModelMessage(kit.NewTextContent("hello")),
			FinishReason: kit.FinishReasonStop,
		},
	})
	store := entry.NewMemoryStore()
	broker := event.NewBroker("session-1", store)

	subscription, err := broker.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(subscription.Close)

	params := execution.ExecuteParams{SessionID: "session-1", ExecutionID: "execution-1", Input: agentInput(t, "hi"), Entries: store, Events: broker}
	if err := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model})).Execute(t.Context(), params); err != nil {
		t.Fatal(err)
	}

	for i, wantType := range []string{agent.MessageEntryType, agent.EventType, agent.MessageEntryType, agent.EventType} {
		received := receiveEvent(t, subscription)
		if received.Type != wantType || received.ExecutionID != "execution-1" {
			t.Fatalf("event %d = %+v, want %s from execution-1", i, received, wantType)
		}

		if i != 1 {
			continue
		}

		var delta kit.AgentEvent
		if err := json.Unmarshal(received.Payload, &delta); err != nil {
			t.Fatal(err)
		}

		if delta.Content == nil || delta.Content.Text == nil || delta.Content.Text.Text != "hello" {
			t.Fatalf("content delta = %+v, want hello", delta)
		}
	}
}

func TestExecutorRepairsToolCallAfterEventDeliveryFails(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	defer events.Close()

	failure := errors.New("event delivery failed")
	call := kit.NewToolCall("call-1", "write", nil)
	tool := kittest.NewTool(t, "write", "Write a file")
	model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message: kit.NewModelMessage(kit.NewToolCallContent(call)), FinishReason: kit.FinishReasonToolCall,
	}})
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model},
		agent.WithContributors(contribute(agent.Contribution{Tools: []kit.Tool{tool}})),
	)

	err := agent.NewExecutor(factory).Execute(ctx, execution.ExecuteParams{
		SessionID:   "session",
		ExecutionID: "work",
		Input:       agentInput(t, "write"),
		Entries:     store,
		Events:      failingPublisher{Publisher: events, cancel: cancel, err: failure},
	})
	if !errors.Is(err, failure) {
		t.Fatalf("Execute() = %v, want delivery failure", err)
	}

	tool.AssertNeverCalled(t)

	messages, err := agent.NewHistory("session", "work", store, events).Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(messages) != 3 {
		t.Fatalf("expected input, tool call and missing result, got %+v", messages)
	}

	results := messages[2].ToolResults()
	if len(results) != 1 || results[0].Call.ID != call.ID || results[0].Error == "" {
		t.Fatalf("missing tool result = %+v", results)
	}
}

func TestFinishAfterValidationOrTurnEndFails(t *testing.T) {
	t.Parallel()

	failure := errors.New("turn end failed")
	schema := adkagent.WithOutputSchema(kit.OutputSchema{Name: "report", Schema: map[string]any{"type": "object"}})

	for _, test := range []struct {
		name   string
		reason kit.FinishReason
		option adkagent.Option
		want   error
	}{
		{"turn end", kit.FinishReasonStop, adkagent.WithOnTurnEnd(func(*kit.RunContext) error { return failure }), failure},
		{"invalid output", kit.FinishReasonStop, schema, kit.ErrInvalidOutput},
		{"truncated output", kit.FinishReasonMaxTokens, schema, kit.ErrInvalidOutput},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := reportModel(t, test.reason)
			factory := agent.New(kit.AgentConfig{}, staticModelResolver{model},
				agent.WithContributors(contribute(agent.Contribution{Options: []adkagent.Option{test.option}})),
			)
			executor := agent.NewExecutor(factory)
			params := reportParams(t, entry.NewMemoryStore())

			err := executor.Execute(t.Context(), params)
			if !errors.Is(err, test.want) {
				t.Fatalf("Execute() = %v, want %v", err, test.want)
			}

			resumeErr := executor.Execute(t.Context(), params)
			if test.reason == kit.FinishReasonMaxTokens {
				if !strings.Contains(err.Error(), "truncated") || resumeErr == nil || !strings.Contains(resumeErr.Error(), "truncated") {
					t.Fatalf("expected truncation on execution and resume, got %v and %v", err, resumeErr)
				}
			} else if resumeErr == nil || !strings.Contains(resumeErr.Error(), "not confirmed") {
				t.Fatalf("resume = %v, want unconfirmed completion", resumeErr)
			}

			model.AssertCallCount(t, 1)
		})
	}
}

func TestFinishWriteFailurePreservesReasonAndPartialWork(t *testing.T) {
	t.Parallel()

	failure := errors.New("finish unavailable")
	store := &failingStore{Store: entry.NewMemoryStore(), failingType: agent.FinishEntryType, failure: failure}
	params := reportParams(t, store)
	model := reportModel(t, kit.FinishReasonMaxTokens)
	executor := agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))

	err := executor.Execute(t.Context(), params)
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("Execute() = %v, want storage and truncation errors", err)
	}

	if err := executor.Execute(t.Context(), params); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("resume = %v, want unconfirmed completion", err)
	}

	messages, err := agent.NewHistory(params.SessionID, params.ExecutionID, store, params.Events).Messages(t.Context())
	if err != nil || len(messages) != 2 || kit.ContentsText(messages[1].Content) != "report so far" {
		t.Fatalf("saved messages = %+v, %v", messages, err)
	}

	model.AssertCallCount(t, 1)
}

func reportModel(t *testing.T, reason kit.FinishReason) *kittest.Model {
	t.Helper()

	return kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message:      kit.NewModelMessage(kit.NewTextContent("report so far")),
		FinishReason: reason,
	}})
}

func reportParams(t *testing.T, store entry.Store) execution.ExecuteParams {
	t.Helper()

	events := event.NewBroker("session", store)
	t.Cleanup(events.Close)

	return execution.ExecuteParams{
		SessionID: "session", ExecutionID: "report", Input: agentInput(t, "write a report"), Entries: store, Events: events,
	}
}

type failingPublisher struct {
	event.Publisher
	cancel context.CancelFunc
	err    error
}

func (p failingPublisher) Emit(ctx context.Context, executionID, eventType string, payload any) error {
	if value, ok := payload.(kit.AgentEvent); ok && value.Type == kit.EventMessage {
		p.cancel()

		return p.err
	}

	return p.Publisher.Emit(ctx, executionID, eventType, payload)
}

type countingStore struct {
	entry.Store
	lists int
}

func (s *countingStore) List(ctx context.Context, sessionID string, afterID uint64) ([]entry.Entry, error) {
	s.lists++

	return s.Store.List(ctx, sessionID, afterID)
}

type failingStore struct {
	entry.Store
	failingType string
	failure     error
}

func (s *failingStore) Append(ctx context.Context, sessionID string, values ...entry.Entry) ([]entry.Entry, error) {
	for _, value := range values {
		if value.Type == s.failingType {
			return nil, s.failure
		}
	}

	return s.Store.Append(ctx, sessionID, values...)
}

func agentInput(t *testing.T, text string) json.RawMessage {
	t.Helper()

	encoded, err := json.Marshal(kit.NewUserMessage(kit.NewTextContent(text)))
	if err != nil {
		t.Fatal(err)
	}

	return encoded
}
