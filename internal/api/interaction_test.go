package api

import (
	"bytes"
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

	want := interaction.Answer{Text: "Friday, under $15,000"}
	executor := execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		if err := params.Interactions.Notify(ctx, params.ExecutionID, "Draft ready"); err != nil {
			return err
		}

		answer, err := params.Interactions.Ask(ctx, params.ExecutionID, interaction.Question{Text: "Which deadline?"})
		if err == nil && answer != want {
			t.Errorf("answer = %+v, want %+v", answer, want)
		}

		return err
	})

	socket := startInteractionServer(t, executor)

	client, err := Connect(ctx, socket, WithScope(SubscribedSessions))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	remote, err := Connect(ctx, socket)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()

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

	receive := func(recipient *Client, expected string) json.RawMessage {
		t.Helper()

		value, ok := <-recipient.Events()
		if !ok {
			t.Fatalf("disconnected while waiting for %s: %v", expected, recipient.Err())
		}

		if value.SessionID != opened.ID || value.ExecutionID != id || value.Type != expected || value.EntryID == 0 {
			t.Fatalf("expected %s, received %+v", expected, value)
		}

		return value.Payload
	}

	receive(client, interaction.NotifiedEntryType)
	question := receive(client, interaction.RequestedEntryType)

	var transcriptQuestion json.RawMessage
	for value := range events.Events() {
		if value.Type == interaction.RequestedEntryType {
			transcriptQuestion = value.Payload

			break
		}
	}

	if !bytes.Equal(transcriptQuestion, question) {
		t.Fatalf("transcript question = %s, broadcast = %s", transcriptQuestion, question)
	}

	events.Close()

	receive(remote, interaction.NotifiedEntryType)

	var request interaction.Request
	if err := json.Unmarshal(receive(remote, interaction.RequestedEntryType), &request); err != nil {
		t.Fatal(err)
	}

	if state, err := client.Interactions.Get(ctx, opened.ID); err != nil || len(state.Pending) != 1 ||
		state.Pending[0].ID != request.ID || state.Latest == nil || state.Latest.Message != "Draft ready" {
		t.Fatalf("interactions after disconnect = %+v, %v", state, err)
	}

	other, err := client.Sessions.Create(ctx, service.CreateSessionRequest{Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Interactions.Respond(ctx, other.ID, request.ID, want); !errors.Is(err, interaction.ErrNotFound) {
		t.Fatalf("response in another session = %v", err)
	}

	if err := remote.Interactions.Respond(ctx, opened.ID, request.ID, want); err != nil {
		t.Fatal(err)
	}

	receive(remote, interaction.AnsweredEntryType)

	if status, err := client.Executions.Wait(ctx, opened.ID, id); err != nil || status != execution.Completed {
		t.Fatalf("execution = %s, %v", status, err)
	}

	if err := client.Interactions.Respond(ctx, opened.ID, request.ID, want); !errors.Is(err, interaction.ErrNotFound) {
		t.Fatalf("duplicate response = %v", err)
	}

	if state, err := client.Interactions.Get(ctx, opened.ID); err != nil || len(state.Pending) != 0 ||
		state.Latest == nil || state.Latest.Message != "Draft ready" {
		t.Fatalf("interactions after answer = %+v, %v", state, err)
	}
}

func startInteractionServer(t *testing.T, executor execution.Executor) string {
	t.Helper()

	store, err := jsonl.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	connections := clients.NewRegistry()
	h := harness.New(store,
		harness.WithExecutor(agent.ExecutorName, executor),
		harness.WithSubscriber(connections.BroadcastInteraction),
	)
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	app := service.Services{
		Clients:      connections,
		Sessions:     service.NewSessions(h, store.SessionStore()),
		Executions:   service.NewExecutions(h),
		Interactions: service.NewInteractions(h, store.EntryStore()),
	}

	handler := NewHandler(app, func() {})
	t.Cleanup(handler.Close)

	socket := filepath.Join("/tmp", "crappy-"+uuid.NewString())

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	server := &http.Server{Handler: handler}
	t.Cleanup(func() { _ = server.Close() })

	go func() { _ = server.Serve(listener) }()

	return socket
}
