package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	mcpoauth "github.com/vitaliipsl/crappy/internal/mcp/oauth"
	"github.com/vitaliipsl/crappy/internal/oauth"
	"github.com/vitaliipsl/crappy/internal/settings"
)

func TestMCPLoginUsesSelectedServerCredentials(t *testing.T) {
	var connected atomic.Bool

	handler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server {
		return mcpsdk.NewServer(&mcpsdk.Implementation{Name: "work", Version: "1"}, nil)
	}, nil)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/work" || r.Header.Get("Authorization") != "Bearer access" {
			t.Errorf("unexpected MCP request to %s or missing credentials", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		connected.Store(true)
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	directory := t.TempDir()
	path := filepath.Join(directory, "settings.yaml")
	t.Setenv(settings.EnvPath, path)

	data := fmt.Sprintf(`mcp:
  credentials_path: credentials
  servers:
    - name: personal
      url: %[1]s/personal
    - name: work
      url: %[1]s/work
`, server.URL)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	store := oauth.NewStore[mcpoauth.Credential](filepath.Join(directory, "credentials"))

	credential := mcpoauth.Credential{URL: server.URL + "/work", Token: oauth2.Token{AccessToken: "access"}}
	if err := store.Save("work", credential); err != nil {
		t.Fatal(err)
	}

	if err := run(t.Context(), []string{"mcp", "login", "missing"}); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("unknown MCP server = %v", err)
	}

	if err := run(t.Context(), []string{"mcp", "login", "work"}); err != nil {
		t.Fatal(err)
	}

	if !connected.Load() {
		t.Fatal("login did not connect to the selected server")
	}
}
