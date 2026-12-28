package render

import (
	"time"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/report"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

type Renderer interface {
	Message(message kit.Message, width int) string
	Stream(content []kit.Content, width int) string
	ToolActivity(call kit.ToolCall) string
	Update(message string) report.Output
	Command(name string, output report.Output) report.Output
	Compaction(generated compaction.Compaction) report.Output
	Outcome(record execution.Record, reason kit.FinishReason, elapsed time.Duration) string
	Empty(width, height int) string
}

func New(palette *theme.Theme, format string) Renderer {
	if format == "plain" {
		return NewPlain(palette)
	}

	return NewMarkdown(palette)
}
