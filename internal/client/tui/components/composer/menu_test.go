package composer_test

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/commands"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/composer"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestComposerMatchesOnlySlashCommandPrefixes(t *testing.T) {
	t.Parallel()

	var prefixes []string

	model := composer.New(theme.Default(), func(prefix string) []commands.Command {
		prefixes = append(prefixes, prefix)

		return nil
	})
	model.Focus()

	for _, text := range []string{"/", " /CO", "ordinary /co", "/context\nmessage", "/compact extra"} {
		model.Reset()
		model.Update(tea.PasteMsg{Content: text})
	}

	if !slices.Equal(prefixes, []string{"", "CO"}) {
		t.Fatalf("unexpected command prefixes %q", prefixes)
	}
}
