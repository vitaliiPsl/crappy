package render_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/prompt"
)

func TestQuestionUsesStandardToolRendering(t *testing.T) {
	r := render.NewPlain(theme.Default())
	call := kit.NewToolCall("question", prompt.ToolName, map[string]any{"question": "Which deadline?"})

	ordinary := kit.NewToolCall("other", "run_tool", map[string]any{"text": "Which deadline?"})
	for _, err := range []error{nil, errors.New("interrupted")} {
		question := r.ToolResult(kit.NewToolResult(call, kit.ToolOutput{}, err), 80)
		plain := ansi.Strip(question)

		if !strings.Contains(plain, "ask_user  Which deadline?") || !strings.Contains(plain, "│") {
			t.Fatalf("question is not displayed as a tool: %q", plain)
		}

		want := r.ToolResult(kit.NewToolResult(ordinary, kit.ToolOutput{}, err), 80)
		if strings.ReplaceAll(question, prompt.ToolName, ordinary.Name) != want {
			t.Fatalf("question rendering differs from ordinary tools: %q", question)
		}
	}

	if strings.ReplaceAll(r.ToolCall(call, 80), prompt.ToolName, ordinary.Name) != r.ToolCall(ordinary, 80) {
		t.Fatal("pending question rendering differs from ordinary tools")
	}
}
