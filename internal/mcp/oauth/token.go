package oauth

import (
	"context"
	"time"

	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/oauth"
)

type Credential struct {
	URL    string        `json:"url"`
	Config oauth2.Config `json:"config"`
	Token  oauth2.Token  `json:"token"`
}

type TokenSource struct {
	store  *oauth.Store[Credential]
	server string
	url    string
}

func NewTokenSource(store *oauth.Store[Credential], config mcp.ServerConfig) *TokenSource {
	return &TokenSource{store: store, server: config.Name, url: config.URL}
}

func (s *TokenSource) Token() (*oauth2.Token, error) {
	unlock, err := s.store.Lock(s.server)
	if err != nil {
		return nil, err
	}
	defer unlock()

	credential, err := s.load()
	if err != nil {
		return nil, err
	}

	if credential == nil {
		return nil, mcp.ErrAuthorizationRequired
	}

	if credential.Token.Valid() {
		return &credential.Token, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	token, err := credential.Config.TokenSource(ctx, &credential.Token).Token()
	if err != nil {
		return nil, err
	}

	credential.Token = *token
	if err := s.store.Save(s.server, *credential); err != nil {
		return nil, err
	}

	return token, nil
}

func (s *TokenSource) load() (*Credential, error) {
	credential, err := s.store.Load(s.server)
	if err != nil || credential == nil || credential.URL != s.url {
		return nil, err
	}

	return credential, nil
}
