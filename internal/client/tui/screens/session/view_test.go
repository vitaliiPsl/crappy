package session

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/service"
)

func TestViewShowsAgentContextAndUsage(t *testing.T) {
	for _, thinking := range []string{"", "high"} {
		t.Run("reasoning="+thinking, func(t *testing.T) {
			screen := New(context.Background(), Services{}, "session-1")
			defer screen.Close()

			screen.model = service.ModelSelection{ProviderID: "openai", ModelID: "test-model", Thinking: thinking}
			screen.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
			screen.sessionUsage = kit.Usage{InputTokens: 3400, OutputTokens: 900}
			screen.workdir = "/projects/crappy"

			if thinking == "" {
				thinking = "default"
			}

			view := screen.View().Content
			for _, want := range []string{
				"/projects/crappy · openai / test-model · " + thinking,
				"3.4k in / 900 out",
				"Shift+Enter",
				"Ctrl+C",
			} {
				if !strings.Contains(view, want) {
					t.Fatalf("view is missing %q: %q", want, view)
				}
			}
		})
	}
}

func TestViewFitsWindowWithContext(t *testing.T) {
	for _, size := range [][2]int{{40, 16}, {80, 20}, {120, 30}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			screen := New(context.Background(), Services{}, "session-1")
			defer screen.Close()

			screen.model = service.ModelSelection{ProviderID: "openai", ModelID: "test-model", Thinking: "high"}
			screen.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			screen.sessionUsage = kit.Usage{InputTokens: 1200, OutputTokens: 300}
			screen.workdir = "/projects/" + strings.Repeat("long-directory/", 12) + "crappy"
			screen.applyEvent(executionEvent(t, execution.EntryType, "execution-1", execution.Record{Status: execution.Running}))

			if height := lipgloss.Height(screen.headerView()); height != 1+headerMarginBottom {
				t.Fatalf("header height = %d, want one line with its bottom margin", height)
			}

			view := screen.View().Content
			if width, height := lipgloss.Width(view), lipgloss.Height(view); width != size[0] || height != size[1] {
				t.Fatalf("view = %dx%d, want %dx%d: %q", width, height, size[0], size[1], view)
			}

			if !strings.Contains(view, "Esc") {
				t.Fatal("running execution has no interrupt hint")
			}

			if !strings.Contains(view, "Alt+Enter") || !strings.Contains(view, "Steer") {
				t.Fatal("running execution has no steering hint")
			}

			if !strings.Contains(view, "…") || !strings.Contains(view, "crappy") {
				t.Fatalf("long workdir is missing its suffix: %q", view)
			}
		})
	}
}

func TestRunningViewKeepsDetailsWhenToolNameIsLong(t *testing.T) {
	screen := New(t.Context(), Services{}, "session")
	defer screen.Close()

	screen.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	screen.applyExecution(execution.Record{ID: "run", Status: execution.Running})
	screen.applyExecution(execution.Record{ID: "next", Status: execution.Queued})
	screen.startedAt = time.Now()

	call := kit.NewToolCall("1", "read_"+strings.Repeat("file", 12), nil)
	screen.transcript.Append("run", kit.NewModelMessage(kit.NewToolCallContent(call)))

	status := ansi.Strip(screen.statusView())
	if !strings.Contains(status, "Running read") || !strings.Contains(status, "… · ") || !strings.HasSuffix(status, "s · 1 queued") {
		t.Fatalf("status = %q", status)
	}

	if lipgloss.Height(status) != 1 || lipgloss.Width(status) > screen.contentWidth() {
		t.Fatalf("status does not fit on one line: %q", status)
	}
}

func TestComposerFitsWindowWithMenuAndLongPaste(t *testing.T) {
	screen := New(t.Context(), Services{}, "session")
	defer screen.Close()

	screen.Init()
	screen.applyExecution(execution.Record{ID: "running", Status: execution.Running})

	for _, size := range [][2]int{{40, 12}, {80, 20}, {120, 30}} {
		screen.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})

		for _, input := range []string{"/", strings.Repeat("test line\n", 40)} {
			screen.composer.Reset()
			screen.Update(tea.PasteMsg{Content: input})

			if input == "/" {
				screen.Update(tea.KeyPressMsg{Code: tea.KeyUp})
			}

			view := screen.View().Content
			if width, height := lipgloss.Width(view), lipgloss.Height(view); width != size[0] || height != size[1] {
				t.Fatalf("view = %dx%d, want %dx%d: %q", width, height, size[0], size[1], view)
			}

			if input == "/" && !strings.Contains(view, "/resume") {
				t.Fatalf("selected command hidden: %s", view)
			}

			if screen.composer.Value() != input {
				t.Fatal("resizing truncated the input")
			}
		}
	}
}
