package model

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
	"github.com/vitaliiPsl/crappy-adk/providers"
)

type testCredentials struct {
	providers.CredentialsSource
}

func (*testCredentials) Login(context.Context, func(string)) error { return nil }
func (*testCredentials) Logout(context.Context) error              { return nil }

func TestOAuthRegistration(t *testing.T) {
	const (
		name     = "example"
		endpoint = "https://example.com/api"
	)

	directory := t.TempDir()
	credentials := &testCredentials{providers.Static(http.Header{})}

	oauthProviders[name] = oauthProvider{
		api:     "google",
		baseURL: endpoint,
		newCredentials: func(id, path string) OAuthCredentials {
			if id != "work" || path != directory {
				t.Fatalf("credential storage = %q, %q", id, path)
			}

			return credentials
		},
	}
	t.Cleanup(func() { delete(oauthProviders, name) })

	provider := Provider{ID: name, API: "google", OAuth: name}
	if !slices.Contains(DefaultProviders(), provider) {
		t.Fatal("missing default provider")
	}

	provider.ID = "work"

	api := func(_ string, options ...providers.ModelOption) (kit.Model, error) {
		var configured providers.ModelOptions
		for _, option := range options {
			option(&configured)
		}

		if configured.BaseURL != endpoint || configured.Credentials != credentials || configured.Config.Provider != "work" {
			t.Fatalf("model options = %+v", configured)
		}

		return kittest.NewModel(t), nil
	}

	factory, err := newProviderFactory(provider, api, directory)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := factory(t.Context(), "model"); err != nil {
		t.Fatal(err)
	}
}
