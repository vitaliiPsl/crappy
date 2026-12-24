package render

import (
	"fmt"
	"html"
	"image/color"
	"strings"

	"charm.land/glamour/v2"
	styles "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

type Markdown struct {
	*Plain
	style styles.StyleConfig
}

func NewMarkdown(palette *theme.Theme) *Markdown {
	return &Markdown{
		Plain: NewPlain(palette),
		style: markdownStyle(palette),
	}
}

func (r *Markdown) Message(message kit.Message, width int) string {
	if message.Role != kit.RoleModel {
		return r.Plain.Message(message, width)
	}

	return r.contents(message.Content, width, r.assistant, r.Content)
}

func (r *Markdown) Content(part kit.Content, width int) string {
	if part.Type == kit.ContentTypeText && part.Text != nil {
		return r.Text(part.Text.Text, width)
	}

	return r.Plain.Content(part, width)
}

func (r *Markdown) Text(text string, width int) string {
	text = cleanText(text)
	if strings.IndexFunc(html.UnescapeString(text), terminalControl) >= 0 {
		return text
	}

	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(r.style),
		glamour.WithWordWrap(max(width, 1)),
		glamour.WithPreservedNewLines(),
	)
	if err != nil {
		return text
	}

	rendered, err := renderer.Render(text)
	if err != nil {
		return text
	}

	lines := strings.Split(rendered, "\n")
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[0])) == "" {
		lines = lines[1:]
	}

	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}

	if len(lines) == 0 {
		return text
	}

	return strings.Join(lines, "\n")
}

func markdownStyle(palette *theme.Theme) styles.StyleConfig {
	primary := hexColor(palette.Primary.GetForeground())

	var style styles.StyleConfig

	style.Heading.Bold = new(true)
	style.Heading.Color = primary
	style.Heading.BlockSuffix = "\n"
	style.Strong.Bold = new(true)
	style.Emph.Italic = new(true)
	style.Strikethrough.CrossedOut = new(true)
	style.List.LevelIndent = 2
	style.Item.BlockPrefix = "• "
	style.Enumeration.BlockPrefix = ". "
	style.Task.Ticked = "[✓] "
	style.Task.Unticked = "[ ] "
	style.BlockQuote.Indent = new(uint(1))
	style.BlockQuote.IndentToken = new("│ ")
	style.HorizontalRule.Format = "\n────────\n"
	style.Link.Color = primary
	style.Link.Underline = new(true)
	style.LinkText.Bold = new(true)
	style.Code.Color = hexColor(palette.Success.GetForeground())
	style.CodeBlock.Indent = new(uint(2))
	style.CodeBlock.Theme = palette.CodeTheme

	return style
}

func hexColor(value color.Color) *string {
	r, g, b, _ := value.RGBA()

	return new(fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8))
}
