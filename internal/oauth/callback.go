package oauth

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

type Callback struct {
	open    func(url string)
	url     string
	server  *http.Server
	queries chan url.Values
}

func NewCallback(port int, path string, open func(url string)) (*Callback, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("listen for authorization callback: %w", err)
	}

	callback := &Callback{
		open:    open,
		url:     "http://" + listener.Addr().String() + path,
		queries: make(chan url.Values, 1),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path, callback.receive)

	callback.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() { _ = callback.server.Serve(listener) }()

	return callback, nil
}

func (c *Callback) URL() string {
	return c.url
}

func (c *Callback) Fetch(ctx context.Context, authorizationURL string) (url.Values, error) {
	c.open(authorizationURL)

	select {
	case query := <-c.queries:
		if failure := query.Get("error"); failure != "" {
			return query, fmt.Errorf("authorization failed: %s", cmp.Or(query.Get("error_description"), failure))
		}

		return query, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Callback) Close() error {
	return c.server.Close()
}

func (c *Callback) receive(w http.ResponseWriter, r *http.Request) {
	select {
	case c.queries <- r.URL.Query():
	default:
	}

	_, _ = fmt.Fprintln(w, "You can close this window and return to the terminal.")
}
