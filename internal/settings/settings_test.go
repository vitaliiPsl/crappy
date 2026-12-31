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

	"github.com/vitaliipsl/crappy/internal/authorization"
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

	if loaded.Authorization.Reviewer != nil {
		t.Fatal("model review enabled by default")
	}

	if loaded.Authorization.Default != authorization.Review || !strings.Contains(string(data), "default: review") {
		t.Fatalf("seeded settings = %q, want authorization default review", data)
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

func TestLoadFileAuthorization(t *testing.T) {
	t.Parallel()

	want := map[string]authorization.Decision{
		"bash":                   authorization.Deny,
		"mcp__work__list-issues": authorization.Allow,
		"mcp__work__new":         authorization.Ask,
	}

	for _, rules := range []string{
		"{bash: deny, mcp__work__list-issues: allow}",
		"{mcp__work__list-issues: allow, bash: deny}",
	} {
		path := filepath.Join(t.TempDir(), "settings.yaml")
		writeSettings(t, path, `
authorization:
  default: ask
  reviewer:
    provider_id: openai
    model_id: judge
  tools: `+rules)

		loaded, err := LoadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		reviewer := loaded.Authorization.Reviewer
		if reviewer == nil || reviewer.ProviderID != "openai" || reviewer.ModelID != "judge" {
			t.Fatalf("reviewer = %+v", reviewer)
		}

		for name, decision := range want {
			if got := loaded.Authorization.Decide(name); got != decision {
				t.Errorf("Decide(%q) = %q, want %q", name, got, decision)
			}
		}
	}
}

func TestLoadFileRejectsInvalidSettings(t *testing.T) {
	t.Parallel()

	for _, contents := range []string{
		"providers: [{id: work, api: openai, unknown: value}]",
		"providers: [{id: work, api: openai}, {id: work, api: anthropic}]",

		"tools: {timeout: 999ms}",
		"tools: {timeout: 2m, max_timeout: 1m}",
		"tools: {max_background_timeout: 0s}",
		"tools: {max_background_timeout: -1s}",
		"tools: {max_background_timeout: 1ms}",
		"tools: {max_output_bytes: 0}",
		"tools: {max_output_bytes: 1023}",

		"authorization: {reviewer: {provider_id: openai}}",
		"authorization: {reviewer: {model_id: judge}}",
		"authorization: {default: allow}",
		"authorization: {default: unknown}",
		"authorization: {tools: {bash: unknown}}",
		"authorization: {tools: {bash: deny, bash: allow}}",
		"authorization: {tools: {'': allow}}",
		"authorization: {tools: {'mcp__work__*': allow}}",
		"authorization: {tools: {'bash git': allow}}",
		"authorization: {tools: {" + strings.Repeat("a", 65) + ": allow}}",

		"scheduling: {poll_interval: 0s}",
		"scheduling: {poll_interval: -1s}",
		"scheduling: {poll_interval: invalid}",

		"mcp: {connect_timeout: 0s}",
		"mcp: {poll_interval: 0s}",
		"mcp: {servers: [{name: work}]}",
		"mcp: {servers: [{name: work__team, command: server}]}",
		"mcp: {servers: [{name: work_, command: server}]}",
		"mcp: {servers: [{name: work, command: server, url: 'https://example.com/mcp'}]}",
		"mcp: {servers: [{name: work, url: example.com/mcp}]}",
		"mcp: {servers: [{name: work, command: server}, {name: work, command: server}]}",

		"tui: {rendering: unknown}",
		"tui: {theme: unknown}",
		"tui: {colors: {primary: blue}}",
		"tui: {colors: {text: '#abc'}}",
		"tui: {colors: {unknown: '#abbccd'}}",
	} {
		path := filepath.Join(t.TempDir(), "settings.yaml")
		writeSettings(t, path, contents)

		if _, err := LoadFile(path); err == nil {
			t.Errorf("accepted invalid settings %q", contents)
		}
	}
}

func TestLoadFileToolLimits(t *testing.T) {
	t.Parallel()

	for _, limits := range []struct {
		background time.Duration
		output     int
	}{
		{time.Second, 1024},
		{2 * time.Hour, 4096},
	} {
		path := filepath.Join(t.TempDir(), "settings.yaml")
		writeSettings(t, path, fmt.Sprintf(`
tools:
  timeout: 1s
  max_background_timeout: %s
  max_output_bytes: %d
`, limits.background, limits.output))

		loaded, err := LoadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		tools := loaded.Tools
		if tools.Timeout != time.Second || tools.MaxBackgroundTimeout != limits.background || tools.MaxOutputBytes != limits.output {
			t.Errorf("unexpected tool limits %+v", tools)
		}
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
