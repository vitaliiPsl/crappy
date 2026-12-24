package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vitaliiPsl/crappy-adk/x/retry"

	"github.com/vitaliipsl/crappy/internal/memory"
	"github.com/vitaliipsl/crappy/internal/model"
	"github.com/vitaliipsl/crappy/internal/schedule"
)

func TestLoadFileSeedsDefaults(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "settings.yaml")

	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}

	chatgpt := model.Provider{ID: "chatgpt", API: "chatgpt", OAuth: "chatgpt"}
	if !slices.Contains(loaded.Providers, chatgpt) || !slices.Equal(loaded.Providers, model.DefaultProviders()) {
		t.Fatalf("seeded providers = %+v", loaded.Providers)
	}

	if loaded.TUI.Rendering != "markdown" || loaded.TUI.Theme != "dark" {
		t.Fatalf("default TUI = %+v", loaded.TUI)
	}

	if !filepath.IsAbs(loaded.CredentialsPath) {
		t.Fatalf("CredentialsPath = %q, want absolute path", loaded.CredentialsPath)
	}

	if !filepath.IsAbs(loaded.ConfigPath) {
		t.Fatalf("ConfigPath = %q, want absolute path", loaded.ConfigPath)
	}

	if !filepath.IsAbs(loaded.SessionsPath) {
		t.Fatalf("SessionsPath = %q, want absolute path", loaded.SessionsPath)
	}

	if !filepath.IsAbs(loaded.Memory.Path) {
		t.Fatalf("Memory.Path = %q, want absolute path", loaded.Memory.Path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded settings: %v", err)
	}

	if !strings.Contains(string(data), "config_path:") {
		t.Fatalf("seeded settings = %q, want config path", data)
	}

	if !strings.Contains(string(data), "sessions_path:") {
		t.Fatalf("seeded settings = %q, want sessions path", data)
	}

	if !strings.Contains(string(data), "path: "+memory.DefaultPath) {
		t.Fatalf("seeded settings = %q, want default memory path", data)
	}

	if !strings.Contains(string(data), "timeout: 30s") {
		t.Fatalf("seeded settings = %q, want tool timeout", data)
	}

	if !strings.Contains(string(data), "max_output_bytes: 65536") {
		t.Fatalf("seeded settings = %q, want tool output limit", data)
	}

	if got, want := loaded.Retry, retry.DefaultConfig(); got != want {
		t.Fatalf("retry = %+v, want %+v", got, want)
	}

	if loaded.Scheduling != schedule.DefaultConfig() {
		t.Fatalf("schedule poll interval = %v", loaded.Scheduling.PollInterval)
	}

	if !strings.Contains(string(data), "max_attempts:") {
		t.Fatalf("seeded settings = %q, want retry settings", data)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat seeded settings: %v", err)
	}

	if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
		t.Fatalf("mode = %o, want %o", got, want)
	}
}

func TestLoadFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "settings.yaml")
	writeSettings(t, path, `
tui:
  rendering: plain
  theme: dracula
  colors:
    primary: "#123456"
scheduling:
  poll_interval: 250ms
mcp:
  connect_timeout: 2s
  servers:
    - name: work
      tools: [search]
      url: https://example.com/mcp
      headers:
        Authorization: Bearer ${WORK_TOKEN}
providers:
  - id: work
    api: openai
    base_url: https://example.com/v1
    api_key: work-key
  - id: personal
    api: anthropic
`)

	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}

	if got, want := len(loaded.Providers), 2; got != want {
		t.Fatalf("providers = %d, want %d", got, want)
	}

	if loaded.TUI.Rendering != "plain" || loaded.TUI.Theme != "dracula" || loaded.TUI.Colors.Primary != "#123456" {
		t.Fatalf("TUI = %+v", loaded.TUI)
	}

	if got, want := loaded.Tools.Timeout, 30*time.Second; got != want {
		t.Fatalf("tool timeout = %v, want %v", got, want)
	}

	if got, want := loaded.Tools.MaxBackgroundTimeout, 30*time.Minute; got != want {
		t.Fatalf("background timeout limit = %v, want %v", got, want)
	}

	if got, want := loaded.Scheduling.PollInterval, 250*time.Millisecond; got != want {
		t.Fatalf("schedule poll interval = %v, want %v", got, want)
	}

	provider := loaded.Providers[0]
	if loaded.MCP.ConnectTimeout != 2*time.Second || len(loaded.MCP.Servers) != 1 || loaded.MCP.Servers[0].Headers["Authorization"] != "Bearer ${WORK_TOKEN}" {
		t.Fatalf("MCP settings = %+v", loaded.MCP)
	}

	if got, want := provider.ID, "work"; got != want {
		t.Fatalf("provider ID = %q, want %q", got, want)
	}

	if got, want := provider.API, "openai"; got != want {
		t.Fatalf("provider API = %q, want %q", got, want)
	}

	if got, want := provider.BaseURL, "https://example.com/v1"; got != want {
		t.Fatalf("provider base URL = %q, want %q", got, want)
	}

	if got, want := provider.APIKey, "work-key"; got != want {
		t.Fatalf("provider API key = %q, want %q", got, want)
	}
}

func TestLoadFileRejectsInvalidTUISettings(t *testing.T) {
	for _, contents := range []string{
		"tui:\n  rendering: unknown\n",
		"tui:\n  theme: unknown\n",
		"tui:\n  colors:\n    primary: blue\n",
		"tui:\n  colors:\n    text: '#abc'\n",
		"tui:\n  colors:\n    unknown: '#abbccd'\n",
	} {
		path := filepath.Join(t.TempDir(), "settings.yaml")
		writeSettings(t, path, contents)

		if _, err := LoadFile(path); err == nil {
			t.Errorf("accepted invalid settings %q", contents)
		}
	}
}

func TestLoadFileRejectsInvalidMCPSettings(t *testing.T) {
	t.Parallel()

	for _, contents := range []string{
		"mcp:\n  connect_timeout: 0s\n",
		"mcp:\n  poll_interval: 0s\n",
		"mcp:\n  servers:\n    - name: work\n",
		"mcp:\n  servers:\n    - name: work\n      command: server\n      url: https://example.com/mcp\n",
		"mcp:\n  servers:\n    - name: work\n      url: example.com/mcp\n",
		"mcp:\n  servers:\n    - name: work\n      command: server\n    - name: work\n      command: server\n",
	} {
		path := filepath.Join(t.TempDir(), "settings.yaml")
		writeSettings(t, path, contents)

		if _, err := LoadFile(path); err == nil {
			t.Fatal("accepted invalid MCP settings")
		}
	}
}

func TestLoadFileRejectsInvalidSchedulePollInterval(t *testing.T) {
	t.Parallel()

	for _, interval := range []string{"0s", "-1s", "invalid"} {
		t.Run(interval, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.yaml")
			writeSettings(t, path, "scheduling:\n  poll_interval: "+interval+"\n")

			if _, err := LoadFile(path); err == nil {
				t.Fatal("accepted invalid schedule poll interval")
			}
		})
	}
}

func TestLoadFileRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "settings.yaml")
	writeSettings(t, path, `
providers:
  - id: provider
    api: openai
    unknown: value
`)

	if _, err := LoadFile(path); err == nil {
		t.Fatal("LoadFile() error = nil, want unknown field error")
	}
}

func TestSettingsRejectsDuplicateProviderIDs(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "settings.yaml")
	writeSettings(t, path, `
providers:
  - id: provider
    api: openai
  - id: provider
    api: anthropic
`)

	if _, err := LoadFile(path); err == nil {
		t.Fatal("LoadFile() error = nil, want duplicate provider error")
	}
}

func TestLoadFileRejectsInvalidToolTimeouts(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "settings.yaml")
	writeSettings(t, path, `
tools:
  timeout: 2m
  max_timeout: 1m
providers:
  - id: provider
    api: openai
`)

	if _, err := LoadFile(path); err == nil {
		t.Fatal("LoadFile() error = nil, want invalid tool timeout error")
	}
}

func TestLoadFileValidatesBackgroundTimeoutLimit(t *testing.T) {
	t.Parallel()

	for _, limit := range []time.Duration{0, -time.Second, time.Millisecond, time.Second, 2 * time.Hour} {
		t.Run(limit.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.yaml")
			writeSettings(t, path, fmt.Sprintf("tools:\n  max_background_timeout: %s\n", limit))

			loaded, err := LoadFile(path)
			if limit < time.Second {
				if err == nil {
					t.Fatal("accepted a background timeout limit below one second")
				}

				return
			}

			if err != nil || loaded.Tools.MaxBackgroundTimeout != limit {
				t.Fatalf("background timeout limit = %s, %v; want %s", loaded.Tools.MaxBackgroundTimeout, err, limit)
			}
		})
	}
}

func TestLoadFileValidatesToolOutputLimit(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, 1023, 1024, 4096} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.yaml")
			writeSettings(t, path, fmt.Sprintf("tools:\n  max_output_bytes: %d\n", limit))

			loaded, err := LoadFile(path)
			if limit < 1024 {
				if err == nil {
					t.Fatal("LoadFile() accepted an output limit below 1024 bytes")
				}

				return
			}

			if err != nil || loaded.Tools.MaxOutputBytes != limit {
				t.Fatalf("output limit = %d, error = %v; want %d", loaded.Tools.MaxOutputBytes, err, limit)
			}
		})
	}
}

func TestLoadFileResolvesPathsRelativeToSettings(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	path := filepath.Join(directory, "settings.yaml")
	writeSettings(t, path, `
config_path: config/config.yaml
sessions_path: data/sessions
memory:
  path: data/memory.json
mcp:
  credentials_path: data/mcp
providers:
  - id: provider
    api: openai
`)

	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}

	want := filepath.Join(directory, "config", "config.yaml")
	if loaded.ConfigPath != want {
		t.Fatalf("ConfigPath = %q, want %q", loaded.ConfigPath, want)
	}

	want = filepath.Join(directory, "data", "sessions")
	if loaded.SessionsPath != want {
		t.Fatalf("SessionsPath = %q, want %q", loaded.SessionsPath, want)
	}

	want = filepath.Join(directory, "data", "memory.json")
	if loaded.Memory.Path != want {
		t.Fatalf("Memory.Path = %q, want %q", loaded.Memory.Path, want)
	}

	want = filepath.Join(directory, "data", "mcp")
	if loaded.MCP.CredentialsPath != want {
		t.Fatalf("MCP.CredentialsPath = %q, want %q", loaded.MCP.CredentialsPath, want)
	}
}

func writeSettings(t *testing.T, path, contents string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write settings: %v", err)
	}
}
