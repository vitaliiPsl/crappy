package transcript

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/internal/client/tui/components/report"
)

type commandOutput struct {
	name     string
	content  report.Output
	width    int
	rendered string
}

func newCommandOutput(name string, content report.Output) *commandOutput {
	return &commandOutput{name: name, content: content}
}

func (c *commandOutput) render(width int) string {
	if c.width == width && c.rendered != "" {
		return c.rendered
	}

	contentWidth := max(width-assistantStyle.GetHorizontalFrameSize(), 1)
	title := commandStyle.Render(ansi.Hardwrap("/"+ansi.Strip(c.name), contentWidth, false))
	content := ansi.Hardwrap(c.content(contentWidth), contentWidth, false)

	c.width = width
	c.rendered = assistantStyle.Width(max(width, 1)).Render(title + "\n" + content)

	return c.rendered
}
