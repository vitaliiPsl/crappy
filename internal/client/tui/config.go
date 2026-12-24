package tui

import "github.com/vitaliipsl/crappy/internal/client/tui/theme"

type Config struct {
	Theme     string       `yaml:"theme" validate:"oneof=dark light dracula"`
	Colors    theme.Colors `yaml:"colors,omitempty"`
	Rendering string       `yaml:"rendering" validate:"oneof=markdown plain"`
}

func DefaultConfig() Config {
	return Config{
		Theme:     "dark",
		Rendering: "markdown",
	}
}
