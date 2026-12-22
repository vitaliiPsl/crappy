package model

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
	"github.com/vitaliiPsl/crappy-adk/providers"
)

func TestRegistryPreservesLogicalProviderID(t *testing.T) {
	t.Parallel()

	registry, err := NewRegistry([]Provider{{ID: "work", API: "openai"}}, t.TempDir())
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}

	resolved, err := registry.Resolve(t.Context(), "work", "model-id")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if got, want := resolved.Config().Provider, "work"; got != want {
		t.Fatalf("model provider = %q, want %q", got, want)
	}

	if got, want := resolved.Config().ID, "model-id"; got != want {
		t.Fatalf("model ID = %q, want %q", got, want)
	}
}

func TestRegistryRejectsUnsupportedAPI(t *testing.T) {
	t.Parallel()

	_, err := NewRegistry([]Provider{{ID: "provider", API: "unsupported"}}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "unsupported API") {
		t.Fatalf("NewRegistry() error = %v, want unsupported API error", err)
	}
}

func TestConfiguredAPIKeyEnvironmentVariableIsRequired(t *testing.T) {
	const environmentVariable = "CRAPPY_TEST_MISSING_API_KEY"

	t.Setenv(environmentVariable, "")

	registry, err := NewRegistry([]Provider{{
		ID:        "provider",
		API:       "openai",
		APIKeyEnv: environmentVariable,
	}}, t.TempDir())
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}

	_, err = registry.Resolve(t.Context(), "provider", "model")
	if err == nil {
		t.Fatal("Resolve() error = nil, want missing environment variable error")
	}

	if errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("Resolve() error = %v, want provider creation error", err)
	}
}

func TestConfiguredAPIKeyTakesPrecedence(t *testing.T) {
	t.Parallel()

	registry, err := NewRegistry([]Provider{{
		ID:        "provider",
		API:       "openai",
		APIKey:    "key",
		APIKeyEnv: "CRAPPY_TEST_MISSING_API_KEY",
	}}, t.TempDir())
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}

	if _, err := registry.Resolve(t.Context(), "provider", "model"); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
}

func TestRegistryRejectsInvalidOAuthProviders(t *testing.T) {
	t.Parallel()

	for _, provider := range []Provider{
		{ID: "work", API: "openai", OAuth: "unknown"},
		{ID: "work", API: "openai", OAuth: "chatgpt"},
		{ID: "work", API: "google", OAuth: "chatgpt"},
		{ID: "work", API: "chatgpt", OAuth: "chatgpt", BaseURL: "https://example.com"},
		{ID: "work", API: "chatgpt", OAuth: "chatgpt", APIKey: "key"},
		{ID: "work", API: "chatgpt", OAuth: "chatgpt", APIKeyEnv: "KEY"},
	} {
		if _, err := NewRegistry([]Provider{provider}, t.TempDir()); err == nil {
			t.Fatalf("accepted invalid provider %+v", provider)
		}
	}
}

func TestChatGPTUsesCurrentCredentialsForEachRequest(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unrelated")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer access" || r.Header.Get("ChatGPT-Account-Id") != "" || r.Header.Get("Originator") != "" {
			t.Errorf("unexpected ChatGPT request to %s", r.URL)
		}

		var body struct {
			Tools       []struct{ Type string }
			Stream      bool
			Store       *bool
			Temperature *float64
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tools) != 1 || body.Tools[0].Type != "namespace" || !body.Stream || body.Store == nil || *body.Store || body.Temperature != nil {
			t.Errorf("unexpected subscription request: %+v, %v", body, err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: " + `{"type":"response.completed","response":{"status":"completed","output":[]}}` + "\n\n"))
	}))
	t.Cleanup(server.Close)

	provider := Provider{ID: "work", API: "chatgpt", OAuth: "chatgpt"}
	api := func(id string, options ...providers.ModelOption) (kit.Model, error) {
		var configured providers.ModelOptions
		for _, option := range options {
			option(&configured)
		}

		if configured.BaseURL != "https://api.openai.com/v1" || configured.Credentials == nil {
			t.Fatal("missing ChatGPT endpoint or credentials")
		}

		return apis[provider.API](id, append(options, providers.WithBaseURL(server.URL))...)
	}

	directory := t.TempDir()

	factory, err := newProviderFactory(provider, api, directory)
	if err != nil {
		t.Fatal(err)
	}

	model, err := factory(t.Context(), "test-model")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Generate(t.Context(), kit.ModelRequest{}); !errors.Is(err, kit.ErrAuthentication) {
		t.Fatalf("before login = %v", err)
	}

	data := []byte(`{"client_id":"issued","subject":"user","token":{"access_token":"access","expiry":"2099-01-01T00:00:00Z","scope":"resource.invoke chatgpt.tokens.use.direct"}}`)
	if err := os.WriteFile(filepath.Join(directory, "work.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	request := kit.ModelRequest{
		Tools:  []kit.Tool{kittest.NewTool(t, "test", "test")},
		Config: kit.GenerationConfig{Temperature: new(float32(0.4))},
	}

	if _, err := model.Generate(t.Context(), request); err != nil {
		t.Fatal(err)
	}
}
