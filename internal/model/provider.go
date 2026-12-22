package model

import (
	"context"
	"maps"
	"slices"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type ProviderFactory func(ctx context.Context, modelID string) (kit.Model, error)

type Provider struct {
	ID        string `yaml:"id" validate:"required"`
	API       string `yaml:"api" validate:"required"`
	BaseURL   string `yaml:"base_url,omitempty"`
	APIKey    string `yaml:"api_key,omitempty"`
	APIKeyEnv string `yaml:"api_key_env,omitempty"`
	OAuth     string `yaml:"oauth,omitempty"`
}

func DefaultProviders() []Provider {
	providers := []Provider{
		{ID: "anthropic", API: "anthropic", APIKeyEnv: "ANTHROPIC_API_KEY"},
		{ID: "google", API: "google", APIKeyEnv: "GOOGLE_API_KEY"},
		{ID: "openai", API: "openai", APIKeyEnv: "OPENAI_API_KEY"},
	}

	for _, name := range slices.Sorted(maps.Keys(oauthProviders)) {
		providers = append(providers, Provider{ID: name, API: oauthProviders[name].api, OAuth: name})
	}

	return providers
}
