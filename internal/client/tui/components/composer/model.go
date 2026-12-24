package composer

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/commands"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

const (
	composerPrompt      = "> "
	composerPlaceholder = "Type a message or / for commands"
	composerMinHeight   = 1
	composerMaxHeight   = 8
	composerPaddingX    = 1
	composerPaddingY    = 1
	// Bubbles silently truncates pasted text beyond this many logical lines.
	maxInputLines = 10000
)

type Submit struct {
	Text string
}

type CommandMatcher func(prefix string) []commands.Command

type Model struct {
	theme   *theme.Theme
	input   textarea.Model
	width   int
	height  int
	match   CommandMatcher
	menu    menu
	history history
	warning string
}

func New(palette *theme.Theme, match CommandMatcher) Model {
	input := textarea.New()
	input.Prompt = composerPrompt
	input.Placeholder = composerPlaceholder
	input.ShowLineNumbers = false
	input.DynamicHeight = true
	input.MinHeight = composerMinHeight
	input.MaxHeight = composerMaxHeight
	input.SetPromptFunc(len(composerPrompt), func(info textarea.PromptInfo) string {
		if info.LineNumber == 0 {
			return composerPrompt
		}

		return ""
	})
	input.SetStyles(palette.Editor(input.Styles()))

	return Model{theme: palette, input: input, match: match, height: composerMaxHeight}
}

func (m *Model) Init() tea.Cmd {
	return m.Focus()
}

func (m *Model) Focus() tea.Cmd {
	return m.input.Focus()
}

func (m *Model) Blur() {
	m.input.Blur()
}

func (m *Model) Value() string {
	return m.input.Value()
}

func (m *Model) Suggesting() bool {
	return m.input.Focused() && len(m.menu.items) > 0
}

func (m *Model) Update(message tea.Msg) tea.Cmd {
	if !m.input.Focused() {
		return nil
	}

	switch msg := message.(type) {
	case tea.PasteMsg:
		if m.input.LineCount()+strings.Count(msg.Content, "\n") > maxInputLines {
			m.warning = "Paste rejected · input exceeds 10,000 lines"
			m.menu = menu{}

			return nil
		}
	case tea.KeyPressMsg:
		m.warning = ""

		if m.Suggesting() {
			return m.updateMenu(msg)
		}

		switch msg.String() {
		case "enter":
			return m.submit()
		case "up", "down":
			if m.browseHistory(msg.String()) {
				return nil
			}
		}
	}

	return m.edit(message)
}

func (m *Model) SetSize(width, height int) {
	width, height = max(width, 1), max(height-2*composerPaddingY, 1)

	inputHeight := min(height, composerMaxHeight)
	if m.Suggesting() || m.warning != "" {
		inputHeight = min(inputHeight, max(1, height-1))
	}

	if width == m.width && height == m.height && inputHeight == m.input.MaxHeight {
		return
	}

	m.width, m.height = width, height
	m.input.MaxHeight = inputHeight
	m.input.SetWidth(max(m.width-composerPaddingX*2, 1))
}

func (m *Model) Accepted(text string) {
	m.history.add(text)

	if strings.TrimSpace(m.Value()) == text {
		m.Reset()
	}
}

func (m *Model) Reset() {
	m.input.Reset()
	m.menu = menu{}
	m.history.reset()
	m.warning = ""
}

func (m *Model) edit(message tea.Msg) tea.Cmd {
	if key, ok := message.(tea.KeyPressMsg); ok && key.String() == "shift+enter" {
		m.input.InsertRune('\n')
		m.menu = menu{}

		return nil
	}

	before := m.Value()

	var command tea.Cmd

	m.input, command = m.input.Update(message)
	if text := m.Value(); text != before {
		m.menu = menu{items: m.suggestions(text)}
		m.warning = ""
	}

	return command
}

func (m *Model) submit() tea.Cmd {
	text := strings.TrimSpace(m.Value())
	if text == "" {
		return nil
	}

	return func() tea.Msg { return Submit{Text: text} }
}
