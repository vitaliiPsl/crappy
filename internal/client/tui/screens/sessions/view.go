package sessions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/client"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/hints"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

const rowHeight = 3

func (m *Model) render() string {
	footer := m.footerView()
	height := m.listHeight(footer)
	list := lipgloss.NewStyle().Height(height).MaxHeight(height).MaxWidth(m.contentWidth()).
		Render(m.listView(visibleRows(height)))

	content := strings.Join([]string{m.headerView(), "", list, "", footer}, "\n")

	return pageStyle.Width(m.width).Height(m.height).MaxHeight(m.height).Render(content)
}

func (m *Model) headerView() string {
	header := m.theme.Primary.Bold(true).Render("Sessions")
	if len(m.sessions) > 0 {
		header += m.theme.Muted.Render(fmt.Sprintf("  %d/%d", m.selected+1, len(m.sessions)))
	}

	return header
}

func (m *Model) listView(rows int) string {
	if m.loading {
		return m.theme.Subtle.Render("Loading…")
	}

	if len(m.sessions) == 0 {
		return m.theme.Subtle.Render("No sessions yet")
	}

	start, end := m.visibleRange(rows)

	items := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		items = append(items, m.sessionView(i))
	}

	return strings.Join(items, "\n\n")
}

func (m *Model) sessionView(index int) string {
	session := m.sessions[index]
	width := max(1, m.contentWidth()-2)

	marker, style := "  ", m.theme.Text
	if index == m.selected {
		marker, style = "› ", m.theme.Primary.Bold(true)
	}

	current := ""
	if session.ID == m.currentID {
		current = "  · Current"
	}

	title := ansi.Truncate(sessionTitle(session), max(1, width-ansi.StringWidth(current)), "…")
	line := style.Render(marker+title) + m.theme.Subtle.Render(current)

	return line + "\n  " + m.detailView(session, width)
}

func (m *Model) detailView(session state.Record, width int) string {
	interactions := m.previews[session.ID]
	style := m.theme.Muted

	var text string
	switch {
	case len(interactions.Pending) > 0:
		style = m.theme.Warning
		text = "Question · " + singleLine(interactions.Pending[0].Question.Text)
	case interactions.Latest != nil:
		style = m.theme.Subtle
		text = "Update · " + singleLine(interactions.Latest.Message)
	default:
		text = sessionDetails(session, width)
	}

	return style.Render(ansi.Truncate(text, width, "…"))
}

func (m *Model) footerView() string {
	width := m.contentWidth()
	if m.saving {
		return m.theme.Subtle.Width(width).Align(lipgloss.Center).Render("Saving…")
	}

	var footer string
	switch {
	case m.mode == rename:
		footer = m.input.View() + "\n" + hints.Render(m.theme, width,
			hints.Hint{Key: "Enter", Label: "Save"},
			hints.Hint{Key: "Esc", Label: "Cancel"},
		)
	case m.mode == confirmDelete:
		title := sessionTitle(m.sessions[m.selected])
		prompt := "Delete “" + ansi.Truncate(title, max(1, width-10), "…") + "”?"
		footer = m.theme.Warning.Width(width).Align(lipgloss.Center).Render(prompt) + "\n" + hints.Render(m.theme, width,
			hints.Hint{Key: "Enter", Label: "Delete"},
			hints.Hint{Key: "Esc", Label: "Cancel"},
		)
	case len(m.sessions) == 0:
		footer = hints.Render(m.theme, width, hints.Hint{Key: "n", Label: "New"})
	default:
		footer = hints.Render(m.theme, width,
			hints.Hint{Key: "n", Label: "New"},
			hints.Hint{Key: "r", Label: "Rename"},
			hints.Hint{Key: "d", Label: "Delete"},
		)
	}

	if m.err != nil {
		footer = m.theme.Error.Width(width).Align(lipgloss.Center).Render(ansi.Truncate(m.err.Error(), width, "…")) + "\n" + footer
	}

	return footer
}

func (m *Model) contentWidth() int {
	return max(1, m.width-pageStyle.GetHorizontalFrameSize())
}

func (m *Model) listHeight(footer string) int {
	return max(1, m.height-3-lipgloss.Height(footer))
}

func (m *Model) pageSize() int {
	return visibleRows(m.listHeight(m.footerView()))
}

func (m *Model) visibleRange(rows int) (int, int) {
	start := max(0, min(m.selected-rows/2, len(m.sessions)-rows))

	return start, min(start+rows, len(m.sessions))
}

func visibleRows(height int) int {
	return max(1, (height+1)/rowHeight)
}

func sessionDetails(session state.Record, width int) string {
	directory := sessionDirectory(session)

	home, _ := os.UserHomeDir()
	if home != "" && (directory == home || strings.HasPrefix(directory, home+string(filepath.Separator))) {
		directory = "~" + strings.TrimPrefix(directory, home)
	}

	date := ""
	if !session.CreatedAt.IsZero() {
		format := "Jan 2, 15:04"
		if width < 32 {
			format = "Jan 2"
		}

		date = session.CreatedAt.Local().Format(format)
		if directory != "" {
			date += "  ·  "
		}
	}

	if overflow := ansi.StringWidth(date+directory) - width; overflow > 0 {
		directory = ansi.TruncateLeft(directory, overflow+1, "…")
	}

	return date + directory
}

func sessionDirectory(session state.Record) string {
	var directory string
	if raw, ok := session.Values[workdir.StateKey]; ok {
		_ = json.Unmarshal(raw, &directory)
	}

	return singleLine(directory)
}

func sessionTitle(session state.Record) string {
	if title := storedTitle(session); title != "" {
		return title
	}

	if directory := sessionDirectory(session); directory != "" {
		return filepath.Base(directory)
	}

	return "Untitled"
}

func storedTitle(session state.Record) string {
	metadata, _ := service.SessionMetadata(session)

	return client.SessionTitle(metadata[client.SessionTitleKey])
}

func singleLine(text string) string {
	fields := strings.FieldsFunc(ansi.Strip(text), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})

	return strings.Join(fields, " ")
}
