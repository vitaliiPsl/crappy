package hints

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestRenderIncludesHintsAndFitsWidth(t *testing.T) {
	view := Render(theme.Default(), 40,
		Hint{Key: "Enter", Label: "Open"},
		Hint{Key: "Esc", Label: "Back"},
	)

	if !strings.Contains(view, "Enter") || !strings.Contains(view, "Back") {
		t.Fatalf("Render() = %q, want both hints", view)
	}

	if width := lipgloss.Width(view); width != 40 {
		t.Fatalf("Render() width = %d, want 40", width)
	}
}

func TestRenderKeepsShortcutLabelsTogether(t *testing.T) {
	view := Render(theme.Default(), 20, Hint{Key: "Enter", Label: "Open"}, Hint{Key: "Esc", Label: "Back"})

	lines := strings.Split(ansi.Strip(view), "\n")
	if len(lines) != 2 || strings.TrimSpace(lines[0]) != "Enter Open" || strings.TrimSpace(lines[1]) != "Esc Back" {
		t.Fatalf("wrapped hints = %q", lines)
	}
}
