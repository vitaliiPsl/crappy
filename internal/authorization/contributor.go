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

type Option func(*Contributor)

func WithReviewer(resolver *Resolver, reviewer Reviewer) Option {
	return func(c *Contributor) {
		c.resolver = resolver
		c.reviewer = reviewer
	}
}

type Contributor struct {
	policy   Policy
	resolver *Resolver
	reviewer Reviewer
}

func NewContributor(policy Policy, options ...Option) *Contributor {
	c := &Contributor{policy: policy}
	for _, option := range options {
		option(c)
	}

	return c
}

func (c *Contributor) Contribute(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
	request := build.BuildRequest
	beforeToolCall := func(run *kit.RunContext, call kit.ToolCall) error {
		decision := c.policy.Decide(call.Name)
		switch decision {
		case Allow:
			return nil
		case Ask, Review:
			return c.authorize(run.Context, request, call, decision)
		default:
			return fmt.Errorf("policy denied %q", call.Name)
		}
	}

	return agent.Contribution{
		Options: []adkagent.Option{
			adkagent.WithOnToolCall(beforeToolCall),
		},
	}, nil
}

func (c *Contributor) authorize(ctx context.Context, build agent.BuildRequest, call kit.ToolCall, decision Decision) error {
	arguments, err := json.MarshalIndent(call.Arguments, "", "  ")
	if err != nil {
		return fmt.Errorf("encode arguments for %q: %w", call.Name, err)
	}

	if decision == Review {
		decision = c.review(ctx, build, call)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if decision == Deny {
		return fmt.Errorf("review denied %q", call.Name)
	}

	if decision != Allow {
		if err := requestApproval(ctx, build, call, arguments); err != nil {
			return err
		}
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

func (c *Contributor) review(ctx context.Context, build agent.BuildRequest, call kit.ToolCall) Decision {
	if c.reviewer == nil {
		return Ask
	}

	request, err := newReviewRequest(ctx, c.resolver, build, call)
	if err != nil {
		return Ask
	}

	decision, err := c.reviewer.Review(ctx, request)
	if err != nil {
		return Ask
	}

	return decision
}

func requestApproval(ctx context.Context, build agent.BuildRequest, call kit.ToolCall, arguments []byte) error {
	text := fmt.Sprintf("Allow %s once?", call.Name)
	if len(call.Arguments) > 0 {
		text += "\n" + string(arguments)
	}

	answer, err := build.Interactions.Ask(ctx, build.ExecutionID, interaction.Question{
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

	return nil
}
