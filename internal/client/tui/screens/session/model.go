package session

import (
	"context"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/client/tui/commands"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/composer"
	promptview "github.com/vitaliipsl/crappy/internal/client/tui/components/prompt"
	queueview "github.com/vitaliipsl/crappy/internal/client/tui/components/queue"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/transcript/render"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/service"
)

type Sessions interface {
	Create(context.Context, service.CreateSessionRequest) (state.Record, error)
	Get(context.Context, string) (state.Record, error)
	Execute(context.Context, string, ...kit.Content) (string, error)
	Steer(context.Context, string, ...kit.Content) error
	Resume(context.Context, string) (string, error)
	Compact(context.Context, string) (string, error)
	Subscribe(context.Context, string, uint64) (event.Subscription, error)
}

type Executions interface {
	Cancel(context.Context, string, string) error
	Wait(context.Context, string, string) (execution.Status, error)
}

type Services struct {
	Sessions       Sessions
	Executions     Executions
	Respond        func(context.Context, string, string, interaction.Answer) error
	GetModel       func(context.Context) (service.ModelSelection, error)
	GetContext     func(context.Context, string) (service.ContextReport, error)
	ListMCPServers func(context.Context) ([]service.MCPServer, error)
}

type options struct {
	theme     *theme.Theme
	rendering string
}

type Option func(*options)

func WithTheme(palette *theme.Theme) Option {
	return func(o *options) {
		o.theme = palette
	}
}

func WithRendering(format string) Option {
	return func(o *options) {
		o.rendering = format
	}
}

type Model struct {
	theme  *theme.Theme
	ctx    context.Context
	cancel context.CancelFunc

	services     Services
	subscription event.Subscription
	commands     *commands.Registry

	sessionID         string
	hasSessionUpdates bool
	workdir           string
	pending           []execution.Record
	submission        string
	loading           map[string]bool
	notice            error
	terminalErr       error

	sessionUsage kit.Usage
	model        service.ModelSelection
	startedAt    time.Time
	spinner      spinner.Model

	transcript transcript.Model
	composer   composer.Model
	prompt     promptview.Model
	queue      queueview.Model
	width      int
	height     int
}

func New(ctx context.Context, services Services, sessionID string, opts ...Option) *Model {
	var config options

	for _, option := range opts {
		option(&config)
	}

	if config.theme == nil {
		config.theme = theme.Default()
	}

	ctx, cancel := context.WithCancel(ctx)

	model := &Model{
		theme:      config.theme,
		ctx:        ctx,
		cancel:     cancel,
		services:   services,
		sessionID:  sessionID,
		loading:    make(map[string]bool),
		spinner:    spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		transcript: transcript.New(render.New(config.theme, config.rendering)),
		prompt:     promptview.New(config.theme),
		queue:      queueview.New(config.theme),
	}
	model.commands = model.newCommands()
	model.composer = composer.New(config.theme, model.commands.Match)

	return model
}

func (m *Model) Init() tea.Cmd {
	if m.sessionID == "" {
		return tea.Batch(m.composer.Init(), m.loadModel(), m.loadWorkdir())
	}

	return tea.Batch(m.composer.Init(), m.loadModel(), m.loadWorkdir(), m.subscribe())
}

func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		m.width = message.Width
		m.height = message.Height

		return m, nil
	case modelMsg:
		m.handleModel(message)

		return m, nil
	case workdirMsg:
		m.handleWorkdir(message)

		return m, nil
	case outputMsg:
		m.handleOutput(message)

		return m, nil
	case subscribedMsg:
		return m, m.handleSubscribed(message)
	case eventMsg:
		return m, m.handleEvent(message)
	case event.Event:
		if message.SessionID == m.sessionID {
			return m, nil
		}

		switch message.Type {
		case interaction.RequestedEntryType, interaction.NotifiedEntryType:
			m.hasSessionUpdates = true
		}

		return m, nil
	case spinnerMsg:
		return m, m.updateSpinner(message.tick)
	case createdMsg:
		return m, m.handleCreated(message)
	case executeResultMsg:
		return m, m.handleExecuteResult(message)
	case executionWaitMsg:
		m.handleExecutionWait(message)

		return m, nil
	case cancelResultMsg:
		m.handleCancelResult(message)

		return m, nil
	case promptResponseMsg:
		return m, m.handlePromptResponse(message)
	case promptview.Submit:
		return m, m.respond(message)
	case promptview.Cancel:
		if request := m.prompt.Current(); request.ID == message.RequestID {
			return m, m.cancelExecution(request.ExecutionID)
		}

		return m, nil
	case queueview.Cancel:
		if m.terminalErr != nil {
			return m, nil
		}

		return m, m.cancelExecution(message.ExecutionID)
	case composer.Submit:
		if m.queue.Opened() || m.prompt.Active() {
			return m, nil
		}

		return m, m.submit(message.Text)
	case tea.MouseWheelMsg:
		if m.queue.Opened() {
			return m, m.queue.Update(message)
		}

		if m.prompt.Expanded() {
			return m, m.prompt.Update(message)
		}

		return m, m.transcript.Update(message)
	case tea.KeyPressMsg:
		if message.String() == "ctrl+p" {
			return m, m.showSessions()
		}

		if m.queue.Opened() {
			command := m.queue.Update(message)
			if !m.queue.Opened() {
				return m, m.composer.Focus()
			}

			return m, command
		}

		if m.prompt.Active() {
			if !m.prompt.Expanded() && isTranscriptKey(message.String()) {
				return m, m.transcript.Update(message)
			}

			return m, m.prompt.Update(message)
		}

		if m.composer.Suggesting() {
			return m, m.composer.Update(message)
		}

		if message.String() == cancelKey && m.running() {
			return m, m.cancelExecution(m.pending[0].ID)
		}

		if message.String() == steerKey && m.running() {
			return m, m.submitSteering()
		}

		if isTranscriptKey(message.String()) {
			return m, m.transcript.Update(message)
		}
	}

	if m.prompt.Active() {
		return m, m.prompt.Update(message)
	}

	return m, m.composer.Update(message)
}

func (m *Model) View() tea.View {
	return tea.NewView(m.render())
}

func (m *Model) Close() {
	m.cancel()

	if m.subscription != nil {
		m.subscription.Close()
	}
}

func (m *Model) running() bool {
	return len(m.pending) > 0 && m.pending[0].Status == execution.Running && m.terminalErr == nil
}
