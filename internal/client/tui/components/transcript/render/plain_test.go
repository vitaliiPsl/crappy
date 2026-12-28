package render_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/prompt"
)

func TestQuestionUsesStandardToolRendering(t *testing.T) {
	r := render.NewPlain(theme.Default())
	call := kit.NewToolCall("question", prompt.AskToolName, map[string]any{"question": "Which deadline?"})

	ordinary := kit.NewToolCall("other", "run_tool", map[string]any{"text": "Which deadline?"})
	for _, err := range []error{nil, errors.New("interrupted")} {
		question := r.ToolResult(kit.NewToolResult(call, kit.ToolOutput{}, err), 80)
		plain := ansi.Strip(question)

		if !strings.Contains(plain, "ask_user  Which deadline?") || !strings.Contains(plain, "│") {
			t.Fatalf("question is not displayed as a tool: %q", plain)
		}

		want := r.ToolResult(kit.NewToolResult(ordinary, kit.ToolOutput{}, err), 80)
		if strings.ReplaceAll(question, prompt.AskToolName, ordinary.Name) != want {
			t.Fatalf("question rendering differs from ordinary tools: %q", question)
		}
	}

	if strings.ReplaceAll(r.ToolCall(call, 80), prompt.AskToolName, ordinary.Name) != r.ToolCall(ordinary, 80) {
		t.Fatal("pending question rendering differs from ordinary tools")
	}
}

func TestOutcomeDistinguishesIncompleteResponsesFromFailures(t *testing.T) {
	r := render.NewPlain(theme.Default())

	record := execution.Record{Status: execution.Failed, Error: "model\x1b[2J\nerror"}
	for _, test := range []struct {
		reason kit.FinishReason
		label  string
	}{
		{"", "Failed"},
		{kit.FinishReasonStop, "Failed"},
		{kit.FinishReasonMaxTokens, "Incomplete"},
		{kit.FinishReasonSafety, "Incomplete"},
		{kit.FinishReasonToolCall, "Incomplete"},
		{kit.FinishReasonUnknown, "Incomplete"},
		{"other", "Incomplete"},
	} {
		view := r.Outcome(record, test.reason, time.Second)

		want := test.label + " · 1s · model error"
		if strings.Contains(view, "\x1b[2J") || strings.TrimSpace(ansi.Strip(view)) != want {
			t.Errorf("reason %q: got %q, want %q", test.reason, view, want)
		}
	}
}
