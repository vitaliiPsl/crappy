package sessions

import (
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/internal/service"
)

type previewMsg struct {
	sessionID string
	state     service.InteractionState
	err       error
}

func (m *Model) loadVisiblePreviews() tea.Cmd {
	start, end := m.visibleRange(m.pageSize())

	var commands []tea.Cmd
	for _, session := range m.sessions[start:end] {
		id := session.ID
		if _, loaded := m.previews[id]; loaded || m.fetching[id] != nil {
			continue
		}

		commands = append(commands, m.loadPreview(id))
	}

	return tea.Batch(commands...)
}

func (m *Model) refreshPreview(id string) tea.Cmd {
	index := sessionIndex(m.sessions, id)
	if index < 0 && !m.loading && m.mode == browse {
		return m.load()
	}

	start, end := m.visibleRange(m.pageSize())
	if index >= start && index < end {
		return m.loadPreview(id)
	}

	delete(m.previews, id)
	delete(m.fetching, id)

	return nil
}

func (m *Model) loadPreview(id string) tea.Cmd {
	request := &previewMsg{sessionID: id}
	m.fetching[id] = request

	return func() tea.Msg {
		request.state, request.err = m.services.GetInteractions(m.ctx, id)

		return request
	}
}

func (m *Model) applyPreview(message *previewMsg) {
	if m.fetching[message.sessionID] != message {
		return
	}

	delete(m.fetching, message.sessionID)

	if message.err == nil {
		m.previews[message.sessionID] = message.state
	}
}
