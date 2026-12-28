package sessions

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/harness/session/state"
)

func (m *Model) applyLoaded(message loadedMsg) {
	m.loading = false

	m.err = message.err
	if m.err != nil {
		return
	}

	selection := m.currentID
	if len(m.sessions) > 0 {
		selection = m.sessions[m.selected].ID
	}

	m.sessions = message.sessions
	if m.currentID != "" && sessionIndex(m.sessions, m.currentID) < 0 {
		m.sessions = append([]state.Record{{ID: m.currentID}}, m.sessions...)
	}

	if index := sessionIndex(m.sessions, selection); index >= 0 {
		m.selected = index
	} else {
		m.selected = min(m.selected, max(0, len(m.sessions)-1))
	}
}

func (m *Model) applySaved(message savedMsg) tea.Cmd {
	m.saving = false
	if message.err != nil {
		m.err = message.err

		return nil
	}

	m.reset()
	m.loading = true

	return m.load()
}

func (m *Model) reset() {
	m.mode = browse
	m.err = nil
	m.input.Blur()
}

func (m *Model) editTitle(message tea.Msg) tea.Cmd {
	if m.mode != rename || m.saving {
		return nil
	}

	previous := m.input.Value()

	var command tea.Cmd

	m.input, command = m.input.Update(message)
	if m.input.Value() != previous {
		m.err = nil
	}

	return command
}

func (m *Model) move(delta int) tea.Cmd {
	m.err = nil
	m.selected = max(0, min(m.selected+delta, len(m.sessions)-1))

	return m.loadVisiblePreviews()
}

func sessionIndex(sessions []state.Record, id string) int {
	return slices.IndexFunc(sessions, func(session state.Record) bool {
		return session.ID == id
	})
}
