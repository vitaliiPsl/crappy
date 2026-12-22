package oauth

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/oauth"
)

func NewLoginHandler(
	config mcp.ServerConfig,
	store *oauth.Store[Credential],
	tokens oauth2.TokenSource,
	callback *oauth.Callback,
) (*auth.AuthorizationCodeHandler, error) {
	redirectURL := callback.URL()

	return auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName:              "crappy",
				RedirectURIs:            []string{redirectURL},
				TokenEndpointAuthMethod: "none",
				GrantTypes:              []string{"authorization_code", "refresh_token"},
				ResponseTypes:           []string{"code"},
			},
		},
		RedirectURL:              redirectURL,
		RequestRefreshToken:      true,
		InitialTokenSource:       tokens,
		AuthorizationCodeFetcher: codeFetcher(callback),
		NewTokenSource: func(_ context.Context, oauthConfig *oauth2.Config, token *oauth2.Token) (oauth2.TokenSource, error) {
			unlock, err := store.Lock(config.Name)
			if err != nil {
				return nil, err
			}
			defer unlock()

			credential := Credential{URL: config.URL, Config: *oauthConfig, Token: *token}
			if err := store.Save(config.Name, credential); err != nil {
				return nil, err
			}

			return NewTokenSource(store, config), nil
		},
	})
}

func codeFetcher(callback *oauth.Callback) auth.AuthorizationCodeFetcher {
	return func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		query, err := callback.Fetch(ctx, args.URL)
		if err != nil {
			return nil, err
		}

		return &auth.AuthorizationResult{
			Code:  query.Get("code"),
			State: query.Get("state"),
			Iss:   query.Get("iss"),
		}, nil
	}
}
