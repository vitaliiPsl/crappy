package authorization

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

type Contributor struct {
	policy Policy
}

func NewContributor(policy Policy) *Contributor {
	return &Contributor{policy: policy}
}

func (c *Contributor) Contribute(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
	return agent.Contribution{
		Options: []adkagent.Option{adkagent.WithOnToolCall(c.beforeToolCall(build.Interactions, build.ExecutionID))},
	}, nil
}

func (c *Contributor) beforeToolCall(prompter interaction.Prompter, executionID string) kit.OnToolCall {
	return func(run *kit.RunContext, call kit.ToolCall) error {
		switch c.policy.Decide(call.Name) {
		case Allow:
			return nil
		case Ask, Review:
			return requestApproval(run.Context, prompter, executionID, call)
		default:
			return fmt.Errorf("policy denied %q", call.Name)
		}
	}
}

func requestApproval(ctx context.Context, prompter interaction.Prompter, executionID string, call kit.ToolCall) error {
	arguments, err := json.MarshalIndent(call.Arguments, "", "  ")
	if err != nil {
		return fmt.Errorf("encode arguments for %q: %w", call.Name, err)
	}

	text := fmt.Sprintf("Allow %s once?", call.Name)
	if len(call.Arguments) > 0 {
		text += "\n" + string(arguments)
	}

	answer, err := prompter.Ask(ctx, executionID, interaction.Question{
		Text: text,
		Choices: []interaction.Choice{
			{ID: "deny", Label: "Deny"},
			{ID: "allow", Label: "Allow once"},
		},
	})
	if err != nil {
		return fmt.Errorf("request approval for %q: %w", call.Name, err)
	}

	if answer.ChoiceID != "allow" || answer.Text != "" {
		return fmt.Errorf("user did not approve %q", call.Name)
	}

	current, err := json.MarshalIndent(call.Arguments, "", "  ")
	if err != nil {
		return fmt.Errorf("verify arguments for %q: %w", call.Name, err)
	}

	if !bytes.Equal(current, arguments) {
		return fmt.Errorf("arguments for %q changed while awaiting approval", call.Name)
	}

	return nil
}
