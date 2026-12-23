package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/clients"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func TestInteractionClientRoutesAnswersToWaitingExecution(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	store, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	want := interaction.Answer{Text: "Friday, under $15,000"}
	executor := execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		answer, err := params.Interactions.Ask(ctx, params.ExecutionID, interaction.Question{Text: "Which deadline?"})
		if err == nil && answer != want {
			t.Errorf("answer = %+v, want %+v", answer, want)
		}

		return err
	})
	h := harness.New(store, harness.WithExecutor(agent.ExecutorName, executor))
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	app := service.Services{
		Clients:      clients.NewRegistry(),
		Sessions:     service.NewSessions(h, store.SessionStore()),
		Executions:   service.NewExecutions(h),
		Interactions: service.NewInteractions(h),
	}

	handler := NewHandler(app, func() {})
	defer handler.Close()

	socket := filepath.Join("/tmp", "crappy-"+uuid.NewString())

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	server := &http.Server{Handler: handler}
	defer func() { _ = server.Close() }()

	go func() { _ = server.Serve(listener) }()

	client, err := Connect(ctx, socket)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	opened, err := client.Sessions.Create(ctx, service.CreateSessionRequest{Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	events, err := client.Sessions.Subscribe(ctx, opened.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()

	id, err := client.Sessions.Execute(ctx, opened.ID, kit.NewTextContent("Prepare the report"))
	if err != nil {
		t.Fatal(err)
	}

	var request interaction.Request
	for request.ID == "" {
		select {
		case value := <-events.Events():
			if value.Type == interaction.RequestedEntryType {
				if err := json.Unmarshal(value.Payload, &request); err != nil {
					t.Fatal(err)
				}
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}

	events.Close()

	if pending, err := client.Interactions.List(ctx, opened.ID); err != nil || len(pending) != 1 || pending[0].ID != request.ID {
		t.Fatalf("pending after disconnect = %+v, %v", pending, err)
	}

	other, err := client.Sessions.Create(ctx, service.CreateSessionRequest{Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Interactions.Respond(ctx, other.ID, request.ID, want); !errors.Is(err, interaction.ErrNotFound) {
		t.Fatalf("response in another session = %v", err)
	}

	if err := client.Interactions.Respond(ctx, opened.ID, request.ID, want); err != nil {
		t.Fatal(err)
	}

	if status, err := client.Executions.Wait(ctx, opened.ID, id); err != nil || status != execution.Completed {
		t.Fatalf("execution = %s, %v", status, err)
	}

	if err := client.Interactions.Respond(ctx, opened.ID, request.ID, want); !errors.Is(err, interaction.ErrNotFound) {
		t.Fatalf("duplicate response = %v", err)
	}

	if pending, err := client.Interactions.List(ctx, opened.ID); err != nil || len(pending) != 0 {
		t.Fatalf("resolved pending = %+v, %v", pending, err)
	}
}
