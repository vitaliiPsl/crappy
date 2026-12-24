package report

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/service"
)

const contextWidth = 56

type contextCategory struct {
	label  string
	tokens int
	count  string
	style  lipgloss.Style
	fill   string
}

type contextItem struct {
	label  string
	tokens int
	count  int
}

type contextColumns struct {
	theme      *theme.Theme
	tokenEnd   int
	shareWidth int
	countWidth int
}

func Context(palette *theme.Theme, data service.ContextReport) Output {
	categories := []contextCategory{
		{"Conversation", data.MessageTokens(), Count(len(data.Messages), "message"), palette.Primary.Bold(true), "█"},
		{"Tools", data.ToolTokens(), Count(len(data.Tools), "tool"), palette.Success.Bold(true), "▓"},
		{"Instructions", data.InstructionTokens(), Count(len(data.Instructions), "source"), palette.Warning.Bold(true), "▒"},
	}

	total := 0
	for _, category := range categories {
		total += category.tokens
	}

	instructions := make([]contextItem, 0, len(data.Instructions))
	for _, source := range data.Instructions {
		instructions = append(instructions, contextItem{label: cmp.Or(source.Source, "Core"), tokens: source.Tokens})
	}

	tools := groupTools(data.Tools)

	return func(width int) string {
		width = min(contextWidth, max(1, width))
		columns := columnsForWidth(palette, width)
		lines := []string{
			contextHeader(palette, total, width),
			contextBar(palette, categories, total, width),
			"",
		}

		for _, category := range categories {
			lines = append(lines, columns.category(category, total))
		}

		lines = columns.appendDetails(lines, "Instructions", instructions)
		lines = columns.appendDetails(lines, "Initial tools", tools)

		return strings.Join(lines, "\n")
	}
}

func contextHeader(palette *theme.Theme, total, width int) string {
	value := Tokens(int64(total)) + " tokens"

	padding := width - len("Context") - len(value)
	if padding < 2 {
		return palette.Text.Bold(true).Render(ansi.Truncate(value, width, "…"))
	}

	return palette.Text.Bold(true).Render("Context") + strings.Repeat(" ", padding) + palette.Subtle.Render(value)
}

func contextBar(palette *theme.Theme, categories []contextCategory, total, width int) string {
	if total == 0 {
		return palette.Muted.Render(strings.Repeat("─", width))
	}

	var bar strings.Builder

	tokens, used := 0, 0
	for _, category := range categories {
		tokens += category.tokens
		end := fraction(tokens, total, width)
		bar.WriteString(category.style.Render(strings.Repeat(category.fill, end-used)))
		used = end
	}

	return bar.String()
}

func fraction(tokens, total, scale int) int {
	if total == 0 {
		return 0
	}

	return (tokens*scale + total/2) / total
}

func columnsForWidth(palette *theme.Theme, width int) contextColumns {
	columns := contextColumns{theme: palette}

	if width >= 26 {
		columns.shareWidth = 6
	}

	if width >= 42 {
		columns.countWidth = 14
	}

	columns.tokenEnd = width - columns.shareWidth - columns.countWidth

	return columns
}

func (c contextColumns) category(category contextCategory, total int) string {
	line := c.row(category.label, category.tokens, category.style, c.theme.Text.Bold(true))
	if c.shareWidth > 0 {
		percent := fraction(category.tokens, total, 100)
		line += c.theme.Subtle.Render(fmt.Sprintf("%*d%%", c.shareWidth-1, percent))
	}

	if c.countWidth > 0 {
		line += c.theme.Muted.Render(fmt.Sprintf("%*s", c.countWidth, category.count))
	}

	return line
}

func (c contextColumns) appendDetails(lines []string, title string, items []contextItem) []string {
	if len(items) == 0 {
		return lines
	}

	lines = append(lines, "", c.theme.Text.Bold(true).Render(ansi.Truncate(title, c.tokenEnd, "…")))
	for _, item := range items {
		label := strings.Join(strings.Fields(ansi.Strip(item.label)), " ")

		line := c.row("  "+label, item.tokens, c.theme.Subtle, c.theme.Subtle)
		if c.countWidth > 0 && item.count > 0 {
			line += c.theme.Muted.Render(fmt.Sprintf("%*s", c.shareWidth+c.countWidth, Count(item.count, "tool")))
		}

		lines = append(lines, line)
	}

	return lines
}

func (c contextColumns) row(label string, tokens int, labelStyle, tokenStyle lipgloss.Style) string {
	value := Tokens(int64(tokens))

	available := c.tokenEnd - len(value) - 2
	if available < 1 {
		return tokenStyle.Render(ansi.Truncate(value, c.tokenEnd, "…"))
	}

	if ansi.StringWidth(label) > available && strings.Contains(label, "/") {
		label = "  " + filepath.Base(label)
	}

	label = ansi.Truncate(label, available, "…")
	padding := strings.Repeat(" ", c.tokenEnd-ansi.StringWidth(label)-len(value))

	return labelStyle.Render(label) + padding + tokenStyle.Render(value)
}

func groupTools(tools []service.ContextTool) []contextItem {
	var groups []contextItem

	servers := make(map[string]int)

	for _, tool := range tools {
		server, ok := mcpServer(tool.Name)
		if !ok {
			groups = append(groups, contextItem{label: tool.Name, tokens: tool.Tokens})

			continue
		}

		index, seen := servers[server]
		if !seen {
			index = len(groups)
			servers[server] = index
			groups = append(groups, contextItem{label: "MCP " + server})
		}

		groups[index].tokens += tool.Tokens
		groups[index].count++
	}

	slices.SortStableFunc(groups, func(a, b contextItem) int {
		return cmp.Compare(b.tokens, a.tokens)
	})

	return groups
}

func mcpServer(tool string) (string, bool) {
	name, found := strings.CutPrefix(tool, "mcp__")
	if !found {
		return "", false
	}

	server, _, found := strings.Cut(name, "__")

	return server, found
}
