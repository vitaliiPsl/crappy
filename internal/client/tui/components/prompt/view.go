package prompt

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/internal/client/tui/components/hints"
)

func (m *Model) View() string {
	if !m.Active() {
		return ""
	}

	if m.mode == collapsed {
		width := max(1, m.width-m.surface.GetHorizontalFrameSize())

		return m.surface.Width(m.width).Render(m.theme.Primary.Render(ansi.Truncate(
			"> Question waiting · Enter to answer", width, "…",
		)))
	}

	width := max(1, m.width-m.surface.GetHorizontalFrameSize())
	body, selectedLine := m.bodyContent(width)

	editor := ""
	if m.mode == editing {
		editor = m.input.View()
	}

	caption := m.caption()
	chrome := m.surface.GetVerticalFrameSize() + lipgloss.Height(caption)

	separator := "\n\n"
	if m.height-chrome < 3 {
		separator = "\n"
	}

	editorHeight := 0
	if editor != "" {
		editorHeight = lipgloss.Height(editor) + len(separator) - 1
	}

	height := max(1, min(lipgloss.Height(body), m.height-chrome-editorHeight))
	m.body.SetWidth(width)
	m.body.SetHeight(height)
	m.body.SetContent(body)

	if m.followSelection {
		offset := m.body.YOffset()
		if selectedLine < offset {
			m.body.SetYOffset(selectedLine)
		} else if selectedLine >= offset+height {
			m.body.SetYOffset(selectedLine - height + 1)
		}

		m.followSelection = false
	}

	content := m.body.View()
	if editor != "" {
		content += separator + editor
	}

	if caption != "" {
		content = m.theme.Subtle.Render(ansi.Truncate(caption, width, "…")) + "\n" + content
	}

	return m.surface.Width(m.width).Render(content)
}

func (m Model) caption() string {
	title := ""
	if len(m.requests) > 1 {
		title = fmt.Sprintf("Question 1 of %d", len(m.requests))
	}

	if m.submitting {
		if title != "" {
			title += " · "
		}

		title += "Sending answer…"
	}

	return title
}

func (m Model) Shortcuts() string {
	values := []hints.Hint{}
	switch m.mode {
	case choosing:
		values = append(values, hints.Hint{Key: "↑/↓", Label: "Select"}, hints.Hint{Key: "Enter", Label: "Answer"}, hints.Hint{Key: "Esc", Label: "Hide"})
	case editing:
		back := "Hide"
		if len(m.Current().Question.Choices) > 0 {
			back = "Back"
		}

		values = append(values, hints.Hint{Key: "Enter", Label: "Answer"}, hints.Hint{Key: "Shift+Enter", Label: "Newline"}, hints.Hint{Key: "Esc", Label: back})
	case collapsed:
		values = append(values, hints.Hint{Key: "Enter", Label: "Answer"})
	}

	values = append(values, hints.Hint{Key: "Ctrl+X", Label: "Cancel work"})

	return hints.Render(m.theme, m.width, values...)
}

func (m Model) bodyContent(width int) (string, int) {
	lines := []string{m.theme.Text.Background(m.theme.Surface.GetBackground()).Width(width).
		Render(ansi.Hardwrap(ansi.Strip(m.Current().Question.Text), width, false))}

	selectedLine := 0
	if m.mode == choosing {
		lines = append(lines, "")
		for index := 0; index <= len(m.Current().Question.Choices); index++ {
			label := "Write your own answer…"
			if index < len(m.Current().Question.Choices) {
				label = m.Current().Question.Choices[index].Label
			}

			marker, style := "  ", m.theme.Subtle
			if index == m.selected {
				marker, style = "› ", m.theme.Text.Bold(true)
				selectedLine = lipgloss.Height(strings.Join(lines, "\n"))
			}

			label = strings.Join(strings.Fields(ansi.Strip(label)), " ")
			lines = append(lines, style.Background(m.theme.Surface.GetBackground()).Width(width).
				Render(ansi.Hardwrap(marker+label, width, false)))
		}

		description := "Type an answer in your own words."
		if m.selected < len(m.Current().Question.Choices) {
			description = m.Current().Question.Choices[m.selected].Description
		}

		if description != "" {
			lines = append(lines, "", m.theme.Subtle.Background(m.theme.Surface.GetBackground()).Width(width).
				Render(ansi.Hardwrap(ansi.Strip(description), width, false)))
		}
	}

	return strings.Join(lines, "\n"), selectedLine
}
