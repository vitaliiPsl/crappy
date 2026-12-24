package hints

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

const (
	separator       = "  •  "
	minimumViewSize = 1
)

type Hint struct {
	Key   string
	Label string
}

func Render(palette *theme.Theme, width int, values ...Hint) string {
	var lines []string

	divider := palette.Muted.Render(separator)

	line := ""
	for _, hint := range values {
		item := palette.Subtle.Render(hint.Key) + " " + palette.Muted.Render(hint.Label)
		switch {
		case line == "":
			line = item
		case lipgloss.Width(line+divider+item) > width:
			lines = append(lines, line)
			line = item
		default:
			line += divider + item
		}
	}

	return lipgloss.NewStyle().
		Width(max(width, minimumViewSize)).
		Align(lipgloss.Center).
		Render(strings.Join(append(lines, line), "\n"))
}
