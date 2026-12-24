package composer_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/commands"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/composer"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestHistoryRestoresDraftAndRespectsMultilineEditing(t *testing.T) {
	m := composer.New(theme.Default(), commands.New().Match)
	m.SetSize(60, 12)
	m.Focus()
	m.Accepted("first")
	m.Accepted("second")
	m.Accepted("second")
	m.Update(tea.PasteMsg{Content: "two\nlines"})

	for _, step := range []struct {
		key  rune
		want string
	}{
		{tea.KeyUp, "two\nlines"},
		{tea.KeyUp, "second"},
		{tea.KeyUp, "first"},
		{tea.KeyDown, "second"},
		{tea.KeyDown, "two\nlines"},
	} {
		m.Update(tea.KeyPressMsg{Code: step.key})

		if got := m.Value(); got != step.want {
			t.Fatalf("input = %q, want %q", got, step.want)
		}
	}
}
