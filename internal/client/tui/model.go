package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/navigation"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

type model struct {
	theme     *theme.Theme
	navigator *navigation.Model
}

func newModel(
	palette *theme.Theme,
	initial navigation.Route,
	factories map[navigation.RouteName]navigation.Factory,
) model {
	return model{
		theme:     palette,
		navigator: navigation.New(initial, factories),
	}
}

func (m model) Init() tea.Cmd {
	return m.navigator.Init()
}

func (m model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := message.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		m.navigator.Close()

		return m, tea.Quit
	}

	_, command := m.navigator.Update(message)

	return m, command
}

func (m model) View() tea.View {
	view := m.navigator.View()
	view.AltScreen = true
	view.ForegroundColor = m.theme.Text.GetForeground()
	view.BackgroundColor = m.theme.Background
	view.MouseMode = tea.MouseModeCellMotion

	return view
}
