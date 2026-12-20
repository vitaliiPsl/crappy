package api

import (
	"context"
	"net/http"
	"os"
)

func CheckHealth(ctx context.Context, socketPath string) (Health, error) {
	conn := newTransport(socketPath)
	defer conn.close()

	var value Health

	err := conn.call(ctx, "GET", "/health", nil, &value)

	return value, err
}

func Stop(ctx context.Context, socketPath string) error {
	conn := newTransport(socketPath)
	defer conn.close()

	return conn.call(ctx, "POST", "/stop", nil, nil)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeResponse(w, Health{PID: os.Getpid()}, nil)
}

func (h *Handler) stop(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)

	if err := http.NewResponseController(w).Flush(); err != nil {
		return
	}

	h.requestStop()
}
