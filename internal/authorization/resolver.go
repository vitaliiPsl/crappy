package authorization

import (
	"context"
	"maps"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/internal/instructions"
	"github.com/vitaliipsl/crappy/internal/tools/bash"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

type ReviewRequest struct {
	Tool              string            `json:"tool"`
	Arguments         map[string]any    `json:"arguments"`
	Workdir           string            `json:"workdir"`
	UserInstructions  []kit.Instruction `json:"user_instructions,omitempty"`
	LocalInstructions []kit.Instruction `json:"local_instructions,omitempty"`
	Evidence          []Evidence        `json:"evidence"`
}

type Resolver struct {
	entries      entry.Store
	instructions *instructions.Source
}

func NewResolver(entries entry.Store, source *instructions.Source) *Resolver {
	return &Resolver{entries: entries, instructions: source}
}

func (r *Resolver) Resolve(ctx context.Context, build agent.BuildRequest, call kit.ToolCall) (ReviewRequest, error) {
	entries, err := r.entries.List(ctx, build.SessionID, 0)
	if err != nil {
		return ReviewRequest{}, err
	}

	evidence, err := resolveEvidence(entries, build.ExecutionID)
	if err != nil {
		return ReviewRequest{}, err
	}

	directory, err := workdir.Resolve(ctx, build.State)
	if err != nil {
		return ReviewRequest{}, err
	}

	return ReviewRequest{
		Tool:              call.Name,
		Arguments:         reviewArguments(call),
		Workdir:           directory,
		UserInstructions:  r.instructions.Global(),
		LocalInstructions: r.instructions.Local(directory),
		Evidence:          evidence,
	}, nil
}

func reviewArguments(call kit.ToolCall) map[string]any {
	if call.Name != bash.Name {
		return call.Arguments
	}

	arguments := maps.Clone(call.Arguments)
	delete(arguments, "description")

	return arguments
}
