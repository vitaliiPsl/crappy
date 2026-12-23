package transcript

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/vitaliipsl/crappy/harness/compaction"
)

const (
	compactionLabel = "Context compacted"
	compactionRule  = "─"
)

func renderCompaction(generated compaction.Compaction, width int) string {
	label := fmt.Sprintf(
		"%s · %s → %s tokens · %s",
		compactionLabel,
		tokensLabel(generated.TokensBefore),
		tokensLabel(generated.TokensAfter),
		retainedLabel(len(generated.Retained)),
	)

	width = max(width-assistantStyle.GetHorizontalFrameSize(), 1)
	label = " " + label + " "

	fill := max(width-lipgloss.Width(label), 0)
	left := fill / 2

	divider := strings.Repeat(compactionRule, left) + label + strings.Repeat(compactionRule, fill-left)

	return assistantStyle.Render(compactionStyle.Render(divider))
}

func retainedLabel(retained int) string {
	if retained == 1 {
		return "kept 1 message"
	}

	return fmt.Sprintf("kept %d messages", retained)
}

func tokensLabel(tokens int) string {
	if tokens >= 1000 {
		return fmt.Sprintf("%.1fk", float64(tokens)/1000)
	}

	return fmt.Sprintf("%d", tokens)
}
