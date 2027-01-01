package instructions

import (
	"context"
	"fmt"
	"strings"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

const localGuidance = `Each file applies to its directory and descendants. More specific guidance takes precedence within its directory. Follow the user's instructions when they conflict with local guidance.
Before working in a subdirectory, check for additional AGENTS.md or CLAUDE.md files.`

type Contributor struct {
	source *Source
}

func NewContributor(source *Source) *Contributor {
	return &Contributor{source: source}
}

func (c *Contributor) Contribute(ctx context.Context, build agent.BuildContext) (agent.Contribution, error) {
	directory, err := workdir.Resolve(ctx, build.State)
	if err != nil {
		return agent.Contribution{}, err
	}

	var output strings.Builder
	if global := c.source.Global(); len(global) > 0 {
		output.WriteString("## User instructions")
		writeFiles(&output, global)
	}

	if local := c.source.Local(directory); len(local) > 0 {
		fmt.Fprintf(&output, "\n\n## Local instructions\n\n%s", localGuidance)
		writeFiles(&output, local)
	}

	if output.Len() == 0 {
		return agent.Contribution{}, nil
	}

	return agent.Contribution{
		Source:       "File instructions",
		Instructions: []string{strings.TrimSpace(output.String())},
	}, nil
}

func writeFiles(output *strings.Builder, files []kit.Instruction) {
	for _, file := range files {
		fmt.Fprintf(output, "\n\n### %s\n\n%s", file.Source, file.Text)
	}
}
