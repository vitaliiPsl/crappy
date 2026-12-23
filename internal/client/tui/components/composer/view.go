package composer

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const maxMenuRows = 8

func (m Model) View() string {
	body := strings.TrimRight(m.input.View(), "\n")
	input := composerStyle.
		Width(max(m.width, 1)).
		Padding(composerPaddingY, composerPaddingX).
		Render(body)

	if m.warning != "" {
		return warningStyle.Render(ansi.Truncate(m.warning, m.width, "…")) + "\n" + input
	}

	if !m.Suggesting() {
		return input
	}

	return m.menu.render(m.width, m.height-m.input.Height()) + input
}

func (m menu) render(width, available int) string {
	rows := min(len(m.items), available, maxMenuRows)
	if rows <= 0 {
		return ""
	}

	start := min(max(0, m.selected-rows/2), len(m.items)-rows)
	lines := make([]string, 0, rows)

	for i := start; i < start+rows; i++ {
		item := m.items[i]

		marker, style := "  ", commandStyle
		if i == m.selected {
			marker, style = "› ", selectedStyle
		}

		label := fmt.Sprintf("%s/%-10s %s", marker, item.Name, item.Description)
		lines = append(lines, style.Render(ansi.Truncate(label, width, "…")))
	}

	return strings.Join(lines, "\n") + "\n"
}
