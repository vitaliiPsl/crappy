package chatgpt

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/oauth"
)

const (
	issuer        = "https://auth.openai.com"
	dynamicClient = "dynamic_agent_client"
	planScope     = "chatgpt.tokens.use.direct"
)

type registration struct {
	ClientID     string `json:"client_id"`
	Subject      string `json:"subject"`
	NeedsConsent bool   `json:"needs_consent,omitempty"`
	Token        *token `json:"token,omitempty"`
}

func (r *registration) authorize(ctx context.Context, open func(string), hostID string) error {
	callback, err := oauth.NewCallback(0, "/auth/callback", open)
	if err != nil {
		return err
	}

	defer func() { _ = callback.Close() }()

	state, nonce, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	address := r.authorizationURL(callback.URL(), hostID, state, nonce, verifier)

	query, err := callback.Fetch(ctx, address)
	if query != nil && query.Get("state") != state {
		return errors.New("authorization state mismatch")
	}

	if err != nil {
		return err
	}

	if source := query.Get("iss"); source != "" && source != issuer {
		return errors.New("ChatGPT issuer mismatch")
	}

	if err := r.acceptClientID(query.Get("client_id")); err != nil {
		return err
	}

	if query.Get("code") == "" {
		return errors.New("missing authorization code")
	}

	tokens, err := requestToken(ctx, r.ClientID, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {query.Get("code")},
		"code_verifier": {verifier},
		"redirect_uri":  {callback.URL()},
	})
	if err != nil {
		return fmt.Errorf("exchange authorization code: %w", err)
	}

	subject, err := verifyIdentity(ctx, tokens.IDToken, r.ClientID, nonce)
	if err != nil {
		return fmt.Errorf("verify ChatGPT identity: %w", err)
	}

	if r.Subject != "" && r.Subject != subject {
		return errors.New("ChatGPT account mismatch")
	}

	r.Subject, r.Token = subject, tokens

	return nil
}

func (r *registration) authorizationURL(redirect, hostID, state, nonce, verifier string) string {
	client := oauth2.Config{
		ClientID:    dynamicClient,
		RedirectURL: redirect,
		Endpoint:    oauth2.Endpoint{AuthURL: issuer + "/api/accounts/authorize"},
		Scopes:      []string{"openid", "profile", "email", "offline_access", "resource.invoke", planScope},
	}

	options := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.SetAuthURLParam("resource", BaseURL),
		oauth2.SetAuthURLParam("ext_agent_host_id", hostID),
	}
	if r.ClientID == "" {
		options = append(options, oauth2.SetAuthURLParam("agent_name_hint", "Crappy"))
	} else {
		client.ClientID = r.ClientID
		if r.NeedsConsent {
			options = append(options, oauth2.SetAuthURLParam("prompt", "consent"))
		} else if r.Token != nil && r.Token.IDToken != "" {
			options = append(options, oauth2.SetAuthURLParam("id_token_hint", r.Token.IDToken))
		}
	}

	return client.AuthCodeURL(state, options...)
}

func (r *registration) acceptClientID(issued string) error {
	if r.ClientID != "" && issued != "" && issued != r.ClientID {
		return errors.New("ChatGPT client ID mismatch")
	}

	if r.ClientID == "" {
		if issued == "" || issued == dynamicClient {
			return errors.New("missing issued client ID")
		}

		r.ClientID = issued
	}

	return nil
}

func verifyIdentity(ctx context.Context, raw, clientID, nonce string) (string, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return "", err
	}

	verifier := provider.Verifier(&oidc.Config{ClientID: clientID})

	identity, err := verifier.Verify(ctx, raw)
	if err != nil {
		return "", err
	}

	if identity.Nonce != nonce || identity.Subject == "" {
		return "", errors.New("invalid nonce or missing subject")
	}

	return identity.Subject, nil
}
