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
	"github.com/vitaliipsl/crappy/internal/clients"
)

type transport struct {
	http         *http.Client
	clientID     string
	disconnected <-chan struct{}
}

func newTransport(socketPath string) *transport {
	httpTransport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
		},
		IdleConnTimeout: 90 * time.Second,
	}

	return &transport{http: &http.Client{Transport: httpTransport}}
}

func (t *transport) close() {
	t.http.CloseIdleConnections()
}

func (t *transport) session(ctx context.Context, id, method, suffix string, input, output any) error {
	if id == "" {
		return harness.ErrSessionRequired
	}

	return t.call(ctx, method, "/sessions/"+url.PathEscape(id)+suffix, input, output)
}

func (t *transport) call(ctx context.Context, method, path string, input, output any) error {
	response, err := t.request(ctx, method, path, input)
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

func (t *transport) request(ctx context.Context, method, path string, input any) (*http.Response, error) {
	select {
	case <-t.disconnected:
		return nil, clients.ErrDisconnected
	default:
	}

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

	if t.clientID != "" {
		request.Header.Set(clientIDHeader, t.clientID)
	}

	response, err := t.http.Do(request)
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
