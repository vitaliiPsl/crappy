package api

import (
	"context"
	"net/http"
	"os"

	"github.com/vitaliipsl/crappy/internal/service"
)

type Handler struct {
	services service.Services
	routes   *http.ServeMux

	requestStop func()
	lifetime    context.Context
	cancel      context.CancelFunc
}

func NewHandler(services service.Services, requestStop func()) *Handler {
	lifetime, cancel := context.WithCancel(context.Background())
	handler := &Handler{
		services:    services,
		requestStop: requestStop,
		lifetime:    lifetime,
		cancel:      cancel,
	}
	handler.routes = handler.registerRoutes()

	return handler
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.lifetime.Err() != nil {
		writeError(w, &ResponseError{Code: "stopping", Message: "assistant is stopping"})

		return
	}

	h.routes.ServeHTTP(w, r)
}

func (h *Handler) Close() {
	h.cancel()
}

func (h *Handler) registerRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /stop", h.stop)

	mux.HandleFunc("POST /sessions", h.createSession)
	mux.HandleFunc("GET /sessions/{session}", h.getSession)
	mux.HandleFunc("GET /sessions", h.listSessions)
	mux.HandleFunc("DELETE /sessions/{session}", h.deleteSession)

	mux.HandleFunc("POST /sessions/{session}/execute", h.execute)
	mux.HandleFunc("POST /sessions/{session}/steer", h.steer)
	mux.HandleFunc("POST /sessions/{session}/executions/{execution}/cancel", h.cancelExecution)
	mux.HandleFunc("POST /sessions/{session}/resume", h.resume)
	mux.HandleFunc("POST /sessions/{session}/compact", h.compact)
	mux.HandleFunc("GET /sessions/{session}/executions/{execution}", h.executionStatus)
	mux.HandleFunc("GET /sessions/{session}/executions/{execution}/wait", h.waitExecution)

	mux.HandleFunc("GET /sessions/{session}/prompts", h.pendingPrompts)
	mux.HandleFunc("POST /sessions/{session}/prompts/{prompt}/respond", h.respond)

	mux.HandleFunc("POST /sessions/{session}/schedules", h.createSchedule)
	mux.HandleFunc("GET /sessions/{session}/schedules/{schedule}", h.getSchedule)
	mux.HandleFunc("GET /sessions/{session}/schedules", h.listSchedules)
	mux.HandleFunc("POST /sessions/{session}/schedules/{schedule}/cancel", h.cancelSchedule)

	mux.HandleFunc("GET /sessions/{session}/context", h.context)
	mux.HandleFunc("GET /sessions/{session}/usage", h.usage)

	mux.HandleFunc("GET /sessions/{session}/events", h.events)

	mux.HandleFunc("GET /model", h.model)
	mux.HandleFunc("GET /mcp/servers", h.listMCPServers)

	return mux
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
