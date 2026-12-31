package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/api"
	"github.com/vitaliipsl/crappy/internal/authorization"
	"github.com/vitaliipsl/crappy/internal/daemon"
	"github.com/vitaliipsl/crappy/internal/mcp"
	"github.com/vitaliipsl/crappy/internal/memory"
	"github.com/vitaliipsl/crappy/internal/model"
	"github.com/vitaliipsl/crappy/internal/schedule"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/settings"
	"github.com/vitaliipsl/crappy/internal/tools"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func TestServeExposesAssistantOverSocket(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, client := newServeFixture(ctx, t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"sequence_number\":1,\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"id\":\"msg-test\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"done\"}]}]}}\n\n")
	}))

	if sessions, err := client.Sessions.List(ctx); err != nil || len(sessions) != 0 {
		t.Fatalf("daemon files appeared as conversations: %+v, %v", sessions, err)
	}

	session, err := client.Sessions.Create(ctx, service.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	report, err := client.Context.Get(ctx, session.ID)
	if err != nil {
		t.Fatalf("context tools=%d, %v", len(report.Tools), err)
	}

	for _, name := range []string{"schedule_create", "schedule_list", "schedule_cancel"} {
		found := false
		for _, tool := range report.Tools {
			if tool.Name == name {
				found = true
			}
		}

		if !found {
			t.Fatalf("missing tool %s", name)
		}
	}

	if servers, err := client.MCP.ListServers(ctx); err != nil || len(servers) != 0 {
		t.Fatalf("MCP servers = %+v, %v", servers, err)
	}

	at := time.Now().Add(time.Hour)

	created, err := client.Schedules.Create(ctx, session.ID, "Check the report", at)
	if err != nil || created.SessionID != session.ID || !created.At.Equal(at) || created.State != schedule.Scheduled {
		t.Fatalf("created schedule = %+v, %v", created, err)
	}

	if created.CreatedBy != schedule.CreatedByUser || created.SourceExecutionID != "" {
		t.Fatalf("client schedule creator = %+v", created)
	}

	cancelled, err := client.Schedules.Cancel(ctx, session.ID, created.ID)
	if err != nil || cancelled.ID != created.ID || cancelled.State != schedule.Cancelled {
		t.Fatalf("cancelled schedule = %+v, %v", cancelled, err)
	}

	id, err := client.Sessions.Execute(ctx, session.ID, kit.NewTextContent("Say done"))
	if err != nil {
		t.Fatal(err)
	}

	if status, err := client.Executions.Wait(ctx, session.ID, id); err != nil || status != execution.Completed {
		t.Fatalf("outcome=%s, %v", status, err)
	}

	waitForModelReply(ctx, t, client, session.ID, "done")
}

func TestServeRunsScheduledWorkWithoutConnectedClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	outputs := []string{
		`{"type":"function_call","id":"fc-schedule","call_id":"call-schedule","name":"schedule_create","arguments":"{\"instruction\":\"Write scheduled-complete into result.txt\",\"at\":\"%s\"}"}`,
		`{"type":"message","id":"msg-scheduled","role":"assistant","content":[{"type":"output_text","text":"scheduled"}]}`,
		`{"type":"function_call","id":"fc-bash","call_id":"call-bash","name":"bash","arguments":"{\"command\":\"printf scheduled-complete > result.txt\",\"description\":\"Write the scheduled result\"}"}`,
		`{"type":"message","id":"msg-result","role":"assistant","content":[{"type":"output_text","text":"scheduled-complete"}]}`,
	}

	var calls atomic.Int32

	root, client := newServeFixture(ctx, t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		index := int(calls.Add(1)) - 1
		if index >= len(outputs) {
			t.Errorf("unexpected model call %d", index)
			http.Error(w, "unexpected model call", http.StatusInternalServerError)

			return
		}

		output := outputs[index]
		if index == 0 {
			output = fmt.Sprintf(output, time.Now().Add(time.Second).Format(time.RFC3339Nano))
		}

		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"type\":\"response.completed\",\"sequence_number\":1,\"response\":{\"status\":\"completed\",\"output\":[%s]}}\n\n", output)
	}))

	session, err := client.Sessions.Create(ctx, service.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	id, err := client.Sessions.Execute(ctx, session.ID, kit.NewTextContent("Write scheduled-complete into result.txt in one second"))
	if err != nil {
		t.Fatal(err)
	}

	if status, err := client.Executions.Wait(ctx, session.ID, id); err != nil || status != execution.Completed {
		t.Fatalf("scheduling execution = %s, %v", status, err)
	}

	records, err := client.Schedules.List(ctx, session.ID)
	if err != nil || len(records) != 1 {
		t.Fatalf("scheduled records = %+v, %v", records, err)
	}

	client.Close()

	// No client is connected while the daemon carries out the scheduled work.
	for {
		result, err := os.ReadFile(filepath.Join(root, "result.txt"))
		if err == nil && string(result) == "scheduled-complete" {
			break
		}

		select {
		case <-ctx.Done():
			t.Fatalf("scheduled result missing: %s, %v; model calls = %d", result, err, calls.Load())
		case <-time.After(10 * time.Millisecond):
		}
	}

	reconnected, err := api.Connect(ctx, filepath.Join(root, "daemon", "socket"), api.WithDirectory(root))
	if err != nil {
		t.Fatal(err)
	}

	defer reconnected.Close()

	scheduledID := waitForModelReply(ctx, t, reconnected, session.ID, "scheduled-complete")
	if status, err := reconnected.Executions.Wait(ctx, session.ID, scheduledID); err != nil || status != execution.Completed {
		t.Fatalf("scheduled execution = %s, %v", status, err)
	}

	record, err := reconnected.Schedules.Get(ctx, session.ID, records[0].ID)
	if err != nil || record.State != schedule.Dispatched {
		t.Fatalf("schedule after reconnect = %+v, %v", record, err)
	}

	if record.CreatedBy != schedule.CreatedByAgent || record.SourceExecutionID != id || record.LastExecutionID != scheduledID {
		t.Fatalf("schedule executions after reconnect = %+v", record)
	}

	if calls.Load() != 4 {
		t.Fatalf("model calls = %d", calls.Load())
	}
}

func TestDaemonDirectoryFollowsSettingsFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if got := daemonDirectory(filepath.Join(root, "settings.yaml")); got != filepath.Join(root, "daemon") {
		t.Fatalf("daemon directory = %q", got)
	}
}

func TestServeRejectsSharedSessionStorage(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	root, client := newServeFixture(ctx, t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("ownership check called the model")
	}))
	otherDirectory := filepath.Join(root, "other-daemon")

	configuration := settings.Settings{SessionsPath: filepath.Join(root, "sessions")}
	if err := serve(ctx, configuration, otherDirectory); !errors.Is(err, daemon.ErrRunning) {
		t.Fatalf("second daemon acquired the same session storage: %v", err)
	}

	instance, err := daemon.Acquire(otherDirectory)
	if err != nil {
		t.Fatalf("failed startup leaked daemon ownership: %v", err)
	}

	defer func() { _ = instance.Close() }()

	if _, err := client.Sessions.List(ctx); err != nil {
		t.Fatalf("existing daemon affected by second startup: %v", err)
	}
}

func newServeFixture(ctx context.Context, t *testing.T, handler http.Handler) (string, *api.Client) {
	t.Helper()

	root, err := os.MkdirTemp("/tmp", "crappy-cmd-")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(root) })

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	configPath := filepath.Join(root, "config.yaml")
	if err := os.WriteFile(configPath, []byte("provider_id: test\nmodel_id: test-model\n"), 0600); err != nil {
		t.Fatal(err)
	}

	settings := settings.Settings{
		ConfigPath:   configPath,
		SessionsPath: filepath.Join(root, "sessions"),
		Scheduling:   schedule.DefaultConfig(),
		MCP:          mcp.DefaultConfig(),
		Memory:       memory.Config{Path: filepath.Join(root, "memory.json")},
		Tools:        tools.DefaultConfig(),
		Providers:    []model.Provider{{ID: "test", API: "openai", APIKey: "test", BaseURL: server.URL}},
		Authorization: authorization.Config{
			Policy: authorization.Policy{Tools: map[string]authorization.Decision{
				"schedule_create": authorization.Allow,
				"bash":            authorization.Allow,
			}},
		},
	}
	directory := daemonDirectory(filepath.Join(root, "settings.yaml"))
	serverContext, stop := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- serve(serverContext, settings, directory) }()

	t.Cleanup(func() {
		stop()

		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	for {
		client, err := api.Connect(ctx, filepath.Join(directory, "socket"), api.WithDirectory(root))
		if err == nil {
			t.Cleanup(client.Close)

			return root, client
		}

		select {
		case <-ctx.Done():
			t.Fatal(err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func waitForModelReply(ctx context.Context, t *testing.T, client *api.Client, sessionID, reply string) string {
	t.Helper()

	subscription, err := client.Sessions.Subscribe(ctx, sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	for {
		select {
		case value, ok := <-subscription.Events():
			if !ok {
				t.Fatalf("stream ended: %v", subscription.Err())
			}

			if value.Type != agent.MessageEntryType {
				continue
			}

			var message kit.Message
			if err := json.Unmarshal(value.Payload, &message); err != nil {
				t.Fatal(err)
			}

			if message.Role == kit.RoleModel && kit.ContentsText(message.Content) == reply {
				return value.ExecutionID
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
