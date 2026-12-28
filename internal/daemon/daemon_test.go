package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/api"
	"github.com/vitaliipsl/crappy/internal/clients"
	"github.com/vitaliipsl/crappy/internal/config"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/workdir"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type serverFixture struct {
	client   *api.Client
	registry *clients.Registry
	cancel   context.CancelFunc
	done     chan struct{}
	err      error
}

func newSocketRoot(t *testing.T) string {
	t.Helper()
	// Darwin's Unix socket limit can be shorter than a t.TempDir path.
	root, err := os.MkdirTemp("/tmp", "crappy-test-")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(root) })

	return root
}

func newServerFixture(t *testing.T, root string, executor execution.Executor) *serverFixture {
	t.Helper()

	instance, err := Acquire(filepath.Join(root, "runtime"))
	if errors.Is(err, ErrRunning) {
		t.Skip("another process owns the runtime")
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = instance.Close() })

	listener, err := instance.Listen()
	if err != nil {
		t.Fatal(err)
	}

	storage, err := jsonl.Open(t.Context(), filepath.Join(root, "sessions"))
	if err != nil {
		_ = listener.Close()

		t.Fatal(err)
	}

	h := harness.New(storage, harness.WithExecutor(agent.ExecutorName, executor))
	app := service.Services{
		Clients:      clients.NewRegistry(),
		Sessions:     service.NewSessions(h, storage.SessionStore()),
		Executions:   service.NewExecutions(h),
		Usage:        service.NewUsage(storage),
		Interactions: service.NewInteractions(h, storage.EntryStore()),
		Model:        service.NewModel(config.Config{ProviderID: "test", ModelID: "test-model"}),
	}
	ctx, cancel := context.WithCancel(context.Background())

	fixture := &serverFixture{
		registry: app.Clients,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	go func() {
		defer close(fixture.done)

		fixture.err = New(app, h.Shutdown).Run(ctx, listener)
	}()

	t.Cleanup(func() {
		cancel()
		<-fixture.done

		if fixture.err != nil {
			t.Errorf("server: %v", fixture.err)
		}

		if connections := fixture.registry.List(); len(connections) != 0 {
			t.Errorf("connections after shutdown = %+v", connections)
		}
	})

	fixture.client = connectClient(t, filepath.Join(root, "runtime", "socket"), api.WithDirectory(root))

	return fixture
}

func connectClient(t *testing.T, socket string, options ...api.Option) *api.Client {
	t.Helper()

	client, err := api.Connect(t.Context(), socket, options...)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(client.Close)

	return client
}

func commitResult(ctx context.Context, params execution.ExecuteParams, text string) error {
	message := kit.NewModelMessage(kit.NewTextContent(text))
	message.Usage = kit.Usage{InputTokens: 7, OutputTokens: 4}

	return params.Events.Commit(ctx, params.ExecutionID, agent.MessageEntryType, message)
}

func TestDaemonSteersRunningExecutionAndQueuesWhenIdle(t *testing.T) {
	type delivery struct {
		executionID string
		message     kit.Message
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	started := make(chan string, 2)
	received := make(chan delivery, 2)
	release := make(chan struct{})
	fixture := newServerFixture(t, newSocketRoot(t), execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		var input kit.Message
		if err := json.Unmarshal(params.Input, &input); err != nil {
			return err
		}

		started <- params.ExecutionID

		record := func(message kit.Message) error {
			if err := params.Events.Commit(ctx, params.ExecutionID, agent.MessageEntryType, message); err != nil {
				return err
			}

			received <- delivery{executionID: params.ExecutionID, message: message}

			return nil
		}
		if input.TextContent().Text != "work" {
			return record(input)
		}

		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}

		return params.Steer(ctx, func(payload json.RawMessage) error {
			var message kit.Message
			if err := json.Unmarshal(payload, &message); err != nil {
				return err
			}

			return record(message)
		})
	}))

	if err := fixture.client.Sessions.Steer(ctx, "missing", kit.NewTextContent("focus")); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("unknown session = %v", err)
	}

	opened, err := fixture.client.Sessions.Create(ctx, service.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	first, err := fixture.client.Sessions.Execute(ctx, opened.ID, kit.NewTextContent("work"))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case id := <-started:
		if id != first {
			t.Fatalf("started execution = %s, want %s", id, first)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if err := fixture.client.Sessions.Steer(ctx, opened.ID, kit.NewTextContent("focus"), kit.NewTextContent("also check tests")); err != nil {
		t.Fatal(err)
	}

	close(release)

	if status, err := fixture.client.Executions.Wait(ctx, opened.ID, first); err != nil || status != execution.Completed {
		t.Fatalf("steered execution = %s, %v", status, err)
	}

	if err := fixture.client.Sessions.Steer(ctx, opened.ID, kit.NewTextContent("idle")); err != nil {
		t.Fatal(err)
	}

	var nextID string
	select {
	case id := <-started:
		nextID = id

		if id == first {
			t.Fatal("idle steering reused the completed execution")
		}

		if status, err := fixture.client.Executions.Wait(ctx, opened.ID, id); err != nil || status != execution.Completed {
			t.Fatalf("idle steering = %s, %v", status, err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	for _, want := range []struct {
		executionID string
		text        string
	}{
		{executionID: first, text: "focus\nalso check tests"},
		{executionID: nextID, text: "idle"},
	} {
		select {
		case got := <-received:
			if got.executionID != want.executionID || got.message.Role != kit.RoleUser || kit.ContentsText(got.message.Content) != want.text {
				t.Fatalf("delivered input = %+v, want %+v", got, want)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestDaemonKeepsExecutionAliveAfterClientDisconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	root := newSocketRoot(t)
	started, release := make(chan struct{}), make(chan struct{})
	fixture := newServerFixture(t, root, execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		close(started)

		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}

		if err := params.Events.Emit(ctx, params.ExecutionID, "progress", "finishing"); err != nil {
			return err
		}

		return commitResult(ctx, params, "done")
	}))
	requestContext, disconnect := context.WithCancel(ctx)

	session, err := fixture.client.Sessions.Create(requestContext, service.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	id, err := fixture.client.Sessions.Execute(requestContext, session.ID, kit.NewTextContent("work"))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	subscription, err := fixture.client.Sessions.Subscribe(requestContext, session.ID, 0)
	if err != nil {
		t.Fatal(err)
	}

	var cursor uint64
	select {
	case value := <-subscription.Events():
		cursor = value.EntryID
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	disconnect()
	subscription.Close()
	fixture.client.Close()

	client := connectClient(t, filepath.Join(root, "runtime", "socket"), api.WithDirectory(filepath.Join(root, "other")))

	if status, err := client.Executions.Get(ctx, session.ID, id); err != nil || status != execution.Running {
		t.Fatalf("after disconnect: %s, %v", status, err)
	}

	reconnected, err := client.Sessions.Subscribe(ctx, session.ID, cursor)
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Close()

	close(release)

	if status, err := client.Executions.Wait(ctx, session.ID, id); err != nil || status != execution.Completed {
		t.Fatalf("outcome: %s, %v", status, err)
	}

	interactions, err := client.Interactions.Get(ctx, session.ID)
	if err != nil || len(interactions.Pending) != 0 || interactions.Latest != nil {
		t.Fatalf("ordinary execution produced notifications after reconnect: %+v, %v", interactions, err)
	}

	sawProgress, sawMessage := false, false
	for {
		select {
		case value, ok := <-reconnected.Events():
			if !ok {
				t.Fatalf("stream ended: %v", reconnected.Err())
			}

			if value.EntryID != 0 && value.EntryID <= cursor {
				t.Fatalf("replayed old entry: %d <= %d", value.EntryID, cursor)
			}

			if value.Type == "progress" {
				sawProgress = true
			}

			if value.Type == agent.MessageEntryType {
				sawMessage = true
			}

			if value.Type == execution.EntryType {
				var record execution.Record

				_ = json.Unmarshal(value.Payload, &record)
				if record.Status == execution.Completed {
					if !sawProgress || !sawMessage {
						t.Fatalf("progress=%t message=%t", sawProgress, sawMessage)
					}

					return
				}
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestDaemonSessionOperationsAndErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	root := newSocketRoot(t)
	fixture := newServerFixture(t, root, execution.Func(func(ctx context.Context, params execution.ExecuteParams) error {
		return commitResult(ctx, params, "done")
	}))

	first := connectClient(t, filepath.Join(root, "runtime", "socket"), api.WithDirectory(filepath.Join(root, "first")))

	second := connectClient(t, filepath.Join(root, "runtime", "socket"), api.WithDirectory(filepath.Join(root, "second")))

	for index, client := range []*api.Client{first, second} {
		wantDirectory := filepath.Join(root, []string{"first", "second"}[index])

		session, err := client.Sessions.Create(ctx, service.CreateSessionRequest{
			Metadata: map[string]string{"label": "Initial  label", "color": "blue"},
		})
		if err != nil {
			t.Fatal(err)
		}

		metadata, err := service.SessionMetadata(session)
		if err != nil || metadata["label"] != "Initial  label" {
			t.Fatalf("created metadata = %+v, %v", metadata, err)
		}

		var directory string
		if err := json.Unmarshal(session.Values[workdir.StateKey], &directory); err != nil || directory != wantDirectory {
			t.Fatalf("workdir=%q, error=%v", directory, err)
		}

		if _, err := client.Sessions.Get(ctx, session.ID); err != nil {
			t.Fatal(err)
		}

		id, err := client.Sessions.Execute(ctx, session.ID, kit.NewTextContent("work"))
		if err != nil {
			t.Fatal(err)
		}

		if status, err := client.Executions.Wait(ctx, session.ID, id); err != nil || status != execution.Completed {
			t.Fatalf("wait=%s, %v", status, err)
		}

		if err := client.Sessions.Update(ctx, session.ID, service.UpdateSessionRequest{}); !errors.Is(err, service.ErrEmptySessionUpdate) {
			t.Fatalf("empty update error = %v", err)
		}

		update := service.UpdateSessionRequest{Metadata: map[string]string{"label": "Project plan"}}
		if err := client.Sessions.Update(ctx, session.ID, update); err != nil {
			t.Fatal(err)
		}

		records, err := fixture.client.Sessions.List(ctx)
		if err != nil || len(records) != 1 {
			t.Fatalf("sessions after update = %+v, %v", records, err)
		}

		metadata, err = service.SessionMetadata(records[0])
		if err != nil || metadata["label"] != "Project plan" || metadata["color"] != "blue" {
			t.Fatalf("updated metadata = %+v, %v", metadata, err)
		}

		usage, err := client.Usage.Get(ctx, session.ID)
		if err != nil || usage.InputTokens != 7 || usage.OutputTokens != 4 {
			t.Fatalf("usage=%+v, %v", usage, err)
		}

		if err := client.Sessions.Delete(ctx, session.ID); err != nil {
			t.Fatal(err)
		}

		if _, err := client.Sessions.Get(ctx, session.ID); !errors.Is(err, state.ErrNotFound) {
			t.Fatalf("missing session: %v", err)
		}
	}

	if sessions, err := fixture.client.Sessions.List(ctx); err != nil || len(sessions) != 0 {
		t.Fatalf("sessions=%+v, %v", sessions, err)
	}

	if model, err := fixture.client.Model.Get(ctx); err != nil || model.ModelID != "test-model" {
		t.Fatalf("model=%+v, %v", model, err)
	}

	if _, err := fixture.client.Context.Get(ctx, ""); !errors.Is(err, harness.ErrSessionRequired) {
		t.Fatalf("empty session: %v", err)
	}

	if _, err := fixture.client.Sessions.Subscribe(ctx, "missing", 0); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("missing subscription: %v", err)
	}
}

func TestDaemonReportsLostEventConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	fixture := newServerFixture(t, newSocketRoot(t), execution.Func(func(context.Context, execution.ExecuteParams) error { return nil }))

	session, err := fixture.client.Sessions.Create(ctx, service.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	subscription, err := fixture.client.Sessions.Subscribe(ctx, session.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	fixture.cancel()

	select {
	case <-subscription.Done():
		if subscription.Err() == nil {
			t.Fatal("lost connection reported as clean close")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestDaemonRoutesEventsByConnectionScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	root := newSocketRoot(t)
	socket := filepath.Join(root, "runtime", "socket")
	fixture := newServerFixture(t, root, execution.Func(func(context.Context, execution.ExecuteParams) error { return nil }))

	if client, err := api.Connect(ctx, socket, api.WithScope("unknown")); !errors.Is(err, clients.ErrInvalidScope) {
		t.Fatalf("invalid scope = %v, %v", client, err)
	}

	terminal := connectClient(t, socket, api.WithScope(api.SubscribedSessions))

	session, err := terminal.Sessions.Create(ctx, service.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	subscription, err := terminal.Sessions.Subscribe(ctx, session.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	if connections := fixture.registry.List(); len(connections) != 2 {
		t.Fatalf("connections = %+v", connections)
	}

	fixture.registry.Broadcast(event.Event{Type: "other", SessionID: "other"})
	fixture.registry.Broadcast(event.Event{Type: "current", SessionID: session.ID})
	fixture.registry.Broadcast(event.Event{Type: "global"})

	check := func(client *api.Client, types ...string) {
		t.Helper()

		for _, want := range types {
			select {
			case value, ok := <-client.Events():
				if !ok || value.Type != want {
					t.Fatalf("got event %+v, want %s, stream error = %v", value, want, client.Err())
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}

	check(fixture.client, "other", "current", "global")
	check(terminal, "current", "global")

	terminal.Close()

	select {
	case <-subscription.Done():
		if err := subscription.Err(); err != nil {
			t.Fatalf("closing client failed subscription: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if _, err := terminal.Sessions.List(ctx); !errors.Is(err, clients.ErrDisconnected) {
		t.Fatalf("request after disconnect = %v", err)
	}

	reconnected := connectClient(t, socket, api.WithScope(api.SubscribedSessions))

	fixture.registry.Broadcast(event.Event{Type: "previous", SessionID: session.ID})
	fixture.registry.Broadcast(event.Event{Type: "connected"})
	check(reconnected, "connected")
}
