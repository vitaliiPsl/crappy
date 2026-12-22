package model

import (
	"context"
	"fmt"
	"os"

	"github.com/vitaliiPsl/crappy-adk/kit"
	adkprovider "github.com/vitaliiPsl/crappy-adk/providers"
	"github.com/vitaliiPsl/crappy-adk/providers/anthropic"
	"github.com/vitaliiPsl/crappy-adk/providers/chatgpt"
	"github.com/vitaliiPsl/crappy-adk/providers/google"
	"github.com/vitaliiPsl/crappy-adk/providers/openai"
)

type apiFactory func(string, ...adkprovider.ModelOption) (kit.Model, error)

var apis = map[string]apiFactory{
	"anthropic": anthropic.New,
	"chatgpt":   chatgpt.New,
	"google":    google.New,
	"openai":    openai.New,
}

func providerFactories(providers []Provider, credentialsPath string) (map[string]ProviderFactory, error) {
	configured := make(map[string]ProviderFactory, len(providers))

	for _, provider := range providers {
		api, exists := apis[provider.API]
		if !exists {
			return nil, fmt.Errorf("provider %q: unsupported API %q", provider.ID, provider.API)
		}

		factory, err := newProviderFactory(provider, api, credentialsPath)
		if err != nil {
			return nil, fmt.Errorf("provider %q: %w", provider.ID, err)
		}

		configured[provider.ID] = factory
	}

	return configured, nil
}

func newProviderFactory(provider Provider, api apiFactory, credentialsPath string) (ProviderFactory, error) {
	var options []adkprovider.ModelOption
	if provider.OAuth != "" {
		auth, err := ResolveOAuth(provider, credentialsPath)
		if err != nil {
			return nil, err
		}

		options = append(options, adkprovider.WithBaseURL(auth.BaseURL), adkprovider.WithCredentials(auth.Credentials))
	} else if provider.BaseURL != "" {
		options = append(options, adkprovider.WithBaseURL(provider.BaseURL))
	}

	if provider.APIKey != "" {
		options = append(options, adkprovider.WithAPIKey(provider.APIKey))
	}

	return func(_ context.Context, modelID string) (kit.Model, error) {
		config := kit.ModelConfig{ID: modelID, Provider: provider.ID}
		modelOptions := append([]adkprovider.ModelOption{adkprovider.WithModelConfig(config)}, options...)

		if provider.APIKey == "" && provider.APIKeyEnv != "" {
			key := os.Getenv(provider.APIKeyEnv)
			if key == "" {
				return nil, fmt.Errorf("environment variable %s is not set", provider.APIKeyEnv)
			}

			modelOptions = append(modelOptions, adkprovider.WithAPIKey(key))
		}

		return api(modelID, modelOptions...)
	}, nil
}
