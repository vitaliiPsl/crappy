package api

import (
	"context"
	"fmt"
	"os"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/internal/clients"
)

const (
	AllSessions        = clients.AllSessions
	SubscribedSessions = clients.SubscribedSessions
)

type connectOptions struct {
	scope     clients.Scope
	directory string
}

type Option func(*connectOptions)

func WithScope(scope clients.Scope) Option {
	return func(o *connectOptions) { o.scope = scope }
}

func WithDirectory(directory string) Option {
	return func(o *connectOptions) { o.directory = directory }
}

type Client struct {
	transport *transport
	stream    *Subscription

	Sessions     *SessionsClient
	Executions   *ExecutionsClient
	Interactions *InteractionsClient
	Schedules    *SchedulesClient
	Context      *ContextClient
	Usage        *UsageClient
	Model        *ModelClient
	MCP          *MCPClient
}

func Connect(ctx context.Context, socketPath string, options ...Option) (*Client, error) {
	config := connectOptions{scope: AllSessions}
	for _, option := range options {
		option(&config)
	}

	if config.directory == "" {
		directory, err := os.Getwd()
		if err != nil {
			return nil, err
		}

		config.directory = directory
	}

	conn := newTransport(socketPath)

	stream, err := conn.connect(ctx, config.scope)
	if err != nil {
		conn.close()

		return nil, fmt.Errorf("connect to assistant: %w", err)
	}

	return &Client{
		transport:    conn,
		stream:       stream,
		Sessions:     &SessionsClient{transport: conn, directory: config.directory, stream: stream},
		Executions:   &ExecutionsClient{transport: conn},
		Interactions: &InteractionsClient{transport: conn},
		Schedules:    &SchedulesClient{transport: conn},
		Context:      &ContextClient{transport: conn},
		Usage:        &UsageClient{transport: conn},
		Model:        &ModelClient{transport: conn},
		MCP:          &MCPClient{transport: conn},
	}, nil
}

func (c *Client) Events() <-chan event.Event {
	return c.stream.Events()
}

func (c *Client) Err() error {
	return c.stream.Err()
}

func (c *Client) Close() {
	c.stream.Close()
	c.transport.close()
}
