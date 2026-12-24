package settings

import (
	"github.com/vitaliiPsl/crappy-adk/x/retry"

	"github.com/vitaliipsl/crappy/internal/client/tui"
	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/memory"
	"github.com/vitaliipsl/crappy/internal/model"
	"github.com/vitaliipsl/crappy/internal/schedule"
	"github.com/vitaliipsl/crappy/internal/tools"
)

const (
	EnvPath                = "CRAPPY_SETTINGS"
	DefaultPath            = "~/.crappy/settings.yaml"
	DefaultConfigPath      = "~/.crappy/config.yaml"
	DefaultSessionsPath    = "~/.crappy/sessions"
	DefaultCredentialsPath = "~/.crappy/providers"
)

type Settings struct {
	ConfigPath      string           `yaml:"config_path,omitempty" validate:"required"`
	SessionsPath    string           `yaml:"sessions_path,omitempty" validate:"required"`
	CredentialsPath string           `yaml:"credentials_path,omitempty" validate:"required"`
	MCP             mcp.Config       `yaml:"mcp"`
	Tools           tools.Config     `yaml:"tools"`
	Retry           retry.Config     `yaml:"retry"`
	Memory          memory.Config    `yaml:"memory"`
	Scheduling      schedule.Config  `yaml:"scheduling"`
	Providers       []model.Provider `yaml:"providers" validate:"min=1,unique=ID,dive"`

	TUI tui.Config `yaml:"tui"`
}

func defaults() Settings {
	return Settings{
		ConfigPath:      DefaultConfigPath,
		SessionsPath:    DefaultSessionsPath,
		CredentialsPath: DefaultCredentialsPath,
		MCP:             mcp.DefaultConfig(),
		Tools:           tools.DefaultConfig(),
		Retry:           retry.DefaultConfig(),
		Memory:          memory.DefaultConfig(),
		Scheduling:      schedule.DefaultConfig(),
		Providers:       model.DefaultProviders(),

		TUI: tui.DefaultConfig(),
	}
}
