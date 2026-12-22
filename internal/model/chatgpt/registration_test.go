package chatgpt

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func TestLoginAndLogoutReachRunningModels(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	cli := NewCredentials("work", directory)
	daemon := NewCredentials("work", directory)
	auth := newTestIssuer(t)

	auth.login(t, cli)

	headers, err := daemon.Headers(t.Context())
	if err != nil || len(headers) != 1 || headers.Get("Authorization") != "Bearer access" {
		t.Fatalf("headers = %v, %v", headers, err)
	}

	if err := cli.Logout(tokenContext(t, auth.respond)); err != nil {
		t.Fatal(err)
	}

	if _, err := daemon.Headers(t.Context()); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("after logout = %v", err)
	}

	other := newTestIssuer(t)
	other.clientID = "second-client"
	other.subject = "second-account"
	other.login(t, NewCredentials("work", directory))

	if other.query.Get("ext_agent_host_id") != auth.query.Get("ext_agent_host_id") || other.query.Has("id_token_hint") {
		t.Fatal("expected a fresh registration on the same host")
	}

	saved, err := daemon.store.Load("work")
	if err != nil {
		t.Fatal(err)
	}

	if saved == nil || saved.ClientID != other.clientID || saved.Subject != other.subject {
		t.Fatal("second account was not registered")
	}

	if _, err := daemon.Headers(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestExpiredCodeRetriesWithIssuedClient(t *testing.T) {
	t.Parallel()
	c := NewCredentials("work", t.TempDir())
	auth := newTestIssuer(t)
	auth.invalid = "expired_code"
	auth.login(t, c)

	if auth.query.Get("client_id") != "issued" {
		t.Error("lost registration during retry")
	}
}

func TestLoginRetriesDeclinedPlanAccess(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	cli := NewCredentials("work", directory)
	daemon := NewCredentials("work", directory)
	auth := newTestIssuer(t)
	auth.invalid = "identity_only"

	err := cli.Login(tokenContext(t, auth.respond), auth.open)
	if !errors.Is(err, kit.ErrAuthentication) || auth.query.Has("prompt") {
		t.Fatalf("initial login = %v, prompt = %q", err, auth.query.Get("prompt"))
	}

	saved, err := daemon.store.Load("work")
	if err != nil {
		t.Fatal(err)
	}

	if saved == nil || saved.ClientID != auth.clientID || saved.Subject != auth.subject || saved.Token != nil {
		t.Fatal("expected only the verified registration to be retained")
	}

	if _, err := daemon.Headers(t.Context()); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("after decline = %v", err)
	}

	auth.invalid = ""
	auth.login(t, NewCredentials("work", directory))

	if auth.query.Get("prompt") != "consent" || auth.query.Has("id_token_hint") {
		t.Fatal("expected a new consent request without a token hint")
	}

	if _, err := daemon.Headers(t.Context()); err != nil {
		t.Fatal(err)
	}

	auth.login(t, cli)

	if auth.query.Has("prompt") {
		t.Fatal("ordinary login requested consent again")
	}
}

func TestLoginWithoutPlanAccessClearsActiveTokens(t *testing.T) {
	t.Parallel()

	c := NewCredentials("work", t.TempDir())
	auth := newTestIssuer(t)
	auth.login(t, c)

	auth.invalid = "scope"
	if err := c.Login(tokenContext(t, auth.respond), auth.open); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("login = %v", err)
	}

	saved, err := c.store.Load("work")
	if err != nil {
		t.Fatal(err)
	}

	if saved == nil || saved.Token != nil {
		t.Fatal("expected registration without tokens")
	}

	if _, err := c.Headers(t.Context()); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("after decline = %v", err)
	}
}

func TestLoginRejectsUnrelatedCallback(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ state, clientID, want string }{
		{"wrong", "issued", "state mismatch"},
		{"", "", "missing issued client ID"},
		{"", dynamicClient, "missing issued client ID"},
	} {
		c := NewCredentials("work", t.TempDir())

		err := c.Login(t.Context(), func(address string) {
			query := parseAuthorization(t, address)

			state := tc.state
			if state == "" {
				state = query.Get("state")
			}

			visitCallback(t, query.Get("redirect_uri"), state, tc.clientID)
		})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("login = %v, want %s", err, tc.want)
		}
	}
}

func TestFailedLoginPreservesActiveRegistration(t *testing.T) {
	t.Parallel()
	c := NewCredentials("work", t.TempDir())
	auth := newTestIssuer(t)
	auth.login(t, c)

	for _, field := range []string{"nonce", "aud", "iss", "sub", "exp", "signature", "client_id", "missing_access_token"} {
		t.Run(field, func(t *testing.T) {
			auth.invalid = field

			err := c.Login(tokenContext(t, auth.respond), auth.open)
			if auth.query.Get("id_token_hint") == "" {
				t.Error("missing returning login hint")
			}

			if err == nil {
				t.Fatalf("accepted invalid %s", field)
			}

			headers, err := c.Headers(t.Context())
			if err != nil || headers.Get("Authorization") != "Bearer access" {
				t.Fatalf("active credentials = %v, %v", headers, err)
			}
		})
	}
}

type testIssuer struct {
	t        *testing.T
	clientID string
	subject  string
	signer   jose.Signer
	keys     string
	query    url.Values
	invalid  string
}

func newTestIssuer(t *testing.T) *testIssuer {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}

	keys, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey}}})
	if err != nil {
		t.Fatal(err)
	}

	return &testIssuer{t: t, clientID: "issued", subject: "subject", signer: signer, keys: string(keys)}
}

func (a *testIssuer) login(t *testing.T, c *Credentials) {
	t.Helper()

	if err := c.Login(tokenContext(t, a.respond), a.open); err != nil {
		t.Fatal(err)
	}
}

func (a *testIssuer) open(address string) {
	query := parseAuthorization(a.t, address)

	host := query.Get("ext_agent_host_id")
	if !strings.HasPrefix(host, "urn:uuid:") || query.Get("nonce") == "" || query.Get("state") == "" || query.Get("code_challenge_method") != "S256" || query.Get("resource") != BaseURL || !strings.Contains(query.Get("scope"), planScope) {
		a.t.Fatal("incomplete authorization request")
	}

	clientID := a.clientID
	if a.query == nil {
		if query.Get("client_id") != dynamicClient || query.Get("agent_name_hint") != "Crappy" {
			a.t.Fatal("invalid initial registration")
		}
	} else {
		if query.Get("client_id") != a.clientID || query.Has("agent_name_hint") || host != a.query.Get("ext_agent_host_id") || query.Get("nonce") == a.query.Get("nonce") {
			a.t.Fatal("invalid returning login")
		}

		clientID = ""
	}

	if a.invalid == "client_id" {
		clientID = "different"
	}

	a.query = query
	visitCallback(a.t, query.Get("redirect_uri"), query.Get("state"), clientID)
}

func (a *testIssuer) respond(r *http.Request) (int, string) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		return 200, discovery
	case "/keys":
		if a.invalid == "signature" {
			return 200, `{"keys":[]}`
		}

		return 200, a.keys
	case "/revoke":
		return 200, ""
	case "/api/accounts/oauth/token":
		if a.invalid == "expired_code" {
			a.invalid = ""

			return 400, `{"error":"invalid_grant"}`
		}

		if r.FormValue("client_id") != a.clientID || r.FormValue("resource") != BaseURL || r.FormValue("code") != "test" || r.FormValue("redirect_uri") != a.query.Get("redirect_uri") || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != a.query.Get("code_challenge") {
			a.t.Fatal("invalid token exchange")
		}
	default:
		a.t.Fatalf("unexpected endpoint %s", r.URL)
	}

	claims := map[string]any{"iss": issuer, "aud": a.clientID, "sub": a.subject, "nonce": a.query.Get("nonce"), "exp": time.Now().Add(time.Hour).Unix()}

	scope := "openid resource.invoke chatgpt.tokens.use.direct"
	switch a.invalid {
	case "exp":
		claims["exp"] = 1
	case "scope":
		scope = "openid resource.invoke"
	case "nonce", "aud", "iss", "sub":
		claims[a.invalid] = "mismatch"
	}

	raw, err := jwt.Signed(a.signer).Claims(claims).Serialize()
	if err != nil {
		a.t.Fatal(err)
	}

	switch a.invalid {
	case "identity_only":
		return 200, fmt.Sprintf(`{"scope":"openid","id_token":%q}`, raw)
	case "missing_access_token":
		return 200, fmt.Sprintf(`{"scope":%q,"id_token":%q}`, scope, raw)
	}

	return 200, fmt.Sprintf(`{"access_token":"access","refresh_token":"refresh","expires_in":3600,"scope":%q,"id_token":%q}`, scope, raw)
}

func parseAuthorization(t *testing.T, address string) url.Values {
	t.Helper()

	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "auth.openai.com" || parsed.Path != "/api/accounts/authorize" {
		t.Fatalf("invalid authorization URL: %v", err)
	}

	return parsed.Query()
}

func visitCallback(t *testing.T, redirect, state, clientID string) {
	t.Helper()

	query := url.Values{"code": {"test"}, "state": {state}}
	if clientID != "" {
		query.Set("client_id", clientID)
	}

	response, err := http.Get(redirect + "?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()
}
