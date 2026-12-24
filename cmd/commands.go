package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/vitaliipsl/crappy/internal/api"
	"github.com/vitaliipsl/crappy/internal/client/tui"
	"github.com/vitaliipsl/crappy/internal/daemon"
	"github.com/vitaliipsl/crappy/internal/settings"
)

const (
	commandStatus         = "status"
	commandStop           = "stop"
	commandServe          = "--serve"
	commandProviderLogin  = "provider login"
	commandProviderLogout = "provider logout"
	commandMCPLogin       = "mcp login"

	loginTimeout = 5 * time.Minute

	usage = `usage: crappy [status|stop]
       crappy provider login <id>
       crappy provider logout <id>
       crappy mcp login <server>`
)

func run(ctx context.Context, args []string) error {
	command, target, err := parseCommand(args)
	if err != nil {
		return err
	}

	settingsPath, err := settings.Path()
	if err != nil {
		return err
	}

	settings, err := settings.LoadFile(settingsPath)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	switch command {
	case commandProviderLogin:
		return loginProvider(ctx, settings, target, os.Stdout)
	case commandProviderLogout:
		return logoutProvider(ctx, settings, target, os.Stdout)
	case commandMCPLogin:
		return loginMCPServer(ctx, settings.MCP, target, os.Stdout)
	}

	directory := daemonDirectory(settingsPath)
	if command == commandServe {
		return serve(ctx, settings, directory)
	}

	manager, err := backgroundManager(directory, settingsPath)
	if err != nil {
		return err
	}

	switch command {
	case commandStatus:
		return showStatus(ctx, manager, os.Stdout)
	case commandStop:
		return stopDaemon(ctx, manager, os.Stdout)
	default:
		return openTerminal(ctx, manager, settings.TUI, os.Stdout)
	}
}

func parseCommand(args []string) (string, string, error) {
	switch len(args) {
	case 0:
		return "", "", nil
	case 1:
		switch args[0] {
		case commandStatus, commandStop, commandServe:
			return args[0], "", nil
		}
	case 3:
		command := args[0] + " " + args[1]
		switch command {
		case commandProviderLogin, commandProviderLogout, commandMCPLogin:
			return command, args[2], nil
		}
	}

	return "", "", errors.New(usage)
}

func openTerminal(ctx context.Context, manager *daemon.Manager, config tui.Config, output io.Writer) error {
	if err := manager.Ensure(ctx); err != nil {
		return err
	}

	directory, err := os.Getwd()
	if err != nil {
		return err
	}

	client, err := api.Connect(ctx, manager.SocketPath(),
		api.WithScope(api.SubscribedSessions),
		api.WithDirectory(directory),
	)
	if err != nil {
		return err
	}

	defer client.Close()

	if err := tui.Run(ctx, client, directory, config); err != nil {
		return err
	}

	_, err = fmt.Fprintln(output, "Disconnected. Crappy continues running. Run crappy to return.")

	return err
}

func showStatus(ctx context.Context, manager *daemon.Manager, output io.Writer) error {
	status, err := manager.Status(ctx)
	if err != nil {
		return err
	}

	if status.PID == 0 {
		_, err = fmt.Fprintln(output, "Stopped")
	} else {
		_, err = fmt.Fprintf(output, "Running (PID %d)\n", status.PID)
	}

	return err
}

func stopDaemon(ctx context.Context, manager *daemon.Manager, output io.Writer) error {
	if err := manager.Stop(ctx); err != nil {
		return err
	}

	_, err := fmt.Fprintln(output, "Crappy stopped. Interrupted work and queued messages are preserved.")

	return err
}
