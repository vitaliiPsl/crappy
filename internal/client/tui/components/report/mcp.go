package report

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/service"
)

func MCP(palette *theme.Theme, servers []service.MCPServer) string {
	if len(servers) == 0 {
		return palette.Subtle.Render("No MCP servers configured. Add them under mcp.servers in settings.")
	}

	nameWidth, statusWidth := 0, 0
	for _, server := range servers {
		status, _, _ := mcpStatus(palette, server)
		nameWidth = max(nameWidth, ansi.StringWidth(ansi.Strip(server.Name)))
		statusWidth = max(statusWidth, len(status))
	}

	lines := []string{palette.Primary.Bold(true).Render("MCP servers"), ""}
	for _, server := range servers {
		name := ansi.Strip(server.Name)
		status, detail, style := mcpStatus(palette, server)

		line := palette.Text.Bold(true).Render(name+strings.Repeat(" ", nameWidth-ansi.StringWidth(name))) + "  " +
			style.Render(fmt.Sprintf("%-*s", statusWidth, status))
		if detail != "" {
			line += "  " + palette.Muted.Render(detail)
		}

		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func mcpStatus(palette *theme.Theme, server service.MCPServer) (string, string, lipgloss.Style) {
	switch server.Status {
	case service.MCPServerConnected:
		return "connected", Count(server.Tools, "tool"), palette.Success
	case service.MCPServerAuthorizationRequired:
		return "needs login", "run: crappy mcp login " + ansi.Strip(server.Name), palette.Warning
	case service.MCPServerUnavailable:
		return "unavailable", strings.Join(strings.Fields(ansi.Strip(server.Error)), " "), palette.Error
	default:
		return "connecting", "", palette.Muted
	}
}
