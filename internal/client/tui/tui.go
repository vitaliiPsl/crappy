package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/api"
	"github.com/vitaliipsl/crappy/internal/client/tui/navigation"
	"github.com/vitaliipsl/crappy/internal/client/tui/routes"
	sessionscreen "github.com/vitaliipsl/crappy/internal/client/tui/screens/session"
	sessionsscreen "github.com/vitaliipsl/crappy/internal/client/tui/screens/sessions"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
	"github.com/vitaliipsl/crappy/internal/workdir"
)

func Run(ctx context.Context, client *api.Client, directory string, config Config) error {
	sessions, err := client.Sessions.List(ctx)
	if err != nil {
		return err
	}

	sessionID, err := initialSession(sessions, directory)
	if err != nil {
		return err
	}

	services := sessionscreen.Services{
		Sessions:       client.Sessions,
		Executions:     client.Executions,
		Respond:        client.Interactions.Respond,
		GetModel:       client.Model.Get,
		GetContext:     client.Context.Get,
		ListMCPServers: client.MCP.ListServers,
	}

	palette := theme.New(config.Theme, config.Colors)
	root := newModel(
		palette,
		client.Events(),
		routes.Session(sessionID),
		map[navigation.RouteName]navigation.Factory{
			routes.SessionName: func(route navigation.Route) tea.Model {
				return sessionscreen.New(
					ctx,
					services,
					route.Param(routes.ParamSessionID),
					sessionscreen.WithTheme(palette),
					sessionscreen.WithRendering(config.Rendering),
				)
			},
			routes.SessionsName: func(route navigation.Route) tea.Model {
				return sessionsscreen.New(
					ctx,
					sessionsscreen.Services{
						Sessions:        client.Sessions,
						GetInteractions: client.Interactions.Get,
					},
					route.Param(routes.ParamSessionID),
					palette,
				)
			},
		},
	)

	_, err = tea.NewProgram(root, tea.WithContext(ctx)).Run()

	return err
}

func initialSession(sessions []state.Record, directory string) (string, error) {
	for _, record := range sessions {
		value, found := record.Values[workdir.StateKey]
		if !found {
			continue
		}

		var saved string
		if err := json.Unmarshal(value, &saved); err != nil {
			return "", fmt.Errorf("read session %s working directory: %w", record.ID, err)
		}

		if saved == filepath.Clean(directory) {
			return record.ID, nil
		}
	}

	return "", nil
}
