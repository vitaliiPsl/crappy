package discovery

import (
	"context"

	"github.com/vitaliipsl/crappy/harness/agent"
)

type Contributor struct{}

func NewContributor() *Contributor {
	return &Contributor{}
}

func (*Contributor) Contribute(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
	set := NewToolSet(build.ToolSet)

	return agent.Contribution{
		Source: "Tool discovery",
		Instructions: []string{
			"If a tool is listed in the instructions but unavailable, load it by exact name with tool_load or find it with tool_search.",
		},
		Tools:   NewTools(set),
		ToolSet: set,
	}, nil
}
