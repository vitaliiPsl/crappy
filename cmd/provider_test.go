package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vitaliipsl/crappy/internal/settings"
)

func TestProviderCommandsUseConfiguredCredentials(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "settings.yaml")
	t.Setenv(settings.EnvPath, path)

	data := []byte(`credentials_path: providers
providers:
  - id: work
    api: chatgpt
    oauth: chatgpt
  - id: personal
    api: openai
    api_key_env: OPENAI_API_KEY
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := run(t.Context(), []string{"provider", "login", "missing"}); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("unknown provider = %v", err)
	}

	if err := run(t.Context(), []string{"provider", "login", "personal"}); err == nil || !strings.Contains(err.Error(), "does not use OAuth") {
		t.Fatalf("API key provider = %v", err)
	}

	credentials := filepath.Join(directory, "providers", "work.json")
	if err := os.MkdirAll(filepath.Dir(credentials), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(credentials, []byte(`{"client_id":"issued","subject":"user"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := run(t.Context(), []string{"provider", "logout", "work"}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(credentials); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("credential after logout = %v", err)
	}
}
