package assistant_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/internal/assistant"
	"github.com/vitaliipsl/crappy/internal/config"
)

type resolver struct{ model kit.Model }

func (r resolver) Resolve(context.Context) (kit.Model, error) {
	return r.model, nil
}

func TestDefaultIdentity(t *testing.T) {
	t.Parallel()

	for _, identity := range []string{"", "  \n\t"} {
		got := assistantInstructions(t, config.Config{Identity: identity})
		if len(got) != 1 || !strings.HasPrefix(got[0].Text, "You are Crappy") {
			t.Fatalf("instructions for identity %q = %+v", identity, got)
		}
	}
}

func TestCustomIdentityPrecedesContributions(t *testing.T) {
	t.Parallel()

	cfg := config.Config{Identity: "  You are an editor.\n"}
	contributor := agent.ContributorFunc(func(context.Context, agent.BuildContext) (agent.Contribution, error) {
		return agent.Contribution{Source: "Style", Instructions: []string{"Keep it short."}}, nil
	})

	got := assistantInstructions(t, cfg, contributor)

	want := []kit.Instruction{
		{Text: "You are an editor."},
		{Source: "Style", Text: "Keep it short."},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("instructions = %+v, want %+v", got, want)
	}
}

func assistantInstructions(t *testing.T, cfg config.Config, contributors ...agent.Contributor) []kit.Instruction {
	t.Helper()

	entries := entry.NewMemoryStore()

	events := event.NewBroker("session", entries)
	defer events.Close()

	history := agent.NewHistory("session", "run", entries, events)
	factory := assistant.New(cfg, resolver{kittest.NewModel(t)}, contributors...)

	built, err := factory.Build(t.Context(), agent.BuildRequest{History: history})
	if err != nil {
		t.Fatal(err)
	}

	view, err := built.Context(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return view.Instructions
}
