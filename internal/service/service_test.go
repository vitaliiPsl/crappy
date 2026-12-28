package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

func TestServicesRejectEmptySessionID(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	storage, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(storage)
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	app := service.Services{
		Sessions:     service.NewSessions(h, storage.SessionStore()),
		Executions:   service.NewExecutions(h),
		Interactions: service.NewInteractions(h, storage.EntryStore()),
		Usage:        service.NewUsage(storage),
	}

	check := func(err error) {
		t.Helper()

		if !errors.Is(err, harness.ErrSessionRequired) {
			t.Errorf("expected missing session error, got %v", err)
		}
	}

	_, err = app.Sessions.Get(ctx, "")
	check(err)
	check(app.Sessions.Update(ctx, "", service.UpdateSessionRequest{}))
	check(app.Sessions.Delete(ctx, ""))

	_, err = app.Sessions.Execute(ctx, "", kit.NewTextContent("hello"))
	check(err)
	check(app.Sessions.Steer(ctx, "", kit.NewTextContent("hello")))

	_, err = app.Sessions.Resume(ctx, "")
	check(err)

	_, err = app.Sessions.Subscribe(ctx, "", 0)
	check(err)

	_, err = app.Sessions.Compact(ctx, "")
	check(err)

	_, err = app.Executions.Get(ctx, "", "execution")
	check(err)

	_, err = app.Executions.Wait(ctx, "", "execution")
	check(err)
	check(app.Executions.Cancel(ctx, "", "execution"))

	_, err = app.Interactions.Get(ctx, "")
	check(err)
	check(app.Interactions.Respond(ctx, "", "request", interaction.Answer{}))

	_, err = app.Usage.Get(ctx, "")
	check(err)

	if records, err := app.Sessions.List(ctx); err != nil || len(records) != 0 {
		t.Fatalf("operations created sessions: %+v, %v", records, err)
	}
}
