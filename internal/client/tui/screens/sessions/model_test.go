package sessions

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/client"
	"github.com/vitaliipsl/crappy/internal/client/tui/navigation"
	"github.com/vitaliipsl/crappy/internal/client/tui/routes"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

func TestLoadSelectsCurrentSession(t *testing.T) {
	model := testModel(t, "session-2", []state.Record{
		{ID: "session-1"},
		{ID: "session-2"},
	})

	model.Update(model.Init()())

	if model.loading || model.err != nil {
		t.Fatalf("loaded = %t, error = %v", !model.loading, model.err)
	}

	if got := model.sessions[model.selected].ID; got != "session-2" {
		t.Fatalf("selected session = %q, want session-2", got)
	}
}

func TestLoadIncludesUnstoredCurrentSession(t *testing.T) {
	model := testModel(t, "current", []state.Record{{ID: "stored"}})

	model.Update(model.Init()())

	if len(model.sessions) != 2 || model.sessions[0].ID != "current" {
		t.Fatalf("sessions = %#v, want current session first", model.sessions)
	}
}

func TestEnterOpensSelectedSession(t *testing.T) {
	model := testModel(t, "session-1", []state.Record{
		{ID: "session-1"},
		{ID: "session-2"},
	})
	model.Update(model.Init()())
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))

	_, command := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	action := command().(navigation.Action)

	if action.Operation() != navigation.OperationReset ||
		action.Route().Param(routes.ParamSessionID) != "session-2" {
		t.Fatalf("action = %#v, want reset to session-2", action)
	}
}

func TestEnterReturnsToExistingScreenForCurrentSession(t *testing.T) {
	model := testModel(t, "current", []state.Record{{ID: "current"}})
	model.Update(model.Init()())

	_, command := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if action := command().(navigation.Action); action.Operation() != navigation.OperationBack {
		t.Fatalf("operation = %v, want back", action.Operation())
	}
}

func TestSessionListKeepsActionsAtBottom(t *testing.T) {
	t.Setenv("HOME", "/home/test")

	model := testModel(t, "one", []state.Record{
		testRecord(t, "one", "", "/home/test/projects/crappy"),
		testRecord(t, "two", "", "/home/test/projects/crappy"),
	})
	model.Update(tea.WindowSizeMsg{Width: 146, Height: 40})
	model.Update(model.Init()())

	lines := strings.Split(ansi.Strip(model.View().Content), "\n")
	if !strings.HasPrefix(lines[0], "  Sessions") || !strings.Contains(lines[2], "crappy") ||
		!strings.Contains(lines[3], "~/projects/crappy") || strings.TrimSpace(lines[4]) != "" {
		t.Fatalf("session list = %q", lines[:6])
	}

	footer := strings.TrimSpace(lines[len(lines)-1])
	if footer != "n New  •  r Rename  •  d Delete" {
		t.Fatalf("footer = %q", footer)
	}
}

func TestRenameSelectedSession(t *testing.T) {
	model := testModel(t, "two", []state.Record{
		testRecord(t, "one", "Plan", ""),
		testRecord(t, "two", "Notes", "/work"),
	})
	model.Update(tea.WindowSizeMsg{Width: 40, Height: 14})
	model.Update(model.Init()())
	model.Update(tea.KeyPressMsg{Code: 'r'})

	if got := model.input.Value(); got != "Notes" {
		t.Fatalf("initial title = %q", got)
	}

	model.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})

	_, save := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if save != nil || !errors.Is(model.err, errEmptyTitle) || model.mode != rename {
		t.Fatalf("empty title = %v, mode = %v", model.err, model.mode)
	}

	model.Update(tea.PasteMsg{Content: "Research"})
	_, save = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, reload := model.Update(save())
	model.Update(reload())

	if len(model.sessions) != 2 || sessionTitle(model.sessions[model.selected]) != "Research" || model.mode != browse {
		t.Fatalf("sessions after rename = %+v, mode = %v", model.sessions, model.mode)
	}

	metadata, err := service.SessionMetadata(model.sessions[model.selected])
	if err != nil || metadata["color"] != "blue" {
		t.Fatalf("metadata after rename = %+v, %v", metadata, err)
	}
}

func TestNewOpensUncreatedSession(t *testing.T) {
	model := testModel(t, "current", nil)

	_, command := model.Update(tea.KeyPressMsg(tea.Key{Code: 'n'}))
	action := command().(navigation.Action)

	if action.Operation() != navigation.OperationReset || action.Route().Param(routes.ParamSessionID) != "" {
		t.Fatalf("action = %#v, want reset to a new session without an ID", action)
	}
}

func TestEscapeReturnsToSession(t *testing.T) {
	model := testModel(t, "current", nil)

	_, command := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	action := command().(navigation.Action)

	if action.Operation() != navigation.OperationBack {
		t.Fatalf("operation = %v, want back", action.Operation())
	}
}

func TestDeleteRequiresConfirmation(t *testing.T) {
	model := testModel(t, "session-1", []state.Record{
		{ID: "session-1"},
		{ID: "session-2"},
	})
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	model.Update(model.Init()())
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))

	_, command := model.Update(tea.KeyPressMsg(tea.Key{Code: 'd'}))
	if command != nil || model.mode != confirmDelete {
		t.Fatalf("mode = %v, command = %v", model.mode, command)
	}

	if !strings.Contains(model.View().Content, "Enter") {
		t.Fatal("view does not show delete confirmation")
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))

	if model.mode != browse {
		t.Fatalf("mode = %v after cancellation", model.mode)
	}
}

func TestDeleteRemovesSession(t *testing.T) {
	model := testModel(t, "session-1", []state.Record{
		{ID: "session-1"},
		{ID: "session-2"},
	})
	model.Update(model.Init()())
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	model.Update(tea.KeyPressMsg(tea.Key{Code: 'd'}))

	_, command := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	_, reload := model.Update(command())
	model.Update(reload())

	if len(model.sessions) != 1 || model.sessions[0].ID != "session-1" {
		t.Fatalf("sessions = %#v, want only session-1", model.sessions)
	}
}

func TestDeleteRejectsCurrentSession(t *testing.T) {
	model := testModel(t, "session-1", []state.Record{{ID: "session-1"}})
	model.Update(model.Init()())

	_, command := model.Update(tea.KeyPressMsg(tea.Key{Code: 'd'}))

	if command != nil || !errors.Is(model.err, errCurrentSession) {
		t.Fatalf("command = %v, error = %v", command, model.err)
	}
}

func TestCloseCancelsScreenContext(t *testing.T) {
	model := testModel(t, "current", nil)

	model.Close()

	if model.ctx.Err() == nil {
		t.Fatal("Close() did not cancel the screen context")
	}
}

func TestViewFitsWindow(t *testing.T) {
	for _, size := range []struct {
		width  int
		height int
	}{
		{width: 146, height: 40},
		{width: 80, height: 20},
		{width: 40, height: 14},
		{width: 30, height: 12},
	} {
		model := testModel(t, "current", []state.Record{
			testRecord(t, "current", "Review "+strings.Repeat("界", 70), "/projects/crappy"),
			testRecord(t, "other", "Fix tests", "/projects/memory"),
		})
		model.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
		model.Update(model.Init()())

		view := model.View().Content
		for _, label := range []string{"Review", "crappy", "Fix tests", "Current", "Rename"} {
			if !strings.Contains(view, label) {
				t.Fatalf("missing %q in %q", label, view)
			}
		}

		if width, height := lipgloss.Width(view), lipgloss.Height(view); width != size.width || height != size.height {
			t.Fatalf(
				"view = %dx%d, want %dx%d",
				width,
				height,
				size.width,
				size.height,
			)
		}
	}
}

func testModel(t *testing.T, currentID string, sessions []state.Record) *Model {
	t.Helper()

	store, err := jsonl.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, record := range sessions {
		if err := store.SessionStore().Save(t.Context(), record); err != nil {
			t.Fatal(err)
		}
	}

	h := harness.New(store)
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	return New(t.Context(), Services{
		Sessions:        service.NewSessions(h, store.SessionStore()),
		GetInteractions: service.NewInteractions(h, store.EntryStore()).Get,
	}, currentID, theme.Default())
}

func testRecord(t *testing.T, id, title, directory string) state.Record {
	t.Helper()

	record, err := state.NewRecord(map[string]any{
		service.SessionMetadataKey: map[string]string{client.SessionTitleKey: title, "color": "blue"},
		workdir.StateKey:           directory,
	})
	if err != nil {
		t.Fatal(err)
	}

	record.ID = id

	return record
}
