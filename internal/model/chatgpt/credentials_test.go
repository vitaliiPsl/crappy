package chatgpt

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

const discovery = `{"issuer":"https://auth.openai.com","id_token_signing_alg_values_supported":["ES256"],"jwks_uri":"https://auth.openai.com/keys","revocation_endpoint":"https://auth.openai.com/revoke"}`

func TestLogoutDeletesRegistrationOnRevocationFailure(t *testing.T) {
	t.Parallel()
	c := expiringCredentials(t, t.TempDir())

	ctx := tokenContext(t, func(r *http.Request) (int, string) {
		if r.URL.Path == "/revoke" {
			return 400, ""
		}

		return 200, discovery
	})
	if err := c.Logout(ctx); err == nil || !strings.Contains(err.Error(), "signed out locally") {
		t.Fatalf("logout = %v", err)
	}

	saved, err := c.store.Load("work")
	if err != nil {
		t.Fatal(err)
	}

	if saved != nil {
		t.Fatal("registration still present after logout")
	}

	if _, err := c.Headers(ctx); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("headers = %v", err)
	}
}

func TestConcurrentRequestsShareRefresh(t *testing.T) {
	t.Parallel()

	credentials := expiringCredentials(t, t.TempDir())

	var refreshes atomic.Int32

	ctx := tokenContext(t, func(r *http.Request) (int, string) {
		refreshes.Add(1)

		if r.FormValue("client_id") != "issued" || r.FormValue("resource") != BaseURL || r.FormValue("grant_type") != "refresh_token" || r.FormValue("refresh_token") != "refresh" {
			t.Error("incorrect refresh request")
		}

		return 200, `{"access_token":"new","refresh_token":"rotated","expires_in":3600}`
	})

	var requests sync.WaitGroup
	for range 5 {
		requests.Go(func() {
			headers, err := credentials.Headers(ctx)
			if err != nil || headers.Get("Authorization") != "Bearer new" {
				t.Errorf("headers = %v, %v", headers, err)
			}
		})
	}

	requests.Wait()

	saved, err := credentials.store.Load("work")
	if err != nil || saved == nil || saved.Token.RefreshToken != "rotated" || refreshes.Load() != 1 {
		t.Fatalf("saved = %+v, refreshes = %d, error = %v", saved, refreshes.Load(), err)
	}
}

func TestRefreshPreservesTokensOnTemporaryFailure(t *testing.T) {
	t.Parallel()

	credentials := expiringCredentials(t, t.TempDir())

	temporary := tokenContext(t, func(*http.Request) (int, string) { return 503, `{"error":"temporarily_unavailable"}` })
	if _, err := credentials.Headers(temporary); err == nil || errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("temporary failure = %v", err)
	}

	if saved, err := credentials.store.Load("work"); err != nil || saved == nil || saved.Token == nil {
		t.Fatalf("credential after temporary error = %+v, %v", saved, err)
	}
}

func TestRefreshClearsUnusableTokens(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name         string
		status       int
		body         string
		needsConsent bool
	}{
		{"expired", 400, `{"error":"invalid_grant"}`, false},
		{"reduced scope", 200, `{"access_token":"new","expires_in":3600,"scope":"openid"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			credentials := expiringCredentials(t, t.TempDir())
			ctx := tokenContext(t, func(*http.Request) (int, string) { return tc.status, tc.body })

			if _, err := credentials.Headers(ctx); !errors.Is(err, kit.ErrAuthentication) {
				t.Fatalf("headers = %v", err)
			}

			saved, err := credentials.store.Load("work")
			if err != nil {
				t.Fatal(err)
			}

			if saved == nil || saved.Token != nil || saved.ClientID != "issued" || saved.NeedsConsent != tc.needsConsent {
				t.Fatalf("registration after refresh = %+v", saved)
			}
		})
	}
}

func TestLogoutDuringRefresh(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	cli := NewCredentials("work", directory)
	daemon := expiringCredentials(t, directory)

	started := make(chan struct{})
	resume := make(chan struct{})
	ctx := tokenContext(t, func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			return 200, discovery
		case "/revoke":
			if r.FormValue("token") != "rotated" || r.FormValue("client_id") != "issued" || r.FormValue("token_type_hint") != "refresh_token" {
				t.Error("invalid revocation request")
			}

			return 200, ""
		}

		close(started)
		<-resume

		return 200, `{"access_token":"new","refresh_token":"rotated","expires_in":3600}`
	})

	result := make(chan error, 1)
	go func() {
		_, err := daemon.Headers(ctx)
		result <- err
	}()

	select {
	case <-started:
	case err := <-result:
		t.Fatalf("refresh did not start: %v", err)
	}

	logout := make(chan error, 1)
	go func() { logout <- cli.Logout(ctx) }()

	close(resume)

	if err := <-result; err != nil {
		t.Fatal(err)
	}

	if err := <-logout; err != nil {
		t.Fatal(err)
	}

	if _, err := daemon.Headers(ctx); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("after logout = %v", err)
	}
}

func expiringCredentials(t *testing.T, directory string) *Credentials {
	t.Helper()

	credentials := NewCredentials("work", directory)

	saved := registration{ClientID: "issued", Subject: "user",
		Token: &token{Scope: "resource.invoke chatgpt.tokens.use.direct", AccessToken: "old", RefreshToken: "refresh", Expiry: time.Now().Add(time.Minute)},
	}
	if err := credentials.store.Save("work", saved); err != nil {
		t.Fatal(err)
	}

	return credentials
}

type tokenTransport func(*http.Request) (int, string)

func (transport tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := transport(r)

	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func tokenContext(t *testing.T, transport tokenTransport) context.Context {
	t.Helper()

	return context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: transport})
}
