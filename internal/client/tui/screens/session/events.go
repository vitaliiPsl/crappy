package session

import (
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/service"
)

func (m *Model) applyEvent(value event.Event) tea.Cmd {
	usage, err := service.UsageFromEvent(value)
	if err != nil {
		m.notice = err

		return nil
	}

	m.sessionUsage.Add(usage)

	decode := func(target any) bool {
		if err := json.Unmarshal(value.Payload, target); err != nil {
			m.notice = err

			return false
		}

		return true
	}

	switch value.Type {
	case interaction.RequestedEntryType:
		var request interaction.Request
		if decode(&request) {
			m.composer.Blur()

			return m.prompt.Add(request)
		}
	case interaction.AnsweredEntryType:
		var response interaction.Response
		if decode(&response) {
			return m.removePrompt(response.RequestID)
		}
	case interaction.CancelledEntryType:
		var requestID string
		if decode(&requestID) {
			return m.removePrompt(requestID)
		}
	case interaction.NotifiedEntryType:
		var notification interaction.Notification
		if decode(&notification) {
			m.transcript.AppendUpdate(value.ExecutionID, notification.Message)
		}
	case agent.MessageEntryType:
		var message kit.Message
		if decode(&message) {
			m.transcript.Append(value.ExecutionID, message)
		}
	case agent.FinishEntryType:
		var reason kit.FinishReason
		if decode(&reason) {
			m.transcript.SetFinishReason(value.ExecutionID, reason)
		}
	case agent.EventType:
		var agentEvent kit.AgentEvent
		if decode(&agentEvent) {
			m.transcript.Apply(value.ExecutionID, agentEvent)
		}
	case compaction.StartedEventType:
		m.transcript.StartCompaction(value.ExecutionID)
	case compaction.EntryType:
		var generated compaction.Compaction
		if decode(&generated) {
			m.transcript.AppendCompaction(value.ExecutionID, generated)
		}
	case execution.EntryType:
		var record execution.Record
		if decode(&record) {
			record.ID = value.ExecutionID

			return m.applyExecutionEvent(record, value.CreatedAt)
		}
	}

	return nil
}

func (m *Model) applyExecutionEvent(record execution.Record, at time.Time) tea.Cmd {
	previous := m.applyExecution(record)
	if record.Status == execution.Running {
		m.startedAt = at
		m.transcript.Start(record.ID)

		return m.updateSpinner(m.spinner.Tick())
	}

	if previous == execution.Queued || (!record.Status.Terminal() && record.Status != execution.Interrupted) {
		return nil
	}

	var elapsed time.Duration
	if previous == execution.Running && !m.startedAt.IsZero() && at.After(m.startedAt) {
		elapsed = at.Sub(m.startedAt)
	}

	m.transcript.Finish(record, elapsed)

	return nil
}
