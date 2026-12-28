package session

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/harness/interaction"
	promptview "github.com/vitaliipsl/crappy/internal/client/tui/components/prompt"
)

type promptResponseMsg struct {
	target    *Model
	requestID string
	err       error
}

func (promptResponseMsg) Broadcast() {}

func (m *Model) removePrompt(requestID string) tea.Cmd {
	command := m.prompt.Remove(requestID)
	if !m.prompt.Active() {
		return tea.Batch(m.composer.Focus(), m.updateSpinner(m.spinner.Tick()))
	}

	return command
}

func (m *Model) respond(message promptview.Submit) tea.Cmd {
	if m.terminalErr != nil || !m.prompt.BeginSubmit(message.RequestID) {
		return nil
	}

	sessionID := m.sessionID

	return func() tea.Msg {
		err := m.services.Respond(m.ctx, sessionID, message.RequestID, message.Answer)

		return promptResponseMsg{target: m, requestID: message.RequestID, err: err}
	}
}

func (m *Model) handlePromptResponse(message promptResponseMsg) tea.Cmd {
	if message.target != m || m.ctx.Err() != nil {
		return nil
	}

	m.prompt.EndSubmit(message.requestID)

	if message.err == nil || errors.Is(message.err, interaction.ErrNotFound) {
		return m.removePrompt(message.requestID)
	}

	m.notice = message.err

	return nil
}
