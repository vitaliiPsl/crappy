package agent_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

func TestFactoryBuild(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t, kittest.ModelResult{
		Response: kit.ModelResponse{
			Message:      kit.NewModelMessage(kit.NewTextContent("hello")),
			FinishReason: kit.FinishReasonStop,
		},
	})
	baseTool := kittest.NewTool(t, "base", "Base capability")
	temperature := float32(0.3)
	maxOutputTokens := int32(1024)
	thinking := kit.ThinkingLevelHigh
	factory := agent.New(
		kit.AgentConfig{
			Instructions:    "Be concise.",
			Temperature:     &temperature,
			MaxOutputTokens: &maxOutputTokens,
			Thinking:        &thinking,
		},
		staticModelResolver{model},
		agent.WithContributors(contribute(agent.Contribution{Tools: []kit.Tool{baseTool}})),
	)

	built, err := factory.Build(t.Context(), testBuildRequest())
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	_, err = built.Run(t.Context(), kit.NewUserMessage(kit.NewTextContent("Hi")))
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	request := model.CallAt(0)
	if got, want := request.Instructions, "Be concise."; got != want {
		t.Fatalf("Instructions = %q, want %q", got, want)
	}

	if request.Config.Temperature == nil || *request.Config.Temperature != temperature {
		t.Fatalf("Temperature = %v, want %v", request.Config.Temperature, temperature)
	}

	if request.Config.MaxOutputTokens == nil || *request.Config.MaxOutputTokens != maxOutputTokens {
		t.Fatalf("MaxOutputTokens = %v, want %v", request.Config.MaxOutputTokens, maxOutputTokens)
	}

	if request.Config.Thinking == nil || *request.Config.Thinking != thinking {
		t.Fatalf("Thinking = %v, want %v", request.Config.Thinking, thinking)
	}

	if got, want := request.Tools, []kit.Tool{baseTool}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("Tools = %v, want %v", got, want)
	}
}

func TestFactoryReturnsNilAgentWhenConstructionFails(t *testing.T) {
	t.Parallel()

	tool := kittest.NewTool(t, "duplicate", "Duplicate capability")
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{kittest.NewModel(t)},
		agent.WithContributors(contribute(agent.Contribution{Tools: []kit.Tool{tool, tool}})),
	)

	built, err := factory.Build(t.Context(), testBuildRequest())
	if err == nil || built != nil {
		t.Fatalf("failed construction returned agent = %v, error = %v", built, err)
	}
}

func TestFactoryBuildsFreshAgents(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t)
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model})

	first, err := factory.Build(t.Context(), testBuildRequest())
	if err != nil {
		t.Fatalf("first Build() error = %v", err)
	}

	second, err := factory.Build(t.Context(), testBuildRequest())
	if err != nil {
		t.Fatalf("second Build() error = %v", err)
	}

	if first == second {
		t.Fatal("Build() returned the same Agent twice")
	}
}

func TestFactoryBuildsAgentThatInspectsWithoutRunning(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	model := kittest.NewModel(t)
	base := kittest.NewTool(t, "base", "Base capability")
	contributed := kittest.NewTool(t, "contributed", "Contributed capability")
	store := entry.NewMemoryStore()
	build := testBuildRequestOn(store)

	events := event.NewBroker(build.SessionID, store)
	defer events.Close()

	interactions := interaction.NewBroker(t.Context(), build.SessionID, events)
	defer interactions.Close()

	build.Interactions = interactions

	prior := kit.NewModelMessage(kit.NewToolCallContent(kit.NewToolCall("call-1", "base", nil)))
	if err := build.History.Append(ctx, prior); err != nil {
		t.Fatal(err)
	}

	before, err := store.List(ctx, build.SessionID, 0)
	if err != nil {
		t.Fatal(err)
	}

	contributions, toolSets := 0, 0
	factory := agent.New(kit.AgentConfig{Instructions: "base instructions"}, staticModelResolver{model},
		agent.WithToolSetFactory(func(received agent.BuildContext) (kit.ToolSet, error) {
			if !reflect.DeepEqual(received.BuildRequest, build) || received.Model != model {
				t.Fatalf("tool set received %+v, want the supplied request and model", received)
			}

			toolSets++

			return agent.NewToolSet(received), nil
		}),
		agent.WithContributors(
			contribute(agent.Contribution{Tools: []kit.Tool{base}}),
			agent.ContributorFunc(func(_ context.Context, received agent.BuildContext) (agent.Contribution, error) {
				contributions++

				if !reflect.DeepEqual(received.BuildRequest, build) || received.Model != model {
					t.Fatalf("contributor received %+v, want the supplied request and model", received)
				}

				return agent.Contribution{
					Source:       "workspace",
					Instructions: []string{"workspace guidance"},
					Tools:        []kit.Tool{contributed},
					Options: []adkagent.Option{
						adkagent.WithOnModelRequestReady(func(*kit.RunContext, kit.ModelRequest) (bool, error) {
							t.Fatal("inspection ran a readiness hook")

							return false, nil
						}),
					},
				}, nil
			}),
		),
	)

	loaded := inspect(t, factory, build)

	if loaded.InstructionsText() != "base instructions\n\n# workspace\n\nworkspace guidance" ||
		loaded.Instructions[0].Source != "" || loaded.Instructions[1].Source != "workspace" ||
		!reflect.DeepEqual(loaded.Tools, []kit.Tool{base, contributed}) ||
		!reflect.DeepEqual(loaded.Messages, []kit.Message{prior}) {
		t.Fatalf("inspected context = %+v", loaded)
	}

	after, err := store.List(ctx, build.SessionID, 0)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("inspection changed the session log: %+v, %v", after, err)
	}

	if contributions != 1 || toolSets != 1 {
		t.Fatalf("contributions=%d, tool sets=%d, want 1/1", contributions, toolSets)
	}

	model.AssertNeverCalled(t)
	base.AssertNeverCalled(t)
	contributed.AssertNeverCalled(t)
}

func TestFactoryPutsConfiguredInstructionsBeforeContributionsInOrder(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t)
	factory := agent.New(kit.AgentConfig{Instructions: "persona"}, staticModelResolver{model},
		agent.WithContributors(
			contribute(agent.Contribution{Source: "policy", Instructions: []string{"base"}}),
			contribute(agent.Contribution{Source: "first contributor", Instructions: []string{" first ", ""}}),
			contribute(agent.Contribution{Source: "last contributor", Instructions: []string{"second"}}),
		),
	)

	loaded := inspect(t, factory, testBuildRequest())

	if loaded.InstructionsText() != "persona\n\n# policy\n\nbase\n\n# first contributor\n\nfirst\n\n# last contributor\n\nsecond" {
		t.Fatalf("instruction order = %+v", loaded.Instructions)
	}

	var sources []string
	for _, section := range loaded.Instructions {
		sources = append(sources, section.Source)
	}

	if !slices.Equal(sources, []string{"", "policy", "first contributor", "last contributor"}) {
		t.Fatalf("instruction sources = %v", sources)
	}

	model.AssertNeverCalled(t)
}

func TestFactoryBuildAppliesContributions(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t, kittest.ModelResult{
		Response: kit.ModelResponse{
			Message:      kit.NewModelMessage(kit.NewTextContent("hello")),
			FinishReason: kit.FinishReasonStop,
		},
	})
	store := entry.NewMemoryStore()
	buildRequest := testBuildRequestOn(store)
	contributedTool := kittest.NewTool(t, "search", "Search for information")

	type contextKey struct{}

	ctx := context.WithValue(t.Context(), contextKey{}, "value")
	contributor := agent.ContributorFunc(func(
		ctx context.Context,
		build agent.BuildContext,
	) (agent.Contribution, error) {
		if got, want := ctx.Value(contextKey{}), "value"; got != want {
			t.Fatalf("context value = %v, want %v", got, want)
		}

		if build.History != buildRequest.History {
			t.Fatal("BuildContext.History differs from the supplied history")
		}

		if got, want := build.SessionID, "session-1"; got != want {
			t.Fatalf("BuildContext.SessionID = %q, want %q", got, want)
		}

		if got, want := build.ExecutionID, "execution-1"; got != want {
			t.Fatalf("BuildContext.ExecutionID = %q, want %q", got, want)
		}

		if build.Model != model {
			t.Fatal("BuildContext.Model does not contain the factory model")
		}

		return agent.Contribution{
			Source:       "contributor",
			Instructions: []string{"Use tools when useful."},
			Tools:        []kit.Tool{contributedTool},
			Options:      []adkagent.Option{adkagent.WithTemperature(0.5)},
		}, nil
	})
	factory := agent.New(
		kit.AgentConfig{},
		staticModelResolver{model},
		agent.WithContributors(contributor),
	)

	built, err := factory.Build(ctx, buildRequest)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	_, err = built.Run(t.Context(), kit.NewUserMessage(kit.NewTextContent("Hi")))
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	request := model.CallAt(0)
	if got, want := request.Instructions, "# contributor\n\nUse tools when useful."; got != want {
		t.Fatalf("Instructions = %q, want %q", got, want)
	}

	if got, want := request.Tools, []kit.Tool{contributedTool}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("Tools = %v, want %v", got, want)
	}

	if request.Config.Temperature == nil || *request.Config.Temperature != 0.5 {
		t.Fatalf("Temperature = %v, want 0.5", request.Config.Temperature)
	}

	recorded, err := store.List(t.Context(), buildRequest.SessionID, 0)
	if err != nil || len(recorded) != 2 {
		t.Fatalf("recorded entries = %+v, error = %v, want input and response", recorded, err)
	}

	for _, value := range recorded {
		if value.Type != agent.MessageEntryType || value.ExecutionID != buildRequest.ExecutionID {
			t.Fatalf("agent did not append to the session history: %+v", value)
		}
	}
}

func TestFactoryBuildReturnsContributorError(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("contribution failed")
	factory := agent.New(
		kit.AgentConfig{},
		staticModelResolver{kittest.NewModel(t)},
		agent.WithContributors(
			agent.ContributorFunc(func(context.Context, agent.BuildContext) (agent.Contribution, error) {
				return agent.Contribution{}, wantErr
			}),
		),
	)

	if _, err := factory.Build(t.Context(), testBuildRequest()); !errors.Is(err, wantErr) {
		t.Fatalf("Build() error = %v, want %v", err, wantErr)
	}
}

func TestFactoryRegistersToolsInOrder(t *testing.T) {
	t.Parallel()

	base := kittest.NewTool(t, "base", "")
	plugin := kittest.NewTool(t, "plugin", "")
	contributed := kittest.NewTool(t, "contributed", "")
	extra := kittest.NewTool(t, "extra", "")

	var registered []kit.Tool

	prepare := func(_ agent.BuildContext, tool kit.Tool) (kit.Tool, error) {
		registered = append(registered, tool)

		return tool, nil
	}
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{kittest.NewModel(t)},
		agent.WithToolSetFactory(toolSetWith(prepare)),
		agent.WithContributors(
			contribute(agent.Contribution{
				Tools:   []kit.Tool{base},
				Options: []adkagent.Option{adkagent.WithTools(plugin)},
			}),
			contribute(agent.Contribution{Tools: []kit.Tool{contributed}}),
		),
	)

	if _, err := factory.Build(t.Context(), testBuildRequest(), adkagent.WithTools(extra)); err != nil {
		t.Fatal(err)
	}

	want := []kit.Tool{base, plugin, contributed, extra}
	if !slices.Equal(registered, want) {
		t.Fatalf("registered tools = %v, want %v", registered, want)
	}
}

func TestFactoryUsesPreparedTools(t *testing.T) {
	t.Parallel()

	call := kit.NewToolCall("call-1", "selected", nil)
	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewToolCallContent(call)), FinishReason: kit.FinishReasonToolCall,
		}},
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
		}},
	)
	selected := kittest.NewTool(t, "selected", "Selected tool")
	prepared := kittest.NewTool(t, "selected", "Prepared tool", kittest.ToolResult{Result: "prepared output"})
	prepare := func(build agent.BuildContext, tool kit.Tool) (kit.Tool, error) {
		if build.ExecutionID != "execution-1" || tool != selected {
			t.Fatalf("unexpected preparation: execution=%q, tool=%v", build.ExecutionID, tool)
		}

		return prepared, nil
	}
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model},
		agent.WithToolSetFactory(toolSetWith(prepare)),
		agent.WithContributors(contribute(agent.Contribution{Tools: []kit.Tool{selected}})),
	)

	preview := inspect(t, factory, testBuildRequest())

	if len(preview.Tools) != 1 || preview.Tools[0] != prepared {
		t.Fatalf("preview tools = %v, want prepared tool", preview.Tools)
	}

	built, err := factory.Build(t.Context(), testBuildRequest())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := built.Run(t.Context(), kit.NewUserMessage(kit.NewTextContent("use selected"))); err != nil {
		t.Fatal(err)
	}

	if model.CallAt(0).Tools[0] != prepared {
		t.Fatal("model request did not use the prepared tool")
	}

	prepared.AssertCallCount(t, 1)
	selected.AssertNeverCalled(t)
}

func TestFactoryPreparesToolsRegisteredByOptions(t *testing.T) {
	model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message:      kit.NewModelMessage(kit.NewToolCallContent(kit.NewToolCall("call", "plugin_tool", nil))),
		FinishReason: kit.FinishReasonToolCall,
	}}, kittest.ModelResult{Response: kit.ModelResponse{
		Message: kit.NewModelMessage(kit.NewTextContent("done")), FinishReason: kit.FinishReasonStop,
	}})
	original := kittest.NewTool(t, "plugin_tool", "original")
	prepared := kittest.NewTool(t, "plugin_tool", "prepared", kittest.ToolResult{Result: "ready"})
	prepare := func(_ agent.BuildContext, tool kit.Tool) (kit.Tool, error) {
		if tool != original {
			t.Fatal("unexpected tool registered")
		}

		return prepared, nil
	}
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model},
		agent.WithToolSetFactory(toolSetWith(prepare)),
		agent.WithContributors(contribute(agent.Contribution{Options: []adkagent.Option{adkagent.WithTools(original)}})),
	)

	built, err := factory.Build(t.Context(), testBuildRequest())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := built.Run(t.Context()); err != nil {
		t.Fatal(err)
	}

	if tools := model.CallAt(0).Tools; len(tools) != 1 || tools[0] != prepared {
		t.Fatal("option-registered tools bypassed preparation")
	}

	prepared.AssertCallCount(t, 1)
	original.AssertNeverCalled(t)
}

func TestFactoryReturnsToolSetCreationError(t *testing.T) {
	t.Parallel()

	failure := errors.New("cannot create tool set")
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{kittest.NewModel(t)},
		agent.WithToolSetFactory(func(agent.BuildContext) (kit.ToolSet, error) {
			return nil, failure
		}),
	)

	if _, err := factory.Build(t.Context(), testBuildRequest()); !errors.Is(err, failure) {
		t.Fatalf("Build() error = %v, want %v", err, failure)
	}
}

func TestFactoryReturnsToolRegistrationError(t *testing.T) {
	t.Parallel()

	failure := errors.New("cannot prepare tool")
	model := kittest.NewModel(t)
	prepare := func(agent.BuildContext, kit.Tool) (kit.Tool, error) {
		return nil, failure
	}
	factory := agent.New(kit.AgentConfig{}, staticModelResolver{model},
		agent.WithToolSetFactory(toolSetWith(prepare)),
		agent.WithContributors(contribute(agent.Contribution{Tools: []kit.Tool{kittest.NewTool(t, "lookup", "")}})),
	)

	if _, err := factory.Build(t.Context(), testBuildRequest()); !errors.Is(err, failure) {
		t.Fatalf("Build() error = %v, want preparation failure", err)
	}

	model.AssertNeverCalled(t)
}

func toolSetWith(middleware agent.ToolMiddleware) agent.ToolSetFactory {
	return func(build agent.BuildContext) (kit.ToolSet, error) {
		return agent.NewToolSet(build, middleware), nil
	}
}

func contribute(contribution agent.Contribution) agent.Contributor {
	return agent.ContributorFunc(func(context.Context, agent.BuildContext) (agent.Contribution, error) {
		return contribution, nil
	})
}

func inspect(t *testing.T, factory *agent.Factory, request agent.BuildRequest) kit.AgentContext {
	t.Helper()

	built, err := factory.Build(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}

	inspected, err := built.Context(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return inspected
}

type staticModelResolver struct {
	model kit.Model
}

func (r staticModelResolver) Resolve(context.Context) (kit.Model, error) {
	return r.model, nil
}

func testBuildRequest() agent.BuildRequest {
	return testBuildRequestOn(entry.NewMemoryStore())
}

func testBuildRequestOn(store entry.Store) agent.BuildRequest {
	return agent.BuildRequest{
		SessionID:   "session-1",
		ExecutionID: "execution-1",
		History:     agent.NewHistory("session-1", "execution-1", store, event.NewBroker("session-1", store)),
	}
}
