package main

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/vitaliipsl/crappy/internal/client/cli"
	"github.com/vitaliipsl/crappy/internal/mcp"
	mcpoauth "github.com/vitaliipsl/crappy/internal/mcp/oauth"
	"github.com/vitaliipsl/crappy/internal/oauth"
)

func loginMCPServer(ctx context.Context, config mcp.Config, name string, output io.Writer) error {
	index := slices.IndexFunc(config.Servers, func(server mcp.ServerConfig) bool { return server.Name == name })
	if index < 0 {
		return fmt.Errorf("MCP server %q is not configured", name)
	}

	callback, err := oauth.NewCallback(0, "/callback", cli.BrowserOpener(name, output))
	if err != nil {
		return err
	}

	defer func() { _ = callback.Close() }()

	config.Servers = []mcp.ServerConfig{config.Servers[index]}
	config.ConnectTimeout = loginTimeout

	authorizer := mcpoauth.NewAuthorizer(config.CredentialsPath, mcpoauth.WithCallback(callback))

	manager, err := mcp.NewManager(config, authorizer)
	if err != nil {
		return fmt.Errorf("create MCP manager: %w", err)
	}

	defer func() { _ = manager.Shutdown(ctx) }()

	if err := manager.Refresh(ctx); err != nil {
		return fmt.Errorf("connect to MCP server %q: %w", name, err)
	}

	_, err = fmt.Fprintf(output, "Connected to %s with %d tools. A running crappy picks it up within %s.\n",
		name, len(manager.Servers()[0].Tools), config.PollInterval)

	return err
}
