package composer

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/commands"
)

type menu struct {
	items    []commands.Command
	selected int
}

func (m *Model) suggestions(text string) []commands.Command {
	prefix, ok := strings.CutPrefix(strings.TrimLeft(text, " \t"), "/")
	if !ok || strings.ContainsAny(prefix, " \t\r\n") {
		return nil
	}

	return m.match(prefix)
}

func (m *Model) updateMenu(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "up":
		m.menu.move(-1)
	case "down":
		m.menu.move(1)
	case "esc":
		m.menu = menu{}
	case "tab", "enter":
		m.input.SetValue("/" + m.menu.items[m.menu.selected].Name)
		m.menu = menu{}

		if key.String() == "enter" {
			return m.submit()
		}
	default:
		return m.edit(key)
	}

	return nil
}

func (m *menu) move(delta int) {
	m.selected = (m.selected + delta + len(m.items)) % len(m.items)
}
