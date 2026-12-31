package settings

import (
	"github.com/vitaliiPsl/crappy-adk/x/retry"

	"github.com/vitaliipsl/crappy/internal/authorization"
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
	ConfigPath      string `yaml:"config_path,omitempty" validate:"required"`
	SessionsPath    string `yaml:"sessions_path,omitempty" validate:"required"`
	CredentialsPath string `yaml:"credentials_path,omitempty" validate:"required"`

	Providers []model.Provider `yaml:"providers" validate:"min=1,unique=ID,dive"`
	Retry     retry.Config     `yaml:"retry"`

	Tools         tools.Config         `yaml:"tools"`
	Authorization authorization.Policy `yaml:"authorization"`

	MCP        mcp.Config      `yaml:"mcp"`
	Memory     memory.Config   `yaml:"memory"`
	Scheduling schedule.Config `yaml:"scheduling"`

	TUI tui.Config `yaml:"tui"`
}

func defaults() Settings {
	return Settings{
		ConfigPath:      DefaultConfigPath,
		SessionsPath:    DefaultSessionsPath,
		CredentialsPath: DefaultCredentialsPath,

		Providers: model.DefaultProviders(),
		Retry:     retry.DefaultConfig(),

		Tools:         tools.DefaultConfig(),
		Authorization: authorization.DefaultPolicy(),

		MCP:        mcp.DefaultConfig(),
		Memory:     memory.DefaultConfig(),
		Scheduling: schedule.DefaultConfig(),

		TUI: tui.DefaultConfig(),
	}
}
