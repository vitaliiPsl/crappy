package session

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
)

func TestEventsUpdateTranscript(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	input, err := json.Marshal(kit.NewUserMessage(kit.NewTextContent("hello")))
	if err != nil {
		t.Fatal(err)
	}

	model.applyEvent(event.Event{Type: agent.MessageEntryType, Payload: input})

	agentEvent, err := json.Marshal(
		kit.NewAgentContentDeltaEvent(kit.NewTextContent("world")),
	)
	if err != nil {
		t.Fatal(err)
	}

	model.applyEvent(event.Event{
		Type:    agent.EventType,
		Payload: agentEvent,
	})

	view := model.View().Content
	if !strings.Contains(view, "hello") || !strings.Contains(view, "world") {
		t.Fatalf("view = %q, want durable and streaming messages", view)
	}
}

func TestSessionUsesPlainRendering(t *testing.T) {
	screen := New(t.Context(), Services{}, "session", WithRendering("plain"))
	defer screen.Close()

	screen.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	message := kit.NewModelMessage(kit.NewTextContent("**Result**"))
	screen.applyEvent(executionEvent(t, agent.MessageEntryType, "run", message))

	if view := screen.View().Content; !strings.Contains(view, "**Result**") {
		t.Fatalf("expected literal response: %q", view)
	}
}

func TestViewFitsWindow(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	view := model.View().Content
	if width, height := lipgloss.Width(view), lipgloss.Height(view); width != 80 || height != 20 {
		t.Fatalf("view = %dx%d, want 80x20", width, height)
	}
}

func executionEvent(t *testing.T, eventType, executionID string, payload any) event.Event {
	t.Helper()

	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}

	return event.Event{
		Type:        eventType,
		ExecutionID: executionID,
		Payload:     encoded,
	}
}

func TestExecutionLifecycleDrivesStatus(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	if model.running() {
		t.Fatal("running() = true before any execution")
	}

	model.applyEvent(executionEvent(
		t,
		execution.EntryType,
		"execution-1",
		execution.Record{Status: execution.Running},
	))

	if !model.running() {
		t.Fatal("running() = false while an execution is running")
	}

	if !strings.Contains(model.View().Content, workingLabel) {
		t.Fatalf("view = %q, want working status", model.View().Content)
	}

	model.applyEvent(executionEvent(
		t,
		execution.EntryType,
		"execution-1",
		execution.Record{Status: execution.Completed},
	))

	if model.running() {
		t.Fatal("running() = true after the execution finished")
	}

	if status := model.statusView(); status != "" {
		t.Fatalf("statusView() = %q, want empty after a completed execution", status)
	}
}

func TestFailedExecutionIsSurfaced(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	model.applyEvent(executionEvent(
		t,
		execution.EntryType,
		"execution-1",
		execution.Record{Status: execution.Running},
	))
	model.applyEvent(executionEvent(
		t,
		execution.EntryType,
		"execution-1",
		execution.Record{
			Status: execution.Failed,
			Error:  "model exploded",
		},
	))

	if !strings.Contains(model.View().Content, "model exploded") {
		t.Fatalf("view = %q, want the execution error", model.View().Content)
	}
}

func TestInterruptedExecutionIsSurfaced(t *testing.T) {
	for _, status := range []execution.Status{
		execution.Cancelled,
		execution.Interrupted,
	} {
		t.Run(string(status), func(t *testing.T) {
			model := New(context.Background(), Services{}, "session-1")
			model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

			model.applyEvent(executionEvent(
				t,
				execution.EntryType,
				"execution-1",
				execution.Record{Status: status},
			))

			label := interruptedLabel
			if status == execution.Cancelled {
				label = cancelledLabel
			}

			if !strings.Contains(model.View().Content, label) {
				t.Fatalf("view = %q, want %q", model.View().Content, label)
			}
		})
	}
}

func TestSubmitQueuesWhileBusyAndWaitsForAdmission(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	model.applyEvent(executionEvent(
		t,
		execution.EntryType,
		"execution-1",
		execution.Record{Status: execution.Running},
	))

	if command := model.submit("second message"); command == nil {
		t.Fatal("submit() did not queue work while busy")
	}

	if command := model.submit("duplicate"); command != nil {
		t.Fatal("submit() accepted another request before admission completed")
	}
}

func TestCancelKeyOnlyFiresWhileRunning(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	if _, command := model.Update(tea.KeyPressMsg{Code: tea.KeyEscape}); command != nil {
		t.Fatal("Update() returned a command for the cancel key while idle")
	}

	model.applyEvent(executionEvent(
		t,
		execution.EntryType,
		"execution-1",
		execution.Record{Status: execution.Running},
	))

	if _, command := model.Update(tea.KeyPressMsg{Code: tea.KeyEscape}); command == nil {
		t.Fatal("Update() returned no command for the cancel key while running")
	}
}

func TestMouseWheelScrollsTranscript(t *testing.T) {
	model := New(context.Background(), Services{}, "session-1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	for i := range 40 {
		input, err := json.Marshal(kit.NewUserMessage(kit.NewTextContent(fmt.Sprintf("line %d", i))))
		if err != nil {
			t.Fatal(err)
		}

		model.applyEvent(event.Event{Type: agent.MessageEntryType, Payload: input})
	}

	bottom := model.View().Content

	model.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})

	if model.View().Content == bottom {
		t.Fatal("mouse wheel up did not scroll the transcript")
	}
}

func TestCompactionEventsUpdateTranscript(t *testing.T) {
	model := New(t.Context(), Services{}, "session-1")
	defer model.Close()

	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	model.applyEvent(executionEvent(t, execution.EntryType, "execution-1", execution.Record{Status: execution.Running}))
	model.applyEvent(event.Event{Type: compaction.StartedEventType, ExecutionID: "execution-1"})

	if view := model.View().Content; strings.Count(view, "Compacting context") != 1 {
		t.Fatalf("view = %q, want pending compaction", view)
	}

	payload, err := json.Marshal(compaction.Compaction{
		Summary:  compaction.Summary{Objective: "ship compaction"},
		Retained: []kit.Message{kit.NewUserMessage(kit.NewTextContent("kept"))},
	})
	if err != nil {
		t.Fatal(err)
	}

	model.applyEvent(event.Event{Type: compaction.EntryType, ExecutionID: "execution-1", Payload: payload})

	if view := model.View().Content; !strings.Contains(view, "Context compacted") {
		t.Fatalf("view = %q, want completed compaction", view)
	}
}
