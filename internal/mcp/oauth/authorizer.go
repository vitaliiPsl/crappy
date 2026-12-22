package oauth

import (
	"github.com/modelcontextprotocol/go-sdk/auth"
	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/oauth"
)

type Option func(*Authorizer)

func WithCallback(callback *oauth.Callback) Option {
	return func(a *Authorizer) {
		a.callback = callback
	}
}

type Authorizer struct {
	store    *oauth.Store[Credential]
	callback *oauth.Callback
}

func NewAuthorizer(credentialsPath string, options ...Option) *Authorizer {
	authorizer := &Authorizer{store: oauth.NewStore[Credential](credentialsPath)}
	for _, option := range options {
		option(authorizer)
	}

	return authorizer
}

func (a *Authorizer) Handler(config mcp.ServerConfig) (auth.OAuthHandler, error) {
	tokens, err := a.storedTokens(config)
	if err != nil {
		return nil, err
	}

	if a.callback == nil {
		return NewStoredCredentialsHandler(tokens), nil
	}

	return NewLoginHandler(config, a.store, tokens, a.callback)
}

func (a *Authorizer) storedTokens(config mcp.ServerConfig) (oauth2.TokenSource, error) {
	source := NewTokenSource(a.store, config)
	if credential, err := source.load(); err != nil || credential == nil {
		return nil, err
	}

	return source, nil
}
