package render

import (
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/client/tui/components/report"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

const toolDetailLimit = 120

type Plain struct {
	theme     *theme.Theme
	assistant lipgloss.Style
	user      lipgloss.Style
	tool      lipgloss.Style
}

func NewPlain(palette *theme.Theme) *Plain {
	return &Plain{
		theme:     palette,
		assistant: lipgloss.NewStyle().Padding(0, 1),
		user:      palette.Text.Background(palette.Surface.GetBackground()).Padding(1),
		tool: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			PaddingLeft(1),
	}
}

func (r *Plain) Message(message kit.Message, width int) string {
	style := r.assistant
	if message.Role == kit.RoleUser {
		style = r.user
	}

	return r.contents(message.Content, width, style, r.Content)
}

func (r *Plain) Stream(content []kit.Content, width int) string {
	return r.contents(content, width, r.assistant, r.Content)
}

func (r *Plain) Content(part kit.Content, width int) string {
	switch part.Type {
	case kit.ContentTypeText:
		if part.Text != nil {
			return r.Text(part.Text.Text, width)
		}
	case kit.ContentTypeToolCall:
		if part.ToolCall != nil {
			return r.ToolCall(*part.ToolCall, width)
		}
	case kit.ContentTypeToolResult:
		if part.ToolResult != nil {
			return r.ToolResult(*part.ToolResult, width)
		}
	case kit.ContentTypeThinking:
		if part.Thinking != nil {
			return r.Thinking(part.Thinking.Text)
		}
	case kit.ContentTypeImage:
		if part.Image != nil {
			return r.Image(*part.Image)
		}
	case kit.ContentTypeAudio:
		if part.Audio != nil {
			return r.Audio(*part.Audio)
		}
	case kit.ContentTypeResource:
		if part.Resource != nil {
			return r.Resource(*part.Resource)
		}
	}

	return ""
}

func (r *Plain) Text(text string, _ int) string {
	return cleanText(text)
}

func (r *Plain) Thinking(text string) string {
	count := utf8.RuneCountInString(text)
	if count == 0 {
		return ""
	}

	label := fmt.Sprintf("Thinking · %d chars", count)
	if count >= 1000 {
		label = fmt.Sprintf("Thinking · %.1fk chars", float64(count)/1000)
	}

	return r.theme.Muted.Italic(true).Render(label)
}

func (r *Plain) ToolCall(call kit.ToolCall, width int) string {
	return r.toolView(call, r.theme.Warning, "", width)
}

func (r *Plain) ToolResult(result kit.ToolResult, width int) string {
	status := r.theme.Success
	if result.Error != "" {
		status = r.theme.Error
	}

	return r.toolView(result.Call, status, result.Error, width)
}

func (r *Plain) ToolActivity(call kit.ToolCall) string {
	return "Running " + compactToolDetail(call.Name)
}

func (r *Plain) Update(message string) report.Output {
	content := r.theme.Primary.Bold(true).Render("Update") + "  " + cleanText(message)

	return func(width int) string {
		return r.assistant.Width(width).Render(content)
	}
}

func (r *Plain) Image(image kit.Image) string {
	return r.media("image", image.MIMEType, image.URI)
}

func (r *Plain) Audio(audio kit.Audio) string {
	return r.media("audio", audio.MIMEType, audio.URI)
}

func (r *Plain) Resource(resource kit.Resource) string {
	label := cmp.Or(resource.Title, resource.Name, resource.URI)

	return r.media("resource", resource.MIMEType, label)
}

func (r *Plain) Command(name string, output report.Output) report.Output {
	name = cleanText(name)

	return func(width int) string {
		available := max(width-r.assistant.GetHorizontalFrameSize(), 1)
		title := r.theme.Primary.Bold(true).Render(ansi.Hardwrap("/"+name, available, false))
		content := ansi.Hardwrap(output(available), available, false)

		return r.assistant.Width(width).Render(title + "\n" + content)
	}
}

func (r *Plain) Compaction(generated compaction.Compaction) report.Output {
	label := fmt.Sprintf(" Context compacted · %s → %s tokens · kept %s ",
		report.Tokens(int64(generated.TokensBefore)),
		report.Tokens(int64(generated.TokensAfter)),
		report.Count(len(generated.Retained), "message"),
	)

	return func(width int) string {
		available := max(width-r.assistant.GetHorizontalFrameSize(), 1)
		fill := max(available-lipgloss.Width(label), 0)
		left := fill / 2
		divider := strings.Repeat("─", left) + label + strings.Repeat("─", fill-left)

		return r.assistant.Render(r.theme.Muted.Render(divider))
	}
}

func (r *Plain) Outcome(record execution.Record, reason kit.FinishReason, elapsed time.Duration) string {
	var (
		label string
		style lipgloss.Style
	)

	switch record.Status {
	case execution.Completed:
		label, style = "Completed", r.theme.Subtle
	case execution.Cancelled:
		label, style = "Cancelled", r.theme.Warning
	case execution.Failed:
		label, style = "Failed", r.theme.Error
		if reason != "" && reason != kit.FinishReasonStop {
			label, style = "Incomplete", r.theme.Warning
		}
	default:
		return ""
	}

	if elapsed > 0 {
		label += " · " + report.Duration(elapsed)
	}

	if detail := strings.Join(strings.Fields(cleanText(record.Error)), " "); detail != "" {
		label += " · " + detail
	}

	return r.assistant.Render(style.Render(label))
}

func (r *Plain) Empty(width, height int) string {
	content := lipgloss.JoinVertical(
		lipgloss.Center,
		r.theme.Primary.Bold(true).Render("CRAPPY"),
		"",
		r.theme.Subtle.Render("What are we working on?"),
	)

	padding := max((height-lipgloss.Height(content)-4)/2, 0)

	return strings.Repeat("\n", padding) +
		lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Render(content)
}

func (r *Plain) contents(content []kit.Content, width int, style lipgloss.Style, render func(kit.Content, int) string) string {
	available := max(width-style.GetHorizontalFrameSize(), 1)
	parts := make([]string, 0, len(content))

	for _, part := range content {
		if text := render(part, available); text != "" {
			parts = append(parts, text)
		}
	}

	if len(parts) == 0 {
		return ""
	}

	return style.Width(width).Render(strings.Join(parts, "\n"))
}

func (r *Plain) toolView(call kit.ToolCall, status lipgloss.Style, failure string, width int) string {
	content := r.theme.Text.Bold(true).Render(compactToolDetail(call.Name))
	if primary := toolPrimaryArgument(call.Arguments); primary != "" {
		content += "  " + r.theme.Subtle.Render(primary)
	}

	if description := toolStringArgument(call.Arguments, "description"); description != "" {
		content += "\n" + r.theme.Subtle.Render(description)
	}

	if failure != "" {
		content += "\n" + r.theme.Subtle.Render(compactToolDetail(failure))
	}

	return r.tool.BorderForeground(status.GetForeground()).Width(width).Render(content)
}

func (r *Plain) media(kind, mimeType, detail string) string {
	var values []string
	for _, value := range []string{mimeType, detail} {
		if text := cleanText(value); text != "" {
			values = append(values, text)
		}
	}

	label := kind
	if len(values) > 0 {
		label += ": " + strings.Join(values, ", ")
	}

	return r.theme.Subtle.Render("[" + label + "]")
}

func toolPrimaryArgument(arguments map[string]any) string {
	for _, name := range []string{"command", "path", "url", "query", "question", "text", "id"} {
		if value := toolStringArgument(arguments, name); value != "" {
			return value
		}
	}

	return ""
}

func toolStringArgument(arguments map[string]any, name string) string {
	value, ok := arguments[name].(string)
	if !ok {
		return ""
	}

	return compactToolDetail(value)
}

func compactToolDetail(value string) string {
	value = strings.Join(strings.Fields(cleanText(value)), " ")
	runes := []rune(value)

	if len(runes) <= toolDetailLimit {
		return value
	}

	return string(runes[:toolDetailLimit]) + "..."
}

func cleanText(text string) string {
	return strings.Map(func(r rune) rune {
		if terminalControl(r) {
			return -1
		}

		return r
	}, ansi.Strip(text))
}

func terminalControl(r rune) bool {
	return r != '\n' && r != '\t' && unicode.IsControl(r)
}
