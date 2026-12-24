package render_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestMessagePreservesContentOrder(t *testing.T) {
	renderer := render.NewMarkdown(theme.Default())
	message := kit.NewModelMessage(
		kit.NewThinkingContent("id", "計画", ""),
		kit.NewTextContent("**Result**"),
		kit.NewToolCallContent(kit.NewToolCall("1", "read", map[string]any{"path": "notes.md"})),
		kit.NewImageContent("image/png", nil),
		kit.NewAudioContent("audio/ogg", nil),
		kit.NewResourceContent(kit.Resource{Title: "My\x1b[2J notes", URI: "local:notes"}),
	)

	view := renderer.Message(message, 80)
	if strings.Contains(view, "\x1b[2J") || strings.Contains(view, "**Result**") || strings.Contains(view, "計画") {
		t.Fatalf("unexpected message: %q", view)
	}

	rest := ansi.Strip(view)
	for _, label := range []string{
		"Thinking · 2 chars", "Result", "read  notes.md",
		"[image: image/png]", "[audio: audio/ogg]", "[resource: My notes]",
	} {
		_, after, found := strings.Cut(rest, label)
		if !found {
			t.Fatalf("missing or out of order %q in %q", label, view)
		}

		rest = after
	}
}

func TestRendererThemesAreIndependent(t *testing.T) {
	const message = "## Heading\n\nUse `code`"

	custom := theme.New("light", theme.Colors{Primary: "#123456", Success: "#789abc"})
	first := render.NewMarkdown(custom)
	second := render.NewMarkdown(theme.Default())

	for _, code := range []string{"38;2;18;52;86", "38;2;120;154;188"} {
		if !strings.Contains(first.Text(message, 60), code) || strings.Contains(second.Text(message, 60), code) {
			t.Fatalf("unexpected Markdown color %q", code)
		}
	}
}
