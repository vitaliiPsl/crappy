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

	switch value.Type {
	case interaction.RequestedEntryType, interaction.AnsweredEntryType, interaction.CancelledEntryType:
		return m.applyPromptEvent(value)
	case agent.MessageEntryType:
		var message kit.Message
		if err := json.Unmarshal(value.Payload, &message); err != nil {
			m.notice = err

			return nil
		}

		m.transcript.Append(value.ExecutionID, message)
	case agent.FinishEntryType:
		var reason kit.FinishReason
		if err := json.Unmarshal(value.Payload, &reason); err != nil {
			m.notice = err

			return nil
		}

		m.transcript.SetFinishReason(value.ExecutionID, reason)
	case agent.EventType:
		var agentEvent kit.AgentEvent
		if err := json.Unmarshal(value.Payload, &agentEvent); err != nil {
			m.notice = err

			return nil
		}

		m.transcript.Apply(value.ExecutionID, agentEvent)
	case compaction.StartedEventType:
		m.transcript.StartCompaction(value.ExecutionID)
	case compaction.EntryType:
		var generated compaction.Compaction
		if err := json.Unmarshal(value.Payload, &generated); err != nil {
			m.notice = err

			return nil
		}

		m.transcript.AppendCompaction(value.ExecutionID, generated)
	case execution.EntryType:
		var record execution.Record
		if err := json.Unmarshal(value.Payload, &record); err != nil {
			m.notice = err

			return nil
		}

		record.ID = value.ExecutionID
		previous := m.applyExecution(record)

		if record.Status == execution.Running {
			m.startedAt = value.CreatedAt
			m.transcript.Start(record.ID)

			return m.updateSpinner(m.spinner.Tick())
		}

		if previous == execution.Queued || (!record.Status.Terminal() && record.Status != execution.Interrupted) {
			return nil
		}

		var elapsed time.Duration
		if previous == execution.Running && !m.startedAt.IsZero() && value.CreatedAt.After(m.startedAt) {
			elapsed = value.CreatedAt.Sub(m.startedAt)
		}

		m.transcript.Finish(record, elapsed)
	}

	return nil
}
