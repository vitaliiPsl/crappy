package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/token"
)

func TestCompactorCompact(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{{
		response: compactionResponse("current state", kit.Usage{
			InputTokens:  10,
			OutputTokens: 2,
		}),
	}}}

	compactor, err := NewCompactor(
		Config{Prompt: "summarize", MaxOutputTokens: 512, RetainedTokens: &retainNothing},
		staticModelResolver{model},
	)
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	compaction, err := compactor.Compact(context.Background(), nil, []kit.Message{
		kit.NewUserMessage(
			kit.NewTextContent("build a harness"),
		),
		kit.NewModelMessage(
			kit.NewThinkingContent("thinking-1", "private reasoning", "signature"),
			kit.NewTextContent("start with sessions"),
		),
	})
	if err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	if got, want := compaction.Objective, "current state"; got != want {
		t.Fatalf("Objective = %q, want %q", got, want)
	}

	if got, want := compaction.Usage, (kit.Usage{InputTokens: 10, OutputTokens: 2}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Usage = %#v, want %#v", got, want)
	}

	request := model.requests[0]
	if got, want := request.Instructions, "summarize"; got != want {
		t.Fatalf("Instructions = %q, want %q", got, want)
	}

	if request.Config.MaxOutputTokens == nil || *request.Config.MaxOutputTokens != 512 {
		t.Fatalf("MaxOutputTokens = %v, want 512", request.Config.MaxOutputTokens)
	}

	if request.OutputSchema == nil || request.OutputSchema.Name != "compaction" {
		t.Fatalf("OutputSchema = %#v, want compaction schema", request.OutputSchema)
	}

	input := request.Messages[0].TextContent().Text
	if !strings.Contains(input, "user:\nbuild a harness") ||
		!strings.Contains(input, "model:\nstart with sessions") {
		t.Fatalf("input = %q", input)
	}

	if strings.Contains(input, "private reasoning") {
		t.Fatalf("input contains discarded content: %q", input)
	}
}

func TestCompactorChunksAtModelTurnBoundaries(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{
		{err: kit.ErrContextLength},
		{response: compactionResponse("first compaction", kit.Usage{InputTokens: 10, OutputTokens: 2})},
		{response: compactionResponse("final compaction", kit.Usage{InputTokens: 8, OutputTokens: 2})},
	}}
	call := kit.NewToolCall("call-1", "search", map[string]any{"query": "session"})
	result := kit.NewToolResult(call, kit.NewToolOutput(kit.NewTextContent("found")), nil)
	messages := []kit.Message{
		kit.NewUserMessage(kit.NewTextContent("one")),
		kit.NewModelMessage(kit.NewTextContent("response one")),
		kit.NewUserMessage(kit.NewTextContent("two")),
		kit.NewModelMessage(kit.NewToolCallContent(call)),
		kit.NewToolMessage(kit.NewToolResultContent(result)),
		kit.NewUserMessage(kit.NewTextContent("three")),
		kit.NewModelMessage(kit.NewTextContent("response three")),
		kit.NewUserMessage(kit.NewTextContent("four")),
		kit.NewModelMessage(kit.NewTextContent("response four")),
	}

	resolveCalls := 0

	compactor, err := NewCompactor(Config{RetainedTokens: &retainNothing}, modelResolverFunc(func(
		_ context.Context,
	) (kit.Model, error) {
		resolveCalls++

		return model, nil
	}))
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	compaction, err := compactor.Compact(context.Background(), nil, messages)
	if err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	if got, want := compaction.Objective, "final compaction"; got != want {
		t.Fatalf("Objective = %q, want %q", got, want)
	}

	if got, want := compaction.Usage, (kit.Usage{InputTokens: 18, OutputTokens: 4}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Usage = %#v, want %#v", got, want)
	}

	if got, want := len(model.requests), 3; got != want {
		t.Fatalf("model calls = %d, want %d", got, want)
	}

	if got, want := resolveCalls, 1; got != want {
		t.Fatalf("Resolve() calls = %d, want %d", got, want)
	}

	firstChunk := model.requests[1].Messages[0].TextContent().Text
	if !strings.Contains(firstChunk, "[Tool result from search]\nfound") {
		t.Fatalf("first chunk omitted tool result:\n%s", firstChunk)
	}

	if strings.Contains(firstChunk, "response three") {
		t.Fatalf("first chunk crossed its model-turn boundary:\n%s", firstChunk)
	}

	secondChunk := model.requests[2].Messages[0].TextContent().Text
	if !strings.Contains(secondChunk, `"objective": "first compaction"`) ||
		!strings.Contains(secondChunk, "response four") {
		t.Fatalf("second chunk input:\n%s", secondChunk)
	}
}

func TestCompactorReturnsContextOverflowForSingleTurn(t *testing.T) {
	t.Parallel()

	usage := kit.Usage{InputTokens: 5}
	model := &compactionModel{results: []modelResult{{response: kit.ModelResponse{Usage: usage}, err: kit.ErrContextLength}}}

	compactor, err := NewCompactor(Config{RetainedTokens: &retainNothing}, staticModelResolver{model})
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	generated, err := compactor.Compact(context.Background(), nil, []kit.Message{
		kit.NewUserMessage(kit.NewTextContent("one")),
		kit.NewModelMessage(kit.NewTextContent("response one")),
	})
	if !errors.Is(err, ErrContextOverflow) {
		t.Fatalf("Compact() error = %v, want ErrContextOverflow", err)
	}

	if generated.Usage != usage {
		t.Fatalf("overflow usage lost: %+v", generated)
	}
}

func TestCompactorShrinksRejectedChunks(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{
		{err: kit.ErrContextLength},
		{err: kit.ErrContextLength},
		{response: compactionResponse("one", kit.Usage{InputTokens: 1})},
		{response: compactionResponse("two", kit.Usage{InputTokens: 1})},
		{response: compactionResponse("three", kit.Usage{InputTokens: 1})},
		{response: compactionResponse("four", kit.Usage{InputTokens: 1})},
	}}

	compactor, err := NewCompactor(Config{RetainedTokens: &retainNothing}, staticModelResolver{model})
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	var messages []kit.Message
	for _, value := range []string{"one", "two", "three", "four"} {
		messages = append(
			messages,
			kit.NewUserMessage(kit.NewTextContent("user "+value)),
			kit.NewModelMessage(kit.NewTextContent("model "+value)),
		)
	}

	compaction, err := compactor.Compact(context.Background(), nil, messages)
	if err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	if got, want := len(model.requests), 6; got != want {
		t.Fatalf("model calls = %d, want %d", got, want)
	}

	if got, want := compaction.Objective, "four"; got != want {
		t.Fatalf("Objective = %q, want %q", got, want)
	}

	if got, want := compaction.Usage.InputTokens, int64(4); got != want {
		t.Fatalf("Usage.InputTokens = %d, want %d", got, want)
	}

	for i, request := range model.requests[2:] {
		input := request.Messages[0].TextContent().Text
		if turns := strings.Count(input, "model:\n"); turns != 1 {
			t.Fatalf("successful request %d has %d model turns, want 1", i, turns)
		}
	}
}

func TestCompactorUpdatesPreviousCompaction(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{{
		response: compactionResponse("updated", kit.Usage{}),
	}}}

	compactor, err := NewCompactor(Config{RetainedTokens: &retainNothing}, staticModelResolver{model})
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	if _, err := compactor.Compact(
		context.Background(),
		&Compaction{Summary: Summary{Objective: "previous"}},
		[]kit.Message{kit.NewUserMessage(kit.NewTextContent("new work"))},
	); err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	input := model.requests[0].Messages[0].TextContent().Text
	if !strings.Contains(input, `"objective": "previous"`) ||
		!strings.Contains(input, "new work") {
		t.Fatalf("input = %q", input)
	}
}

func TestCompactorKeepFrom(t *testing.T) {
	t.Parallel()

	call := kit.NewToolCall("call-1", "search", map[string]any{})
	result := kit.NewToolResult(call, kit.NewToolOutput(kit.NewTextContent("found")), nil)
	messages := []kit.Message{
		kit.NewUserMessage(kit.NewTextContent("old")),
		kit.NewModelMessage(kit.NewToolCallContent(call)),
		kit.NewToolMessage(kit.NewToolResultContent(result)),
		kit.NewModelMessage(kit.NewTextContent("recent")),
	}

	estimator := token.NewCharacterEstimator()
	recent := token.EstimateMessage(estimator, messages[3])
	toolResult := token.EstimateMessage(estimator, messages[2])

	tests := []struct {
		name     string
		retained int
		want     int
	}{
		{name: "nothing fits", retained: 0, want: 4},
		{name: "last message", retained: recent, want: 3},
		{name: "never splits tool result from its call", retained: recent + toolResult, want: 3},
		{name: "always summarizes the first message", retained: 1 << 20, want: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			compactor, err := NewCompactor(
				Config{RetainedTokens: &test.retained},
				staticModelResolver{&compactionModel{}},
			)
			if err != nil {
				t.Fatalf("NewCompactor() error = %v", err)
			}

			if got := compactor.keepFrom(messages); got != test.want {
				t.Fatalf("keepFrom() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestCompactorDecodesSummary(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{{
		response: textResponse(`{
			"objective": "ship compaction",
			"progress": ["done: retained tail"],
			"context": ["harness/compaction/compactor.go"],
			"next": ["evaluate compactions"]
		}`, kit.Usage{}),
	}}}

	compactor, err := NewCompactor(Config{}, staticModelResolver{model})
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	compaction, err := compactor.Compact(context.Background(), nil, []kit.Message{
		kit.NewUserMessage(kit.NewTextContent("work")),
	})
	if err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	want := Summary{
		Objective: "ship compaction",
		Progress:  []string{"done: retained tail"},
		Context:   []string{"harness/compaction/compactor.go"},
		Next:      []string{"evaluate compactions"},
	}
	if !reflect.DeepEqual(compaction.Summary, want) {
		t.Fatalf("Summary = %#v, want %#v", compaction.Summary, want)
	}
}

func TestCompactorRejectsInvalidSummary(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"not json":        "plain text",
		"empty objective": `{"objective": " ", "progress": [], "context": [], "next": []}`,
	}

	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := &compactionModel{results: []modelResult{{response: textResponse(text, kit.Usage{})}}}

			compactor, err := NewCompactor(Config{}, staticModelResolver{model})
			if err != nil {
				t.Fatalf("NewCompactor() error = %v", err)
			}

			if _, err := compactor.Compact(context.Background(), nil, []kit.Message{
				kit.NewUserMessage(kit.NewTextContent("work")),
			}); err == nil {
				t.Fatal("Compact() error = nil, want error")
			}
		})
	}
}

func TestCompactorRetainsRecentMessages(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{{
		response: compactionResponse("summary", kit.Usage{}),
	}}}
	retained := 1 << 20

	compactor, err := NewCompactor(Config{RetainedTokens: &retained}, staticModelResolver{model})
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	compaction, err := compactor.Compact(context.Background(), nil, []kit.Message{
		kit.NewUserMessage(kit.NewTextContent("summarized")),
		kit.NewModelMessage(kit.NewTextContent("retained")),
	})
	if err != nil {
		t.Fatalf("Compact() error = %v", err)
	}

	want := []kit.Message{kit.NewModelMessage(kit.NewTextContent("retained"))}
	if !reflect.DeepEqual(compaction.Retained, want) {
		t.Fatalf("Retained = %#v, want %#v", compaction.Retained, want)
	}

	if compaction.TokensBefore <= 0 || compaction.TokensAfter <= 0 {
		t.Fatalf("tokens = %d → %d, want positive estimates", compaction.TokensBefore, compaction.TokensAfter)
	}

	input := model.requests[0].Messages[0].TextContent().Text
	if strings.Contains(input, "retained") {
		t.Fatalf("input contains retained message: %q", input)
	}
}

func TestCompactorRejectsEmptyMessages(t *testing.T) {
	t.Parallel()

	compactor, err := NewCompactor(Config{}, staticModelResolver{&compactionModel{}})
	if err != nil {
		t.Fatalf("NewCompactor() error = %v", err)
	}

	if _, err := compactor.Compact(context.Background(), nil, nil); err == nil {
		t.Fatal("Compact() error = nil, want error")
	}
}

var retainNothing = 0

type modelResult struct {
	response kit.ModelResponse
	err      error
}

type compactionModel struct {
	results  []modelResult
	requests []kit.ModelRequest
}

func (m *compactionModel) Config() kit.ModelConfig {
	return kit.ModelConfig{ID: "compaction"}
}

func (m *compactionModel) Generate(
	_ context.Context,
	request kit.ModelRequest,
) (kit.ModelResponse, error) {
	m.requests = append(m.requests, request)
	if len(m.results) == 0 {
		return kit.ModelResponse{}, errors.New("unexpected model call")
	}

	result := m.results[0]
	m.results = m.results[1:]

	return result.response, result.err
}

func (m *compactionModel) Stream(
	ctx context.Context,
	request kit.ModelRequest,
) *kit.Stream[kit.ModelEvent, kit.ModelResponse] {
	return kit.NewStream(func(kit.Emitter[kit.ModelEvent]) (kit.ModelResponse, error) {
		return m.Generate(ctx, request)
	})
}

type staticModelResolver struct {
	model kit.Model
}

func (r staticModelResolver) Resolve(context.Context) (kit.Model, error) {
	return r.model, nil
}

type modelResolverFunc func(context.Context) (kit.Model, error)

func (fn modelResolverFunc) Resolve(ctx context.Context) (kit.Model, error) {
	return fn(ctx)
}

func compactionResponse(objective string, usage kit.Usage) kit.ModelResponse {
	summary, _ := json.Marshal(Summary{Objective: objective})

	return textResponse(string(summary), usage)
}

func textResponse(text string, usage kit.Usage) kit.ModelResponse {
	return kit.ModelResponse{
		Message:      kit.NewModelMessage(kit.NewTextContent(text)),
		FinishReason: kit.FinishReasonStop,
		Usage:        usage,
	}
}

func TestCompactorPreservesUsageOnInvalidOutput(t *testing.T) {
	t.Parallel()

	usage := kit.Usage{InputTokens: 10, OutputTokens: 3}
	model := &compactionModel{results: []modelResult{{response: textResponse("invalid json", usage)}}}

	compactor, err := NewCompactor(Config{}, staticModelResolver{model})
	if err != nil {
		t.Fatal(err)
	}

	generated, err := compactor.Compact(context.Background(), nil, []kit.Message{kit.NewUserMessage(kit.NewTextContent("work"))})
	if err == nil {
		t.Fatal("expected invalid output error")
	}

	if generated.Usage != usage {
		t.Fatalf("observed usage lost: %+v", generated)
	}
}

func TestCompactorPreservesUsageWhenLaterChunkFails(t *testing.T) {
	t.Parallel()

	model := &compactionModel{results: []modelResult{
		{response: kit.ModelResponse{Usage: kit.Usage{InputTokens: 4}}, err: kit.ErrContextLength},
		{response: compactionResponse("partial", kit.Usage{InputTokens: 10, OutputTokens: 2})},
		{response: textResponse("invalid", kit.Usage{InputTokens: 5, OutputTokens: 1})},
	}}

	compactor, err := NewCompactor(Config{RetainedTokens: &retainNothing}, staticModelResolver{model})
	if err != nil {
		t.Fatal(err)
	}

	var messages []kit.Message

	for range 4 {
		messages = append(messages, kit.NewUserMessage(kit.NewTextContent("work")), kit.NewModelMessage(kit.NewTextContent("response")))
	}

	generated, err := compactor.Compact(context.Background(), nil, messages)
	if err == nil {
		t.Fatal("expected later chunk error")
	}

	if generated.Usage != (kit.Usage{InputTokens: 19, OutputTokens: 3}) {
		t.Fatalf("chunk usage lost: %+v", generated)
	}
}

func TestCompactorRejectsUnconfirmedSummary(t *testing.T) {
	t.Parallel()

	response := compactionResponse("partial", kit.Usage{OutputTokens: 3})
	response.FinishReason = kit.FinishReasonUnknown
	model := &compactionModel{results: []modelResult{{response: response}}}

	compactor, err := NewCompactor(Config{}, staticModelResolver{model})
	if err != nil {
		t.Fatal(err)
	}

	result, err := compactor.Compact(t.Context(), nil, []kit.Message{kit.NewUserMessage(kit.NewTextContent("work"))})
	if err == nil || result.Objective != "" || result.Usage != response.Usage {
		t.Fatalf("unexpected summary = %+v, error = %v", result, err)
	}
}
