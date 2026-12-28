package sessions

import (
	"context"
	"errors"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/client"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/service"
)

type mode int

const (
	browse mode = iota
	rename
	confirmDelete
)

var (
	errCurrentSession = errors.New("current session cannot be deleted")
	errEmptyTitle     = errors.New("session title cannot be empty")
)

type Sessions interface {
	List(context.Context) ([]state.Record, error)
	Update(context.Context, string, service.UpdateSessionRequest) error
	Delete(context.Context, string) error
}

type Services struct {
	Sessions        Sessions
	GetInteractions func(context.Context, string) (service.InteractionState, error)
}

type Model struct {
	theme    *theme.Theme
	ctx      context.Context
	cancel   context.CancelFunc
	services Services

	currentID string
	sessions  []state.Record
	selected  int
	previews  map[string]service.InteractionState
	fetching  map[string]*previewMsg

	mode    mode
	input   textinput.Model
	loading bool
	saving  bool
	err     error

	width  int
	height int
}

func New(ctx context.Context, services Services, currentID string, palette *theme.Theme) *Model {
	ctx, cancel := context.WithCancel(ctx)

	input := textinput.New()
	styles := input.Styles()
	styles.Focused.Prompt = palette.Primary
	styles.Focused.Text = palette.Text
	styles.Cursor.Color = palette.Primary.GetForeground()
	input.SetStyles(styles)
	input.Prompt = "Rename  "
	input.CharLimit = client.SessionTitleLimit

	return &Model{
		theme:     palette,
		ctx:       ctx,
		cancel:    cancel,
		services:  services,
		currentID: currentID,
		previews:  make(map[string]service.InteractionState),
		fetching:  make(map[string]*previewMsg),
		loading:   true,
		input:     input,
	}
}

func (m *Model) Init() tea.Cmd {
	return m.load()
}

func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = message.Width, message.Height
		m.input.SetWidth(max(1, m.contentWidth()-len(m.input.Prompt)-1))
		m.input.SetCursor(m.input.Position())

		return m, m.loadVisiblePreviews()
	case loadedMsg:
		if message.target == m {
			m.applyLoaded(message)

			return m, m.loadVisiblePreviews()
		}
	case event.Event:
		return m, m.refreshPreview(message.SessionID)
	case *previewMsg:
		m.applyPreview(message)
	case savedMsg:
		if message.target == m {
			return m, m.applySaved(message)
		}
	case tea.KeyPressMsg:
		return m, m.handleKey(message)
	default:
		return m, m.editTitle(message)
	}

	return m, nil
}

func (m *Model) View() tea.View {
	return tea.NewView(m.render())
}

func (m *Model) Close() {
	m.cancel()
}

func (m *Model) handleKey(key tea.KeyPressMsg) tea.Cmd {
	if m.saving {
		return nil
	}

	switch key.String() {
	case "ctrl+p":
		return back()
	case "esc":
		if m.mode == browse {
			return back()
		}

		m.reset()

		return nil
	case "enter":
		return m.accept()
	}

	if m.mode == rename {
		return m.editTitle(key)
	}

	if m.mode == confirmDelete {
		return nil
	}

	switch key.String() {
	case "n":
		return open("")
	case "up", "k":
		return m.move(-1)
	case "down", "j":
		return m.move(1)
	case "pgup":
		return m.move(-m.pageSize())
	case "pgdown":
		return m.move(m.pageSize())
	case "r", "d":
		if m.loading || len(m.sessions) == 0 {
			return nil
		}

		m.reset()

		session := m.sessions[m.selected]
		if key.String() == "r" {
			m.mode = rename
			m.input.SetValue(storedTitle(session))
			m.input.CursorEnd()

			return m.input.Focus()
		}

		if session.ID == m.currentID {
			m.err = errCurrentSession

			return nil
		}

		m.mode = confirmDelete
	}

	return nil
}

func (m *Model) accept() tea.Cmd {
	if len(m.sessions) == 0 || m.loading {
		return nil
	}

	session := m.sessions[m.selected]
	switch m.mode {
	case rename:
		title := client.SessionTitle(m.input.Value())
		if title == "" {
			m.err = errEmptyTitle

			return nil
		}

		m.saving = true

		return m.renameSession(session.ID, title)
	case confirmDelete:
		m.saving = true

		return m.deleteSession(session.ID)
	}

	if session.ID == m.currentID {
		return back()
	}

	return open(session.ID)
}
