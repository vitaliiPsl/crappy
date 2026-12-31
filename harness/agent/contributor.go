package agent

import (
	"context"

	adkagent "github.com/vitaliiPsl/crappy-adk/agent"
	"github.com/vitaliiPsl/crappy-adk/kit"
)

type BuildContext struct {
	BuildRequest
	Model   kit.Model
	ToolSet kit.ToolSet
}

type Contribution struct {
	Source       string
	Instructions []string
	Tools        []kit.Tool
	Options      []adkagent.Option

	// Wrap BuildContext.ToolSet before the agent registers any tools.
	ToolSet kit.ToolSet
}

// Contributor also runs when an agent is built only for inspection, so it must
// not mutate session data or execute work.
type Contributor interface {
	Contribute(context.Context, BuildContext) (Contribution, error)
}

type ContributorFunc func(context.Context, BuildContext) (Contribution, error)

func (fn ContributorFunc) Contribute(ctx context.Context, build BuildContext) (Contribution, error) {
	return fn(ctx, build)
}
