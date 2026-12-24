package render_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestRendererSelection(t *testing.T) {
	const source = "**Result**"

	text := kit.NewTextContent(source)
	for _, test := range []struct {
		format string
		want   string
	}{
		{"plain", source},
		{"markdown", "Result"},
		{"", "Result"},
	} {
		renderer := render.New(theme.Default(), test.format)

		assistant := renderer.Message(kit.NewModelMessage(text), 40)
		if got := strings.TrimSpace(ansi.Strip(assistant)); got != test.want {
			t.Errorf("%T assistant message = %q, want %q", renderer, got, test.want)
		}

		user := renderer.Message(kit.NewUserMessage(text), 40)

		stream := renderer.Stream([]kit.Content{text}, 40)
		if !strings.Contains(user, source) || !strings.Contains(stream, source) {
			t.Errorf("%T changed literal input or stream: %q, %q", renderer, user, stream)
		}
	}
}

func TestTextStripsTerminalControls(t *testing.T) {
	for _, renderer := range []render.Renderer{render.NewPlain(theme.Default()), render.NewMarkdown(theme.Default())} {
		message := kit.NewModelMessage(kit.NewTextContent("before\x1b[2Jafter"))

		view := renderer.Message(message, 60)
		if strings.Contains(view, "\x1b[2J") || !strings.Contains(view, "beforeafter") {
			t.Fatalf("unexpected %T output: %q", renderer, view)
		}

		message = kit.NewModelMessage(kit.NewTextContent("literal &#27;[2J example"))

		if got := renderer.Message(message, 60); !strings.Contains(got, "literal &#27;[2J example") {
			t.Fatalf("unexpected escaped control: %q", got)
		}
	}
}
