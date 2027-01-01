package assistant

import (
	_ "embed"
	"strings"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/internal/config"
)

//go:embed instructions.md
var identity string

func New(cfg config.Config, models agent.ModelResolver, contributors ...agent.Contributor) *agent.Factory {
	instructions := strings.TrimSpace(identity)
	if user := strings.TrimSpace(cfg.Instructions); user != "" {
		instructions += "\n\n# User instructions\n\n" + user
	}

	return agent.New(cfg.AgentConfig(instructions), models, agent.WithContributors(contributors...))
}
