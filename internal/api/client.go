package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/vitaliipsl/crappy/harness"
)

type transport struct {
	http *http.Client
}

type Client struct {
	*transport

	Sessions     *SessionsClient
	Executions   *ExecutionsClient
	Interactions *InteractionsClient
	Schedules    *SchedulesClient
	Context      *ContextClient
	Usage        *UsageClient
	Model        *ModelClient
	MCP          *MCPClient
}

func NewClient(socketPath, directory string) *Client {
	httpTransport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
		},
		IdleConnTimeout: 90 * time.Second,
	}

	conn := &transport{http: &http.Client{Transport: httpTransport}}

	return &Client{
		transport:    conn,
		Sessions:     &SessionsClient{transport: conn, directory: directory},
		Executions:   &ExecutionsClient{transport: conn},
		Interactions: &InteractionsClient{transport: conn},
		Schedules:    &SchedulesClient{transport: conn},
		Context:      &ContextClient{transport: conn},
		Usage:        &UsageClient{transport: conn},
		Model:        &ModelClient{transport: conn},
		MCP:          &MCPClient{transport: conn},
	}
}

func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

func (c *Client) Health(ctx context.Context) (Health, error) {
	var value Health

	err := c.call(ctx, "GET", "/health", nil, &value)

	return value, err
}

func (c *Client) Stop(ctx context.Context) error {
	return c.call(ctx, "POST", "/stop", nil, nil)
}

func (c *transport) session(ctx context.Context, id, method, suffix string, input, output any) error {
	if id == "" {
		return harness.ErrSessionRequired
	}

	return c.call(ctx, method, "/sessions/"+url.PathEscape(id)+suffix, input, output)
}

func (c *transport) call(ctx context.Context, method, path string, input, output any) error {
	response, err := c.request(ctx, method, path, input)
	if err != nil {
		return err
	}

	defer func() { _ = response.Body.Close() }()

	if output == nil {
		_, err = io.Copy(io.Discard, response.Body)

		return err
	}

	return json.NewDecoder(response.Body).Decode(output)
}

func (c *transport) request(ctx context.Context, method, path string, input any) (*http.Response, error) {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}

		body = bytes.NewReader(data)
	}

	request, err := http.NewRequestWithContext(ctx, method, "http://crappy"+path, body)
	if err != nil {
		return nil, err
	}

	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}

	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer func() { _ = response.Body.Close() }()

	var remote ResponseError
	if json.NewDecoder(response.Body).Decode(&remote) == nil && remote.Message != "" {
		return nil, &remote
	}

	return nil, fmt.Errorf("assistant returned %s", response.Status)
}
