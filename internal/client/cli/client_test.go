package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/client"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
)

func TestClientRunsSession(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "he", "hello"} {
		t.Run("streamed="+text, func(t *testing.T) {
			var events []kit.ModelEvent
			if text != "" {
				events = append(events, kit.NewModelContentDeltaEvent(kit.NewTextContent(text)))
			}

			model := kittest.NewModel(t, kittest.ModelResult{
				Events: events,
				Response: kit.ModelResponse{
					Message:      kit.NewModelMessage(kit.NewTextContent("hello")),
					FinishReason: kit.FinishReasonStop,
				},
			})

			storage, err := jsonl.Open(context.Background(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			h := harness.New(storage, harness.WithExecutor(agent.ExecutorName,
				agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))))
			t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

			var output bytes.Buffer

			err = New(
				service.NewSessions(h, storage.SessionStore()),
				"",
				strings.NewReader("hi\n"),
				&output,
			).Run(context.Background())
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			if got := output.String(); strings.Count(got, "hello") != 1 {
				t.Fatalf("output = %q, want exactly one complete agent response", got)
			}
		})
	}
}

func TestClientCreatesSessionOnFirstMessage(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	storage, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	executor := execution.Func(func(context.Context, execution.ExecuteParams) error { return nil })
	h := harness.New(storage, harness.WithExecutor(agent.ExecutorName, executor))
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	sessions := service.NewSessions(h, storage.SessionStore())
	run := func(id, input string) {
		t.Helper()

		if err := New(sessions, id, strings.NewReader(input), io.Discard).Run(ctx); err != nil {
			t.Fatal(err)
		}
	}

	run("", "  \n")

	if records, err := sessions.List(ctx); err != nil || len(records) != 0 {
		t.Fatalf("sessions after blank input = %+v, %v", records, err)
	}

	run("", "\nReview   the code\nFollow up\n")

	records, err := sessions.List(ctx)
	if err != nil || len(records) != 1 {
		t.Fatalf("sessions after two messages = %+v, %v", records, err)
	}

	id := records[0].ID
	run(id, "Continue\n")

	record, err := sessions.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	metadata, err := service.SessionMetadata(record)
	if err != nil || metadata[client.SessionTitleKey] != "Review the code" {
		t.Fatalf("resumed metadata = %+v, %v", metadata, err)
	}
}

func TestClientReportsFailedExecution(t *testing.T) {
	t.Parallel()

	storage, err := jsonl.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(storage, harness.WithExecutor(agent.ExecutorName,
		execution.Func(func(context.Context, execution.ExecuteParams) error {
			return errors.New("model unavailable")
		})))
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	var output bytes.Buffer

	err = New(
		service.NewSessions(h, storage.SessionStore()),
		"",
		strings.NewReader("hi\n"),
		&output,
	).Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if got := output.String(); !strings.Contains(got, "error: model unavailable\n") {
		t.Fatalf("output = %q, want execution error", got)
	}
}

type staticModelResolver struct {
	model kit.Model
}

func (r staticModelResolver) Resolve(context.Context) (kit.Model, error) {
	return r.model, nil
}

func TestClientShowsPartialOutputAndFinishReason(t *testing.T) {
	t.Parallel()

	model := kittest.NewModel(t, kittest.ModelResult{
		Events: []kit.ModelEvent{kit.NewModelContentDeltaEvent(kit.NewTextContent("first"))},
		Response: kit.ModelResponse{
			Message:      kit.NewModelMessage(kit.NewTextContent("first half")),
			FinishReason: kit.FinishReasonMaxTokens,
		},
	})

	storage, err := jsonl.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(storage, harness.WithExecutor(agent.ExecutorName,
		agent.NewExecutor(agent.New(kit.AgentConfig{}, staticModelResolver{model}))))
	defer func() { _ = h.Shutdown(t.Context()) }()

	var output bytes.Buffer

	local := service.NewSessions(h, storage.SessionStore())
	if err := New(local, "", strings.NewReader("write a report\n"), &output).Run(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := output.String(); !strings.Contains(got, "first half\nerror: response truncated") || strings.Count(got, "first") != 1 {
		t.Fatalf("output = %q", got)
	}
}
