package transcript

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/report"
)

func TestDurableMessageReplacesStream(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent("partial")))
	model.Append("execution-1", kit.NewModelMessage(kit.NewTextContent("complete")))

	view := model.View()
	if !strings.Contains(view, "complete") || strings.Contains(view, "partial") {
		t.Fatalf("view = %q, want only durable response", view)
	}
}

func TestActivityFollowsStreamAndCommittedToolCalls(t *testing.T) {
	model := New()
	check := func(want string) {
		t.Helper()

		if got := model.Activity(); got != want {
			t.Fatalf("activity = %q, want %q", got, want)
		}
	}

	check("")
	model.Start("run")
	model.Apply("run", kit.NewAgentContentStartedEvent(kit.NewThinkingContent("1", "", "")))
	check("Thinking")
	model.Apply("run", kit.NewAgentContentDeltaEvent(kit.NewTextContent("Checking")))
	check("Writing")
	model.Apply("run", kit.NewAgentContentDoneEvent(kit.NewTextContent("Checking")))
	check("")

	first := kit.NewToolCall("1", "bash", nil)
	second := kit.NewToolCall("2", "read", nil)

	model.Apply("run", kit.NewAgentContentStartedEvent(kit.NewToolCallContent(first)))
	check("")
	model.Append("run", kit.NewModelMessage(kit.NewToolCallContent(first), kit.NewToolCallContent(second)))
	check("Running bash")
	model.Append("run", kit.NewToolMessage(kit.NewToolResultContent(kit.NewToolResult(first, kit.ToolOutput{}, nil))))
	check("Running read")
	model.Append("run", kit.NewToolMessage(kit.NewToolResultContent(kit.NewToolResult(second, kit.ToolOutput{}, nil))))
	check("")
}

func TestToolCallAndResultRenderTogether(t *testing.T) {
	call := kit.NewToolCall("call-1", "bash", map[string]any{"command": "go test ./..."})
	result := kit.NewToolResult(call, kit.ToolOutput{}, nil)
	model := New()
	model.SetSize(80, 20)
	model.Append("execution-1", kit.NewModelMessage(kit.NewToolCallContent(call)))
	model.Append("execution-1", kit.NewToolMessage(kit.NewToolResultContent(result)))

	view := model.View()
	if strings.Count(view, "bash") != 1 || !strings.Contains(view, "go test ./...") {
		t.Fatalf("view = %q, want paired tool call and result", view)
	}
}

func TestFinishedExecutionCachesItsRender(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.Start("execution-1")
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("question")))
	model.Finish("execution-1", 0)

	_ = model.View()

	finished := model.lastExecution
	if finished.width != 80 {
		t.Fatalf("cached width = %d, want 80", finished.width)
	}

	finished.rendered = "SENTINEL"

	if !strings.Contains(model.render(), "SENTINEL") {
		t.Fatal("render() did not reuse the finished execution's cache")
	}

	model.SetSize(90, 20)

	if strings.Contains(model.render(), "SENTINEL") {
		t.Fatal("render() reused a cached execution at a different width")
	}
}

func TestActiveExecutionIsNotCached(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.Start("execution-1")
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("question")))

	_ = model.View()

	model.lastExecution.rendered = "SENTINEL"

	if strings.Contains(model.render(), "SENTINEL") {
		t.Fatal("render() reused a cache for a running execution")
	}
}

func TestResumedExecutionContinuesItsExistingBlock(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.Start("work")
	model.Append("work", kit.NewUserMessage(kit.NewTextContent("original task")))
	model.Finish("work", 0)
	_ = model.View()

	model.Start("work")
	model.Apply("work", kit.NewAgentContentDeltaEvent(kit.NewTextContent("resumed response")))

	view := model.View()
	if len(model.blocks) != 1 || strings.Count(view, "original task") != 1 || !strings.Contains(view, "resumed response") {
		t.Fatalf("resumed transcript = %q, blocks = %d", view, len(model.blocks))
	}

	model.Append("work", kit.NewModelMessage(kit.NewTextContent("resumed response")))
	model.Finish("work", 0)

	if view := model.View(); !strings.Contains(view, "resumed response") {
		t.Fatalf("completing resumed work hid its durable response: %q", view)
	}

	model.Start("next")
	model.Append("next", kit.NewUserMessage(kit.NewTextContent("queued task")))

	view = model.View()
	if strings.Count(view, "original task") != 1 || strings.Count(view, "resumed response") != 1 || !strings.Contains(view, "queued task") {
		t.Fatalf("advancing the queue changed the resumed transcript: %q", view)
	}
}

func TestFinishDiscardsStreamedOutput(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.Start("execution-1")
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("question")))
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent("PARTIAL")))

	if !strings.Contains(model.View(), "PARTIAL") {
		t.Fatalf("view = %q, want streamed output while running", model.View())
	}

	model.Finish("execution-1", 0)

	if strings.Contains(model.View(), "PARTIAL") {
		t.Fatalf("view = %q, want streamed output discarded", model.View())
	}

	if !strings.Contains(model.View(), "question") {
		t.Fatalf("view = %q, want recorded messages kept", model.View())
	}
}

func TestExecutionsAreSeparate(t *testing.T) {
	model := New()
	model.SetSize(80, 20)

	model.Start("execution-1")
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("first")))
	model.Finish("execution-1", 0)

	model.Start("execution-2")
	model.Append("execution-2", kit.NewUserMessage(kit.NewTextContent("second")))

	if got, want := len(model.blocks), 2; got != want {
		t.Fatalf("execution blocks = %d, want %d", got, want)
	}

	view := model.View()
	if !strings.Contains(view, "first") || !strings.Contains(view, "second") {
		t.Fatalf("view = %q, want both executions", view)
	}
}

func TestCompactionActivityAndResult(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.StartCompaction("execution-1")

	if activity := model.Activity(); activity != "Compacting context" {
		t.Fatalf("pending activity = %q", activity)
	}

	model.AppendCompaction("execution-1", compaction.Compaction{
		Summary: compaction.Summary{Objective: "ship compaction"},
		Retained: []kit.Message{
			kit.NewUserMessage(kit.NewTextContent("one")),
			kit.NewUserMessage(kit.NewTextContent("two")),
			kit.NewUserMessage(kit.NewTextContent("three")),
		},
		TokensBefore: 120_400,
		TokensAfter:  850,
	})

	view := model.View()
	if model.Activity() != "" ||
		!strings.Contains(view, compactionLabel) ||
		!strings.Contains(view, "120.4k → 850 tokens") ||
		!strings.Contains(view, "kept 3 messages") {
		t.Fatalf("view = %q, want completed compaction", view)
	}
}

func TestFinishClearsPendingCompaction(t *testing.T) {
	model := New()
	model.SetSize(80, 20)
	model.StartCompaction("execution-1")
	model.Finish("execution-1", 0)

	if activity := model.Activity(); activity != "" {
		t.Fatalf("activity after finish = %q", activity)
	}
}

func TestCommandOutputPreservesExecutionUpdates(t *testing.T) {
	model := New()
	model.SetSize(80, 40)
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("question")))
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent("partial")))
	model.AppendCommand("help", report.Text("Available commands"))
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent(" response")))

	if view := model.View(); !strings.Contains(view, "partial response") || !strings.Contains(view, "/help") {
		t.Fatalf("command output disrupted streaming: %q", view)
	}

	model.Append("execution-1", kit.NewModelMessage(kit.NewTextContent("complete")))
	model.Finish("execution-1", 0)
	model.AppendCommand("context", report.Text("Current context"))
	model.Append("execution-2", kit.NewUserMessage(kit.NewTextContent("follow up")))

	view := model.View()
	if strings.Contains(view, "partial") || strings.Count(view, "complete") != 1 || strings.Count(view, "question") != 1 {
		t.Fatalf("execution history was duplicated or lost: %q", view)
	}

	if first, command, second := strings.Index(view, "question"), strings.Index(view, "/context"), strings.Index(view, "follow up"); first < 0 || command <= first || second <= command {
		t.Fatalf("command output is out of order: %q", view)
	}
}

func TestCommandOutputUsesTranscriptScrolling(t *testing.T) {
	model := New()
	model.SetSize(40, 8)
	model.AppendCommand("context", report.Text(strings.Repeat("first page\n", 20)+strings.Repeat("last page\n", 20)))

	if view := model.View(); !strings.Contains(view, "last page") {
		t.Fatalf("transcript did not follow command output: %q", view)
	}

	for range 10 {
		model.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	}

	if view := model.View(); !strings.Contains(view, "first page") || !strings.Contains(view, "/context") {
		t.Fatalf("command output did not scroll: %q", view)
	}
}

func TestCommandOutputFitsWidthAndPreservesStyles(t *testing.T) {
	model := New()
	model.SetSize(20, 30)

	highlight := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFCB6B")).Bold(true).Render("highlight")
	model.AppendCommand("context", report.Text(highlight+"\n"+strings.Repeat("long text ", 20)))

	view := model.View()
	if !strings.Contains(view, highlight) {
		t.Fatalf("command output lost its styles: %q", view)
	}

	if width := lipgloss.Width(view); width > 20 {
		t.Fatalf("command output width = %d, want at most 20", width)
	}
}
