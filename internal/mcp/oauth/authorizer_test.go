package oauth

import (
	"errors"
	"net/http"
	"testing"

	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/oauth"
)

func TestAuthorizerUsesStoredCredential(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	store := oauth.NewStore[Credential](directory)
	config := mcp.ServerConfig{Name: "work", URL: "https://example.com/mcp"}

	if err := store.Save("work", Credential{URL: config.URL, Token: oauth2.Token{AccessToken: "access"}}); err != nil {
		t.Fatal(err)
	}

	handler, err := NewAuthorizer(directory).Handler(config)
	if err != nil {
		t.Fatal(err)
	}

	tokens, err := handler.TokenSource(t.Context())
	if err != nil || tokens == nil {
		t.Fatalf("token source = %v, %v", tokens, err)
	}

	if token, err := tokens.Token(); err != nil || token.AccessToken != "access" {
		t.Fatalf("stored token = %+v, %v", token, err)
	}
}

func TestAuthorizerIgnoresCredentialForAnotherURL(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	store := oauth.NewStore[Credential](directory)

	if err := store.Save("work", Credential{URL: "https://old.example.com/mcp", Token: oauth2.Token{AccessToken: "access"}}); err != nil {
		t.Fatal(err)
	}

	handler, err := NewAuthorizer(directory).Handler(mcp.ServerConfig{Name: "work", URL: "https://new.example.com/mcp"})
	if err != nil {
		t.Fatal(err)
	}

	if tokens, err := handler.TokenSource(t.Context()); tokens != nil || err != nil {
		t.Fatalf("token source for another URL = %v, %v", tokens, err)
	}
}

func TestAuthorizerWithoutCallbackRequiresLogin(t *testing.T) {
	t.Parallel()

	handler, err := NewAuthorizer(t.TempDir()).Handler(mcp.ServerConfig{Name: "work", URL: "https://example.com/mcp"})
	if err != nil {
		t.Fatal(err)
	}

	response := &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}
	if err := handler.Authorize(t.Context(), nil, response); !errors.Is(err, mcp.ErrAuthorizationRequired) {
		t.Fatalf("authorize = %v, want authorization required", err)
	}
}
