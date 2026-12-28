package transcript

import (
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/report"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
)

type block struct {
	execution *run
	command   *entry
}

type entry struct {
	message     kit.Message
	output      report.Output
	cachedWidth int
	cachedText  string
}

type Model struct {
	viewport      viewport.Model
	renderer      render.Renderer
	blocks        []block
	lastExecution *run

	follow bool
	dirty  bool
	view   string
}

func New(renderer render.Renderer) Model {
	viewport := viewport.New()
	viewport.SoftWrap = true

	return Model{
		viewport: viewport,
		renderer: renderer,
		follow:   true,
		dirty:    true,
	}
}

func (m *Model) Update(message tea.Msg) tea.Cmd {
	var command tea.Cmd

	m.viewport, command = m.viewport.Update(message)
	m.follow = m.viewport.AtBottom()
	m.view = ""

	return command
}

func (m *Model) View() string {
	if m.dirty {
		m.viewport.SetContent(m.render())

		if m.follow {
			m.viewport.GotoBottom()
		} else {
			m.follow = m.viewport.AtBottom()
		}

		m.dirty = false
		m.view = ""
	}

	if m.view == "" {
		m.view = m.viewport.View()
	}

	return m.view
}

func (m *Model) Activity() string {
	e := m.lastExecution
	if e == nil {
		return ""
	}

	switch e.status {
	case executionFinished:
		return ""
	case executionCompacting:
		return "Compacting context"
	}

	if activity := e.stream.activity(); activity != "" {
		return activity
	}

	for _, part := range e.lastReply {
		if part.Type == kit.ContentTypeToolCall && part.ToolCall != nil {
			return m.renderer.ToolActivity(*part.ToolCall)
		}
	}

	return ""
}

func (m *Model) SetSize(width, height int) {
	width = max(width, 1)
	height = max(height, 1)

	if width == m.viewport.Width() && height == m.viewport.Height() {
		return
	}

	m.viewport.SetWidth(width)
	m.viewport.SetHeight(height)

	m.dirty = true
}

func (m *Model) Start(executionID string) {
	m.editExecution(executionID).status = executionRunning
}

func (m *Model) Append(executionID string, message kit.Message) {
	m.editExecution(executionID).append(message)
}

func (m *Model) AppendUpdate(executionID, message string) {
	run := m.editExecution(executionID)
	run.history = append(run.history, &entry{output: m.renderer.Update(message)})
}

// AppendCommand appends styled TUI output; callers must sanitize external text.
func (m *Model) AppendCommand(name string, output report.Output) {
	command := &entry{output: m.renderer.Command(name, output)}
	m.blocks = append(m.blocks, block{command: command})
	m.dirty = true
}

func (m *Model) Apply(executionID string, event kit.AgentEvent) {
	m.editExecution(executionID).stream.apply(event)
}

func (m *Model) StartCompaction(executionID string) {
	m.editExecution(executionID).status = executionCompacting
}

func (m *Model) AppendCompaction(executionID string, generated compaction.Compaction) {
	run := m.editExecution(executionID)
	if run.status == executionCompacting {
		run.status = executionRunning
	}

	run.history = append(run.history, &entry{output: m.renderer.Compaction(generated)})
}

func (m *Model) SetFinishReason(executionID string, reason kit.FinishReason) {
	m.editExecution(executionID).reason = reason
}

func (m *Model) Finish(record execution.Record, elapsed time.Duration) {
	run := m.editExecution(record.ID)
	run.stream.reset()
	run.status = executionFinished
	run.outcome = m.renderer.Outcome(record, run.reason, elapsed)
}

func (m *Model) editExecution(id string) *run {
	m.dirty = true

	if m.lastExecution != nil && m.lastExecution.id == id {
		return m.lastExecution
	}

	created := newRun(id)
	m.blocks = append(m.blocks, block{execution: created})
	m.lastExecution = created

	return created
}
