package transcript

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/report"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestDurableMessageReplacesStream(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent("partial")))
	model.Append("execution-1", kit.NewModelMessage(kit.NewTextContent("complete")))

	view := model.View()
	if !strings.Contains(view, "complete") || strings.Contains(view, "partial") {
		t.Fatalf("view = %q, want only durable response", view)
	}
}

func TestActivityFollowsStreamAndCommittedToolCalls(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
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
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)
	model.Append("execution-1", kit.NewModelMessage(kit.NewToolCallContent(call)))
	model.Append("execution-1", kit.NewToolMessage(kit.NewToolResultContent(result)))

	view := model.View()
	if strings.Count(view, "bash") != 1 || !strings.Contains(view, "go test ./...") {
		t.Fatalf("view = %q, want paired tool call and result", view)
	}
}

func TestCommandReflowsOnlyOnWidthChange(t *testing.T) {
	var widths []int

	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)
	model.AppendCommand("help", func(width int) string {
		widths = append(widths, width)

		return "help"
	})
	_ = model.View()

	model.Apply("run", kit.NewAgentContentDeltaEvent(kit.NewTextContent("partial")))
	model.SetSize(80, 24)
	_ = model.View()
	model.SetSize(90, 24)
	_ = model.View()

	if len(widths) != 2 || widths[0] != 78 || widths[1] != 88 {
		t.Fatalf("rendered at widths %v, want [78 88]", widths)
	}
}

func TestResumedExecutionContinuesItsExistingBlock(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)
	model.Start("work")
	model.Append("work", kit.NewUserMessage(kit.NewTextContent("original task")))
	model.Finish(execution.Record{ID: "work", Status: execution.Interrupted}, 0)
	_ = model.View()

	model.Start("work")
	model.Apply("work", kit.NewAgentContentDeltaEvent(kit.NewTextContent("resumed response")))

	view := model.View()
	if len(model.blocks) != 1 || strings.Count(view, "original task") != 1 || !strings.Contains(view, "resumed response") {
		t.Fatalf("resumed transcript = %q, blocks = %d", view, len(model.blocks))
	}

	model.Append("work", kit.NewModelMessage(kit.NewTextContent("resumed response")))
	model.Finish(execution.Record{ID: "work", Status: execution.Completed}, 0)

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
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)
	model.Start("execution-1")
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("question")))
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent("PARTIAL")))

	if !strings.Contains(model.View(), "PARTIAL") {
		t.Fatalf("view = %q, want streamed output while running", model.View())
	}

	model.Finish(execution.Record{ID: "execution-1", Status: execution.Completed}, 0)

	if strings.Contains(model.View(), "PARTIAL") {
		t.Fatalf("view = %q, want streamed output discarded", model.View())
	}

	if !strings.Contains(model.View(), "question") {
		t.Fatalf("view = %q, want recorded messages kept", model.View())
	}
}

func TestExecutionsAreSeparate(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)

	model.Start("execution-1")
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("first")))
	model.Finish(execution.Record{ID: "execution-1", Status: execution.Completed}, 0)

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
	model := New(render.NewPlain(theme.Default()))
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
		!strings.Contains(view, "Context compacted") ||
		!strings.Contains(view, "120.4k → 850 tokens") ||
		!strings.Contains(view, "kept 3 messages") {
		t.Fatalf("view = %q, want completed compaction", view)
	}
}

func TestFinishClearsPendingCompaction(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 20)
	model.StartCompaction("execution-1")
	model.Finish(execution.Record{ID: "execution-1", Status: execution.Completed}, 0)

	if activity := model.Activity(); activity != "" {
		t.Fatalf("activity after finish = %q", activity)
	}
}

func TestCommandOutputPreservesExecutionUpdates(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 40)
	model.Append("execution-1", kit.NewUserMessage(kit.NewTextContent("question")))
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent("partial")))
	model.AppendCommand("help", report.Text("Available commands"))
	model.Apply("execution-1", kit.NewAgentContentDeltaEvent(kit.NewTextContent(" response")))

	if view := model.View(); !strings.Contains(view, "partial response") || !strings.Contains(view, "/help") {
		t.Fatalf("command output disrupted streaming: %q", view)
	}

	model.Append("execution-1", kit.NewModelMessage(kit.NewTextContent("complete")))
	model.Finish(execution.Record{ID: "execution-1", Status: execution.Completed}, 0)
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
	model := New(render.NewPlain(theme.Default()))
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
	model := New(render.NewPlain(theme.Default()))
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

func TestToolResultUpdatesExistingOutput(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 15)

	call := kit.NewToolCall("1", "read", map[string]any{"path": "main.go"})
	model.Append("run", kit.NewModelMessage(kit.NewToolCallContent(call)))
	_ = model.View()

	result := kit.NewToolResult(call, kit.ToolOutput{}, errors.New("file\x1b[2J missing"))
	model.Append("run", kit.NewToolMessage(kit.NewToolResultContent(result)))

	view := model.View()
	if strings.Count(view, "main.go") != 1 || !strings.Contains(view, "file missing") || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("unexpected tool output: %q", view)
	}
}

func TestTranscriptFollowsOutputUntilScrolledUp(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(60, 12)
	model.AppendCommand("context", report.Text(strings.Repeat("first page\n", 20)+"last line"))
	_ = model.View()

	model.SetSize(40, 6)

	if view := model.View(); !strings.Contains(view, "last line") {
		t.Fatalf("lost the end on resize: %q", view)
	}

	model.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	before := model.View()
	model.Apply("run", kit.NewAgentContentDeltaEvent(kit.NewTextContent("new text")))

	if view := model.View(); view != before || strings.Contains(view, "new text") {
		t.Fatalf("streaming moved the viewport: %q", view)
	}
}

func TestToolResultOnlyInvalidatesTheMessageContainingItsCall(t *testing.T) {
	model := New(render.NewPlain(theme.Default()))
	model.SetSize(80, 24)
	model.Append("run", kit.NewModelMessage(kit.NewTextContent("first")))

	call := kit.NewToolCall("call", "read", map[string]any{"path": "README.md"})
	message := kit.NewModelMessage(kit.NewTextContent("second"), kit.NewToolCallContent(call))
	model.Append("run", message)
	_ = model.View()

	result := kit.NewToolResult(kit.ToolCall{ID: call.ID}, kit.ToolOutput{}, errors.New("not found"))
	model.Append("run", kit.NewToolMessage(kit.NewToolResultContent(result)))

	history := model.lastExecution.history
	if history[0].cachedWidth != 80 || history[1].cachedWidth != 0 {
		t.Fatal("only the second message should need rendering")
	}

	view := model.View()

	if len(message.ToolCalls()) != 1 || len(message.ToolResults()) != 0 {
		t.Fatal("transcript changed the caller's message")
	}

	if strings.Count(view, "README.md") != 1 || !strings.Contains(view, "not found") {
		t.Fatalf("unexpected tool output: %q", view)
	}
}

func TestAssistantMarkdown(t *testing.T) {
	model := New(render.NewMarkdown(theme.Default()))
	model.SetSize(72, 24)

	reply := strings.Join([]string{
		"## Result",
		"**Changed** `main.go` and *verified* it.",
		"- Build\n- Test",
		"```go\nfunc main() {\n    run()\n}\n```",
		"| Check | Result |\n| --- | --- |\n| Tests | Passed |",
		"[Details](https://example.org/report)",
	}, "\n\n")
	model.Append("run", kit.NewModelMessage(kit.NewTextContent(reply)))
	model.Finish(execution.Record{ID: "run", Status: execution.Completed}, 0)

	view := ansi.Strip(model.View())
	for _, want := range []string{
		"Result", "Changed main.go and verified it.", "• Build", "• Test",
		"func main() {", "    run()", "Check", "Tests", "Passed", "https://example.org/report",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in transcript:\n%s", want, view)
		}
	}

	for _, marker := range []string{"## ", "**", "`", "| ---", "[Details]"} {
		if strings.Contains(view, marker) {
			t.Fatalf("unrendered %q in transcript:\n%s", marker, view)
		}
	}

	model.SetSize(35, 40)

	narrow := ansi.Strip(model.View())
	if lipgloss.Width(narrow) > 35 || !strings.Contains(narrow, "Passed") {
		t.Fatalf("table did not reflow after resize:\n%s", narrow)
	}
}

func TestMarkdownOnlyFormatsCompletedAssistantText(t *testing.T) {
	model := New(render.NewMarkdown(theme.Default()))
	model.SetSize(60, 12)
	model.Append("run", kit.NewUserMessage(kit.NewTextContent("Keep **this** literal")))
	model.Apply("run", kit.NewAgentContentDeltaEvent(kit.NewTextContent("**Partial")))

	if view := ansi.Strip(model.View()); !strings.Contains(view, "**Partial") {
		t.Fatalf("missing unfinished text: %q", view)
	}

	model.Append("run", kit.NewModelMessage(kit.NewTextContent("**Complete**")))

	view := ansi.Strip(model.View())
	if !strings.Contains(view, "Keep **this** literal") || strings.Contains(view, "Partial") ||
		strings.Contains(view, "**Complete**") || strings.Count(view, "Complete") != 1 {
		t.Fatalf("unexpected transcript: %q", view)
	}
}

type testRenderer struct {
	*render.Plain
}

func (r testRenderer) Message(_ kit.Message, width int) string {
	return strings.Repeat("=", width)
}

func (r testRenderer) ToolActivity(call kit.ToolCall) string {
	return "Inspecting " + call.Name
}

func TestTranscriptUsesInjectedRenderer(t *testing.T) {
	model := New(testRenderer{render.NewPlain(theme.Default())})
	model.SetSize(40, 10)

	call := kit.NewToolCall("1", "read", nil)
	model.Append("run", kit.NewModelMessage(kit.NewToolCallContent(call)))

	if got := model.Activity(); got != "Inspecting read" {
		t.Fatalf("activity = %q", got)
	}

	if view := model.View(); !strings.Contains(view, strings.Repeat("=", 40)) {
		t.Fatalf("custom message missing from %q", view)
	}
}
