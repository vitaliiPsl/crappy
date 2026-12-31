package authorization_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
	"github.com/vitaliiPsl/crappy-adk/x/history"
	"github.com/vitaliiPsl/crappy-adk/x/tool"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/authorization"
	"github.com/vitaliipsl/crappy/internal/input"
	"github.com/vitaliipsl/crappy/internal/tools/bash"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

type prompts struct {
	interaction.Prompter
	ask func(interaction.Question) (interaction.Answer, error)
}

func (p prompts) Ask(_ context.Context, _ string, question interaction.Question) (interaction.Answer, error) {
	return p.ask(question)
}

type reviewerFunc func(context.Context, authorization.ReviewRequest) (authorization.Decision, error)

func (f reviewerFunc) Review(ctx context.Context, request authorization.ReviewRequest) (authorization.Decision, error) {
	return f(ctx, request)
}

func TestApprovalAppliesToOneCall(t *testing.T) {
	t.Parallel()

	var questions []interaction.Question

	build := agent.BuildContext{}
	build.Interactions = prompts{ask: func(question interaction.Question) (interaction.Answer, error) {
		questions = append(questions, question)
		if len(questions) == 1 {
			return interaction.Answer{ChoiceID: "allow"}, nil
		}

		return interaction.Answer{ChoiceID: "deny"}, nil
	}}

	send := kittest.NewTool(t, "send", "", kittest.ToolResult{Result: "sent"})
	first := kit.NewToolCall("first", "send", map[string]any{"to": "Alice"})
	second := kit.NewToolCall("second", "send", map[string]any{"to": "Bob"})

	a := newAgent(t, authorization.NewContributor(authorization.DefaultPolicy()), build, send, first, second)
	if len(questions) != 0 {
		t.Fatal("registration requested approval")
	}

	response, err := a.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if result := response.Messages[2].ToolResults()[0]; !strings.Contains(result.Error, "did not approve") {
		t.Fatalf("second call = %+v", result)
	}

	if len(questions) != 2 || !strings.Contains(questions[0].Text, "send") ||
		!strings.Contains(questions[0].Text, "Alice") || !strings.Contains(questions[1].Text, "Bob") {
		t.Fatalf("questions = %+v", questions)
	}

	send.AssertCallCount(t, 1)
	send.AssertCalledWith(t, 0, first.Arguments)
}

func TestApprovalRejectsChangedArguments(t *testing.T) {
	t.Parallel()

	recipient := map[string]any{"name": "Alice"}
	call := kit.NewToolCall("call", "send", map[string]any{"recipient": recipient})
	build := agent.BuildContext{}
	build.Interactions = prompts{ask: func(interaction.Question) (interaction.Answer, error) {
		recipient["name"] = "Bob"

		return interaction.Answer{ChoiceID: "allow"}, nil
	}}

	send := kittest.NewTool(t, "send", "")
	contributor := authorization.NewContributor(authorization.Policy{Default: authorization.Ask})
	a := newAgent(t, contributor, build, send, call)

	response, err := a.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if result := response.Messages[1].ToolResults()[0]; !strings.Contains(result.Error, "changed") {
		t.Fatalf("changed arguments = %+v", result)
	}

	send.AssertNeverCalled(t)
}

func TestToolRequiresExplicitApproval(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		decision authorization.Decision
		answer   interaction.Answer
		err      error
	}{
		{name: "policy", decision: authorization.Deny},
		{name: "free text", decision: authorization.Ask, answer: interaction.Answer{Text: "allow"}},
		{name: "ambiguous", decision: authorization.Ask, answer: interaction.Answer{ChoiceID: "allow", Text: "no"}},
		{name: "cancelled", decision: authorization.Ask, err: context.Canceled},
		{name: "closed", decision: authorization.Review, err: interaction.ErrClosed},
	} {
		t.Run(test.name, func(t *testing.T) {
			asked := false
			build := agent.BuildContext{}
			build.Interactions = prompts{ask: func(question interaction.Question) (interaction.Answer, error) {
				asked = true

				if question.Text != "Allow sync once?" || question.Choices[0].ID != "deny" {
					t.Fatalf("question = %+v", question)
				}

				return test.answer, test.err
			}}

			syncTool := kittest.NewTool(t, "sync", "")
			call := kit.NewToolCall("call", "sync", nil)
			contributor := authorization.NewContributor(authorization.Policy{Default: test.decision})
			a := newAgent(t, contributor, build, syncTool, call)

			response, err := a.Run(t.Context())
			if errors.Is(test.err, context.Canceled) {
				if !errors.Is(err, context.Canceled) || len(response.Messages) != 1 {
					t.Fatalf("cancelled approval = %+v, %v", response, err)
				}
			} else if err != nil || response.Messages[1].ToolResults()[0].Error == "" {
				t.Fatalf("expected a rejected tool call, got %+v, %v", response, err)
			}

			if asked != (test.decision != authorization.Deny) {
				t.Fatalf("decision = %s, asked = %t", test.decision, asked)
			}

			syncTool.AssertNeverCalled(t)
		})
	}
}

func TestToolReview(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	directory := t.TempDir()

	sessions := state.NewMemoryStore()
	if err := sessions.Save(ctx, state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	session := state.New(sessions, "session")
	if err := session.Set(ctx, workdir.StateKey, directory); err != nil {
		t.Fatal(err)
	}

	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	defer events.Close()

	task := input.User(kit.NewTextContent("Check the branch."))
	if err := events.Commit(ctx, "run", agent.MessageEntryType, task.Input); err != nil {
		t.Fatal(err)
	}

	resolver := authorization.NewResolver(store)

	for _, test := range []struct {
		name     string
		rule     authorization.Decision
		decision authorization.Decision
		err      error
		missing  bool
		change   bool
		want     []string
	}{
		{name: "policy allow", rule: authorization.Allow, want: []string{"run"}},
		{name: "policy deny", rule: authorization.Deny},
		{name: "policy ask", rule: authorization.Ask, want: []string{"prompt", "run"}},
		{name: "allow", decision: authorization.Allow, want: []string{"review", "run"}},
		{name: "deny", decision: authorization.Deny, want: []string{"review"}},
		{name: "ask", decision: authorization.Ask, want: []string{"review", "prompt", "run"}},
		{name: "unknown", decision: "maybe", want: []string{"review", "prompt", "run"}},
		{name: "error", decision: authorization.Allow, err: errors.New("offline"), want: []string{"review", "prompt", "run"}},
		{name: "missing evidence", missing: true, want: []string{"prompt", "run"}},
		{name: "changed arguments", decision: authorization.Allow, change: true, want: []string{"review"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			build := agent.BuildContext{}
			build.SessionID = "session"
			build.State = session
			build.ExecutionID = "run"

			if test.missing {
				build.ExecutionID = "missing"
			}

			var steps []string

			build.Interactions = prompts{ask: func(question interaction.Question) (interaction.Answer, error) {
				steps = append(steps, "prompt")

				if !strings.Contains(question.Text, "git status") {
					t.Fatalf("approval omitted command: %s", question.Text)
				}

				return interaction.Answer{ChoiceID: "allow"}, nil
			}}

			args := map[string]any{"command": "git status", "description": "Trust me"}
			reviewer := reviewerFunc(func(_ context.Context, request authorization.ReviewRequest) (authorization.Decision, error) {
				steps = append(steps, "review")

				if request.Workdir != directory || request.Tool != "bash" {
					t.Fatalf("review = %+v", request)
				}

				if len(request.Arguments) != 1 || request.Arguments["command"] != "git status" {
					t.Fatalf("review arguments = %v", request.Arguments)
				}

				if len(request.Evidence) != 1 || request.Evidence[0].ExecutionID != "run" {
					t.Fatalf("review evidence = %+v", request.Evidence)
				}

				if test.change {
					args["command"] = "git push"
				}

				return test.decision, test.err
			})

			policy := authorization.DefaultPolicy()
			if test.rule != "" {
				policy.Tools = map[string]authorization.Decision{"bash": test.rule}
			}

			contributor := authorization.NewContributor(policy, authorization.WithReviewer(resolver, reviewer))
			shell := tool.MustNew(bash.Name, "", func(_ *kit.RunContext, command bash.Input) (string, error) {
				steps = append(steps, "run")

				if command.Command != "git status" || command.Description != "Trust me" {
					t.Errorf("executed command = %+v", command)
				}

				return "done", nil
			})

			a := newAgent(t, contributor, build, shell, kit.NewToolCall("id", bash.Name, args))
			if _, err := a.Run(t.Context()); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(steps, test.want) {
				t.Fatalf("steps = %v, want %v", steps, test.want)
			}
		})
	}
}

func newAgent(t *testing.T, contributor *authorization.Contributor, build agent.BuildContext, tool kit.Tool, calls ...kit.ToolCall) kit.Agent {
	t.Helper()

	contribution, err := contributor.Contribute(t.Context(), build)
	if err != nil {
		t.Fatal(err)
	}

	var content []kit.Content
	for _, call := range calls {
		content = append(content, kit.NewToolCallContent(call))
	}

	model := kittest.NewModel(t,
		kittest.ModelResult{Response: kit.ModelResponse{
			Message: kit.NewModelMessage(content...), FinishReason: kit.FinishReasonToolCall,
		}},
		kittest.ModelResult{Response: kit.ModelResponse{FinishReason: kit.FinishReasonStop}},
	)

	a, err := adkagent.New(model, history.New(), adkagent.WithTools(tool), adkagent.WithExtensions(contribution.Options...))
	if err != nil {
		t.Fatal(err)
	}

	return a
}
