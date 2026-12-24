package theme_test

import (
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestPresets(t *testing.T) {
	for _, test := range []struct {
		name, background, code string
	}{
		{"dark", "", "monokai"},
		{"light", "#FFFFFF", "github"},
		{"dracula", "#282A36", "dracula"},
	} {
		palette := theme.New(test.name, theme.Colors{})
		if palette.CodeTheme != test.code {
			t.Errorf("%s code theme = %q", test.name, palette.CodeTheme)
		}

		if test.background == "" {
			if palette.Background != nil {
				t.Error("dark should inherit the terminal background")
			}
		} else if palette.Background != lipgloss.Color(test.background) {
			t.Errorf("%s background = %v", test.name, palette.Background)
		}
	}
}

func TestColorOverridesAreLocal(t *testing.T) {
	plain := theme.Default()
	custom := theme.New("dark", theme.Colors{Primary: "#101010", Background: "#EFEFEF"})

	if custom.Primary.GetForeground() != lipgloss.Color("#101010") || custom.Background != lipgloss.Color("#EFEFEF") {
		t.Fatal("custom colors were ignored")
	}

	if plain.Primary.GetForeground() != lipgloss.Color("#89DDFF") || plain.Background != nil {
		t.Fatal("overrides changed the default theme")
	}

	if custom.Text.GetForeground() != plain.Text.GetForeground() {
		t.Fatal("overrides changed an unrelated color")
	}
}
