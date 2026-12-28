package sessions

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/service"
)

func TestNewInteractionSupersedesInFlightPreview(t *testing.T) {
	m := testModel(t, "", []state.Record{{ID: "one"}})
	defer m.Close()

	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	current := service.InteractionState{Latest: &interaction.Notification{Message: "Building"}}
	m.services.GetInteractions = func(context.Context, string) (service.InteractionState, error) {
		return current, nil
	}

	_, initial := m.Update(m.Init()())
	previous := initial()

	current.Latest = &interaction.Notification{Message: "Deployed"}
	_, refresh := m.Update(event.Event{SessionID: "one", Type: interaction.NotifiedEntryType})
	m.Update(refresh())
	m.Update(previous)

	if view := m.View().Content; !strings.Contains(view, "Deployed") || strings.Contains(view, "Building") {
		t.Fatalf("stale preview = %q", view)
	}
}

func TestPendingQuestionTakesPriorityOverUpdate(t *testing.T) {
	m := testModel(t, "", []state.Record{{ID: "one"}})
	defer m.Close()

	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	current := service.InteractionState{
		Pending: []interaction.Request{{Question: interaction.Question{Text: "Which branch?"}}},
		Latest:  &interaction.Notification{Message: "Build\n\a\x1b[31mdeployed\x1b[0m"},
	}
	m.services.GetInteractions = func(_ context.Context, id string) (service.InteractionState, error) {
		if id != "one" {
			t.Fatalf("session = %q", id)
		}

		return current, nil
	}

	_, refresh := m.Update(m.Init()())
	m.Update(refresh())

	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Which branch?") || strings.Contains(view, "Build deployed") {
		t.Fatalf("pending preview = %q", view)
	}

	current.Pending = nil
	_, refresh = m.Update(event.Event{SessionID: "one", Type: interaction.AnsweredEntryType})
	m.Update(refresh())

	if view := ansi.Strip(m.View().Content); strings.Contains(view, "Which branch?") || !strings.Contains(view, "Build deployed") {
		t.Fatalf("resolved preview = %q", view)
	}
}
