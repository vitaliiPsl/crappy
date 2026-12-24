package theme

import (
	"cmp"
	"image/color"

	"charm.land/bubbles/v2/textarea"
	"charm.land/lipgloss/v2"
)

type Colors struct {
	Primary    string `yaml:"primary,omitempty" validate:"omitempty,hexcolor,len=7"`
	Text       string `yaml:"text,omitempty" validate:"omitempty,hexcolor,len=7"`
	Subtle     string `yaml:"subtle,omitempty" validate:"omitempty,hexcolor,len=7"`
	Muted      string `yaml:"muted,omitempty" validate:"omitempty,hexcolor,len=7"`
	Error      string `yaml:"error,omitempty" validate:"omitempty,hexcolor,len=7"`
	Success    string `yaml:"success,omitempty" validate:"omitempty,hexcolor,len=7"`
	Warning    string `yaml:"warning,omitempty" validate:"omitempty,hexcolor,len=7"`
	Surface    string `yaml:"surface,omitempty" validate:"omitempty,hexcolor,len=7"`
	Background string `yaml:"background,omitempty" validate:"omitempty,hexcolor,len=7"`
}

type Theme struct {
	Primary lipgloss.Style
	Text    lipgloss.Style
	Subtle  lipgloss.Style
	Muted   lipgloss.Style
	Error   lipgloss.Style
	Success lipgloss.Style
	Warning lipgloss.Style
	Surface lipgloss.Style

	Background color.Color
	CodeTheme  string
}

func Default() *Theme {
	return New("dark", Colors{})
}

func New(name string, colors Colors) *Theme {
	base, code := preset(name)
	t := &Theme{
		Primary:   foreground(cmp.Or(colors.Primary, base.Primary)),
		Text:      foreground(cmp.Or(colors.Text, base.Text)),
		Subtle:    foreground(cmp.Or(colors.Subtle, base.Subtle)),
		Muted:     foreground(cmp.Or(colors.Muted, base.Muted)),
		Error:     foreground(cmp.Or(colors.Error, base.Error)),
		Success:   foreground(cmp.Or(colors.Success, base.Success)),
		Warning:   foreground(cmp.Or(colors.Warning, base.Warning)),
		Surface:   lipgloss.NewStyle().Background(lipgloss.Color(cmp.Or(colors.Surface, base.Surface))),
		CodeTheme: code,
	}

	if background := cmp.Or(colors.Background, base.Background); background != "" {
		t.Background = lipgloss.Color(background)
	}

	return t
}

func (t *Theme) Editor(styles textarea.Styles) textarea.Styles {
	state := textarea.StyleState{
		Base:        t.Surface,
		Text:        t.Text,
		Placeholder: t.Subtle,
		Prompt:      t.Primary,
		CursorLine:  t.Surface,
		EndOfBuffer: lipgloss.NewStyle().Foreground(t.Surface.GetBackground()),
	}
	styles.Focused, styles.Blurred = state, state
	styles.Cursor.Color = t.Primary.GetForeground()

	return styles
}

func foreground(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
}

func preset(name string) (Colors, string) {
	switch name {
	case "light":
		return Colors{
			Primary: "#0550AE", Text: "#1F2328", Subtle: "#424A53", Muted: "#636C76",
			Error: "#CF222E", Success: "#116329", Warning: "#895400",
			Surface: "#EAEFF5", Background: "#FFFFFF",
		}, "github"
	case "dracula":
		return Colors{
			Primary: "#BD93F9", Text: "#F8F8F2", Subtle: "#D3D5E5", Muted: "#9DA7CD",
			Error: "#FF5555", Success: "#50FA7B", Warning: "#F1FA8C",
			Surface: "#44475A", Background: "#282A36",
		}, "dracula"
	default:
		return Colors{
			Primary: "#89DDFF", Text: "#EEFFFF", Subtle: "#B0B0B0", Muted: "#777777",
			Error: "#FF5370", Success: "#C3E88D", Warning: "#FFCB6B",
			Surface: "#555662",
		}, "monokai"
	}
}
