package assistant_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/assistant"
	"github.com/vitaliipsl/crappy/internal/config"
	"github.com/vitaliipsl/crappy/internal/instructions"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

type resolver struct{ model kit.Model }

func (r resolver) Resolve(context.Context) (kit.Model, error) {
	return r.model, nil
}

func TestAssistantWithoutContributors(t *testing.T) {
	t.Parallel()

	for _, user := range []string{"  ", "Keep replies brief."} {
		factory := assistant.New(config.Config{Instructions: user}, resolver{kittest.NewModel(t)})
		entries := entry.NewMemoryStore()
		events := event.NewBroker("session", entries)
		t.Cleanup(events.Close)

		history := agent.NewHistory("session", "run", entries, events)

		built, err := factory.Build(t.Context(), agent.BuildRequest{History: history})
		if err != nil {
			t.Fatal(err)
		}

		view, err := built.Context(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		core, guidance, found := strings.Cut(view.InstructionsText(), "\n\n# User instructions\n\n")
		want := strings.TrimSpace(user)

		if !strings.HasPrefix(core, "You are Crappy") || found != (want != "") || guidance != want {
			t.Fatalf("unexpected base instructions: %q", view.InstructionsText())
		}
	}
}

func TestAssistantInstructions(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "AGENTS.md"), []byte("Use gofmt."), 0o600); err != nil {
		t.Fatal(err)
	}

	store := state.NewMemoryStore()
	if err := store.Save(ctx, state.Record{ID: "session"}); err != nil {
		t.Fatal(err)
	}

	session := state.New(store, "session")
	if err := session.Set(ctx, workdir.StateKey, directory); err != nil {
		t.Fatal(err)
	}

	entries := entry.NewMemoryStore()

	events := event.NewBroker("session", entries)
	defer events.Close()

	model := kittest.NewModel(t, kittest.ModelResult{Response: kit.ModelResponse{
		Message:      kit.NewModelMessage(kit.NewTextContent("Done.")),
		FinishReason: kit.FinishReasonStop,
	}})
	cfg := config.Config{Instructions: "Keep replies brief."}
	factory := assistant.New(cfg, resolver{model}, instructions.NewContributor())

	built, err := factory.Build(ctx, agent.BuildRequest{
		SessionID:   "session",
		ExecutionID: "run",
		State:       session,
		History:     agent.NewHistory("session", "run", entries, events),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := built.Run(ctx, kit.NewUserMessage(kit.NewTextContent("Format the code."))); err != nil {
		t.Fatal(err)
	}

	prompt := model.CallAt(0).Instructions
	previous := -1

	for _, text := range []string{"You are Crappy", "# User instructions", cfg.Instructions, "# Local instructions", "Use gofmt."} {
		position := strings.Index(prompt, text)
		if position <= previous || strings.Count(prompt, text) != 1 {
			t.Fatalf("expected %q once in order in %q", text, prompt)
		}

		previous = position
	}
}
