package sessions

import (
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/client"
	"github.com/vitaliipsl/crappy/internal/client/tui/navigation"
	"github.com/vitaliipsl/crappy/internal/client/tui/routes"
	"github.com/vitaliipsl/crappy/internal/service"
)

type loadedMsg struct {
	target   *Model
	sessions []state.Record
	err      error
}

type savedMsg struct {
	target *Model
	err    error
}

func (m *Model) load() tea.Cmd {
	return func() tea.Msg {
		sessions, err := m.services.Sessions.List(m.ctx)

		return loadedMsg{target: m, sessions: sessions, err: err}
	}
}

func (m *Model) renameSession(sessionID, title string) tea.Cmd {
	return func() tea.Msg {
		err := m.services.Sessions.Update(m.ctx, sessionID, service.UpdateSessionRequest{
			Metadata: map[string]string{client.SessionTitleKey: title},
		})

		return savedMsg{target: m, err: err}
	}
}

func (m *Model) deleteSession(sessionID string) tea.Cmd {
	return func() tea.Msg {
		err := m.services.Sessions.Delete(m.ctx, sessionID)

		return savedMsg{target: m, err: err}
	}
}

func open(sessionID string) tea.Cmd {
	return func() tea.Msg {
		return navigation.Reset(routes.Session(sessionID))
	}
}

func back() tea.Cmd {
	return func() tea.Msg {
		return navigation.Back()
	}
}
