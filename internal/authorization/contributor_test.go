package authorization_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
	"github.com/vitaliiPsl/crappy-adk/x/history"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/authorization"
)

type prompts struct {
	interaction.Prompter
	ask func(interaction.Question) (interaction.Answer, error)
}

func (p prompts) Ask(_ context.Context, _ string, question interaction.Question) (interaction.Answer, error) {
	return p.ask(question)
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

	a := newAgent(t, authorization.DefaultPolicy(), build, send, first, second)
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
	a := newAgent(t, authorization.Policy{Default: authorization.Ask}, build, send, call)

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
			a := newAgent(t, authorization.Policy{Default: test.decision}, build, syncTool, call)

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

func newAgent(t *testing.T, policy authorization.Policy, build agent.BuildContext, tool kit.Tool, calls ...kit.ToolCall) kit.Agent {
	t.Helper()

	contribution, err := authorization.NewContributor(policy).Contribute(t.Context(), build)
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
