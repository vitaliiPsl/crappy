package authorization

import (
	"context"
	"maps"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/internal/tools/bash"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

type ReviewRequest struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
	Workdir   string         `json:"workdir"`
	Evidence  []Evidence     `json:"evidence"`
}

type Reviewer interface {
	Review(context.Context, ReviewRequest) (Decision, error)
}

func newReviewRequest(ctx context.Context, resolver *Resolver, build agent.BuildRequest, call kit.ToolCall) (ReviewRequest, error) {
	evidence, err := resolver.Resolve(ctx, build.SessionID, build.ExecutionID)
	if err != nil {
		return ReviewRequest{}, err
	}

	directory, err := workdir.Resolve(ctx, build.State)
	if err != nil {
		return ReviewRequest{}, err
	}

	arguments := call.Arguments
	if call.Name == bash.Name {
		arguments = maps.Clone(arguments)
		delete(arguments, "description")
	}

	return ReviewRequest{
		Tool:      call.Name,
		Arguments: arguments,
		Workdir:   directory,
		Evidence:  evidence,
	}, nil
}
