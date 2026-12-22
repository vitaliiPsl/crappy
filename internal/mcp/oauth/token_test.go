package oauth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/oauth"
)

func TestTokenSourceFollowsNewLogin(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	store := oauth.NewStore[Credential](directory)
	server := serveAuthorization(t)
	config := storeExpiredCredential(t, store, server.URL)
	tokens := NewTokenSource(oauth.NewStore[Credential](directory), config)

	login := Credential{URL: config.URL, Token: oauth2.Token{AccessToken: "new-login"}}
	if err := store.Save(config.Name, login); err != nil {
		t.Fatal(err)
	}

	if token, err := tokens.Token(); err != nil || token.AccessToken != "new-login" {
		t.Errorf("expected the new login, got %v, %v", token, err)
	}

	if saved, err := store.Load(config.Name); err != nil || saved == nil || saved.Token.AccessToken != "new-login" {
		t.Fatalf("new login overwritten: %v, %v", saved, err)
	}

	if err := store.Delete(config.Name); err != nil {
		t.Fatal(err)
	}

	if _, err := tokens.Token(); !errors.Is(err, mcp.ErrAuthorizationRequired) {
		t.Fatalf("deleted credential = %v", err)
	}

	login.URL = "https://other.example.com/mcp"
	if err := store.Save(config.Name, login); err != nil {
		t.Fatal(err)
	}

	if _, err := tokens.Token(); !errors.Is(err, mcp.ErrAuthorizationRequired) {
		t.Fatalf("credential for another URL = %v", err)
	}
}

func TestTokenSourcesShareRefresh(t *testing.T) {
	t.Parallel()

	var refreshes atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refreshes.Add(1)

		if r.FormValue("refresh_token") != "refresh" {
			t.Error("unexpected refresh token")
		}

		writeJSON(w, map[string]any{"access_token": "access", "refresh_token": "rotated", "expires_in": 3600})
	}))
	t.Cleanup(server.Close)

	directory := t.TempDir()
	store := oauth.NewStore[Credential](directory)
	config := storeExpiredCredential(t, store, server.URL)

	var requests sync.WaitGroup
	for range 5 {
		tokens := NewTokenSource(oauth.NewStore[Credential](directory), config)
		requests.Go(func() {
			if token, err := tokens.Token(); err != nil || token.RefreshToken != "rotated" {
				t.Errorf("refreshed token = %+v, %v", token, err)
			}
		})
	}

	requests.Wait()

	if refreshes.Load() != 1 {
		t.Fatalf("refreshes = %d", refreshes.Load())
	}

	if stored, err := store.Load(config.Name); err != nil || stored == nil || !stored.Token.Valid() || stored.Token.RefreshToken != "rotated" {
		t.Fatalf("stored credential = %+v, %v", stored, err)
	}
}

func storeExpiredCredential(t *testing.T, store *oauth.Store[Credential], baseURL string) mcp.ServerConfig {
	t.Helper()

	config := mcp.ServerConfig{Name: "work", URL: baseURL + "/mcp"}

	expired := Credential{
		URL:    config.URL,
		Config: oauth2.Config{ClientID: "crappy-client", Endpoint: oauth2.Endpoint{TokenURL: baseURL + "/token"}},
		Token:  oauth2.Token{AccessToken: "access", RefreshToken: "refresh", Expiry: time.Now().Add(-time.Hour)},
	}
	if err := store.Save(config.Name, expired); err != nil {
		t.Fatal(err)
	}

	return config
}
