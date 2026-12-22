package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var errExpiredGrant = errors.New("ChatGPT authorization expired")

type token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	IDToken      string    `json:"id_token,omitempty"`
	Scope        string    `json:"scope"`
	Expiry       time.Time `json:"expiry"`
}

func (t *token) authorized() bool {
	return t != nil && t.AccessToken != "" && t.hasPlanScopes()
}

func (t *token) hasPlanScopes() bool {
	scopes := strings.Fields(t.Scope)

	return slices.Contains(scopes, planScope) && slices.Contains(scopes, "resource.invoke")
}

func requestToken(ctx context.Context, clientID string, form url.Values) (*token, error) {
	form.Set("client_id", clientID)
	form.Set("resource", BaseURL)

	response, err := postForm(ctx, issuer+"/api/accounts/oauth/token", form)
	if err != nil {
		return nil, err
	}

	defer func() { _ = response.Body.Close() }()

	var result struct {
		token
		ExpiresIn int    `json:"expires_in"`
		Error     string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode token response (HTTP %d): %w", response.StatusCode, err)
	}

	switch result.Error {
	case "invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
		return nil, errExpiredGrant
	}

	if response.StatusCode != http.StatusOK || result.Error != "" {
		return nil, fmt.Errorf("ChatGPT token request failed (HTTP %d): %s", response.StatusCode, result.Error)
	}

	if form.Get("grant_type") == "authorization_code" && !result.hasPlanScopes() {
		return &result.token, nil
	}

	if result.AccessToken == "" || result.ExpiresIn <= 0 {
		return nil, errors.New("missing access token or expiry")
	}

	result.Expiry = time.Now().Add(time.Duration(result.ExpiresIn) * time.Second)

	return &result.token, nil
}

func revoke(ctx context.Context, clientID, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}

	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return err
	}

	var metadata struct {
		Endpoint string `json:"revocation_endpoint"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return err
	}

	if !strings.HasPrefix(metadata.Endpoint, issuer+"/") {
		return errors.New("invalid ChatGPT revocation endpoint")
	}

	form := url.Values{
		"client_id":       {clientID},
		"token":           {refreshToken},
		"token_type_hint": {"refresh_token"},
	}
	for attempt := 0; ; attempt++ {
		response, err := postForm(ctx, metadata.Endpoint, form)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}

			err = fmt.Errorf("revoke ChatGPT token: HTTP %d", response.StatusCode)
			if response.StatusCode < 500 {
				return err
			}
		}

		if attempt == 2 {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond << attempt):
		}
	}
}

func postForm(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client, _ := ctx.Value(oauth2.HTTPClient).(*http.Client)
	if client == nil {
		client = http.DefaultClient
	}

	return client.Do(request)
}
