package sessions

import (
	"charm.land/lipgloss/v2"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

var (
	pageStyle     = lipgloss.NewStyle().Padding(0, 2)
	headingStyle  = lipgloss.NewStyle().Foreground(theme.Default.Primary).Bold(true)
	selectedStyle = headingStyle
	sessionStyle  = lipgloss.NewStyle().Foreground(theme.Default.Text)
	messageStyle  = lipgloss.NewStyle().Foreground(theme.Default.Subtle)
	detailStyle   = lipgloss.NewStyle().Foreground(theme.Default.Muted)
	warningStyle  = lipgloss.NewStyle().Foreground(theme.Default.Warning)
	errorStyle    = lipgloss.NewStyle().Foreground(theme.Default.Error)
)
