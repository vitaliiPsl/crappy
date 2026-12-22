package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/vitaliipsl/crappy/internal/model/chatgpt"

	"github.com/vitaliiPsl/crappy-adk/providers"
)

type OAuthCredentials interface {
	providers.CredentialsSource
	Login(ctx context.Context, open func(string)) error
	Logout(context.Context) error
}

type OAuth struct {
	BaseURL     string
	Credentials OAuthCredentials
}

type oauthProvider struct {
	api            string
	baseURL        string
	newCredentials func(providerID, path string) OAuthCredentials
}

var oauthProviders = map[string]oauthProvider{
	"chatgpt": {
		api:     chatgpt.API,
		baseURL: chatgpt.BaseURL,
		newCredentials: func(providerID, path string) OAuthCredentials {
			return chatgpt.NewCredentials(providerID, path)
		},
	},
}

func ResolveOAuth(provider Provider, credentialsPath string) (OAuth, error) {
	if provider.OAuth == "" {
		return OAuth{}, errors.New("provider does not use OAuth")
	}

	auth, ok := oauthProviders[provider.OAuth]
	if !ok {
		return OAuth{}, fmt.Errorf("unsupported OAuth provider %q", provider.OAuth)
	}

	switch {
	case provider.API != auth.api:
		return OAuth{}, fmt.Errorf("%s requires API %q", provider.OAuth, auth.api)
	case provider.BaseURL != "" && provider.BaseURL != auth.baseURL:
		return OAuth{}, fmt.Errorf("%s requires endpoint %q", provider.OAuth, auth.baseURL)
	case provider.APIKey != "" || provider.APIKeyEnv != "":
		return OAuth{}, errors.New("OAuth and API key settings are mutually exclusive")
	case credentialsPath == "":
		return OAuth{}, errors.New("provider credentials path is required")
	}

	return OAuth{
		BaseURL:     auth.baseURL,
		Credentials: auth.newCredentials(provider.ID, credentialsPath),
	}, nil
}
