package session

import "charm.land/lipgloss/v2"

const (
	pagePaddingHorizontal  = 2
	headerMarginBottom     = 1
	transcriptMarginBottom = 1
)

var (
	pageStyle = lipgloss.NewStyle().
			PaddingLeft(pagePaddingHorizontal).
			PaddingRight(pagePaddingHorizontal)
	transcriptAreaStyle = lipgloss.NewStyle().MarginBottom(transcriptMarginBottom)
)
