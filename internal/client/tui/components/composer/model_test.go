package composer_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/commands"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/composer"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestSubmitPreservesInputUntilReset(t *testing.T) {
	model := composer.New(theme.Default(), commands.New().Match)
	model.Focus()
	model.Update(tea.PasteMsg{Content: "hello"})

	command := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	message, ok := command().(composer.Submit)

	if !ok || message.Text != "hello" {
		t.Fatalf("message = %#v, want Submit hello", message)
	}

	if model.Value() != "hello" {
		t.Fatalf("input = %q, want hello", model.Value())
	}

	model.Reset()

	if model.Value() != "" {
		t.Fatalf("input = %q, want empty", model.Value())
	}
}

func TestViewUsesAvailableWidth(t *testing.T) {
	model := composer.New(theme.Default(), commands.New().Match)
	model.SetSize(80, 12)

	if width := lipgloss.Width(model.View()); width != 80 {
		t.Fatalf("view width = %d, want 80", width)
	}
}

func TestOversizedPastePreservesDraft(t *testing.T) {
	model := composer.New(theme.Default(), commands.New().Match)
	model.Focus()
	model.SetSize(60, 12)
	model.Update(tea.PasteMsg{Content: "draft"})
	model.Update(tea.PasteMsg{Content: strings.Repeat("data\n", 10000)})

	if model.Value() != "draft" || !strings.Contains(model.View(), "Paste rejected") {
		t.Fatalf("unexpected input after oversized paste: %q", model.View())
	}
}
