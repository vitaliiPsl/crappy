package assistant

import (
	"cmp"
	_ "embed"
	"strings"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/internal/config"
)

//go:embed identity.md
var defaultIdentity string

func New(cfg config.Config, models agent.ModelResolver, contributors ...agent.Contributor) *agent.Factory {
	cfg.Identity = cmp.Or(strings.TrimSpace(cfg.Identity), defaultIdentity)

	return agent.New(cfg.AgentConfig(), models, agent.WithContributors(contributors...))
}
