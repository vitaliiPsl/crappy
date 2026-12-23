package api

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/utils"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type SessionsClient struct {
	*transport
	stream    *Subscription
	directory string
}

func (c *SessionsClient) Create(ctx context.Context, request service.CreateSessionRequest) (state.Record, error) {
	var value state.Record

	if request.Directory == "" {
		request.Directory = c.directory
	}

	directory, err := utils.ResolvePathFromDirectory(c.directory, request.Directory)
	if err != nil {
		return value, err
	}

	request.Directory = directory
	err = c.call(ctx, "POST", "/sessions", request, &value)

	return value, err
}

func (c *SessionsClient) Get(ctx context.Context, id string) (state.Record, error) {
	var value state.Record

	err := c.session(ctx, id, "GET", "", nil, &value)

	return value, err
}

func (c *SessionsClient) List(ctx context.Context) ([]state.Record, error) {
	var value []state.Record

	err := c.call(ctx, "GET", "/sessions", nil, &value)

	return value, err
}

func (c *SessionsClient) Update(ctx context.Context, id string, update service.UpdateSessionRequest) error {
	return c.session(ctx, id, "PATCH", "", update, nil)
}

func (c *SessionsClient) Delete(ctx context.Context, id string) error {
	return c.session(ctx, id, "DELETE", "", nil, nil)
}

func (c *SessionsClient) Execute(ctx context.Context, id string, content ...kit.Content) (string, error) {
	var value string

	err := c.session(ctx, id, "POST", "/execute", content, &value)

	return value, err
}

func (c *SessionsClient) Steer(ctx context.Context, id string, content ...kit.Content) error {
	return c.session(ctx, id, "POST", "/steer", content, nil)
}

func (c *SessionsClient) Resume(ctx context.Context, id string) (string, error) {
	var value string

	err := c.session(ctx, id, "POST", "/resume", nil, &value)

	return value, err
}

func (c *SessionsClient) Compact(ctx context.Context, id string) (string, error) {
	var value string

	err := c.session(ctx, id, "POST", "/compact", nil, &value)

	return value, err
}

func (c *SessionsClient) Subscribe(ctx context.Context, id string, after uint64) (event.Subscription, error) {
	if id == "" {
		return nil, harness.ErrSessionRequired
	}

	path := "/sessions/" + url.PathEscape(id) + "/events?after=" + strconv.FormatUint(after, 10)

	response, err := c.request(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	subscription := NewSubscription(ctx, response.Body)
	stop := context.AfterFunc(c.stream.ctx, func() { subscription.finish(c.stream.Err()) })
	context.AfterFunc(subscription.ctx, func() { stop() })

	return subscription, nil
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request) {
	var input service.CreateSessionRequest
	if err := readRequest(w, r, &input); err != nil {
		writeError(w, err)

		return
	}

	if !filepath.IsAbs(input.Directory) {
		writeError(w, &ResponseError{Code: "invalid_request", Message: "an absolute working directory is required"})

		return
	}

	session, err := h.services.Sessions.Create(r.Context(), input)
	writeResponse(w, session, err)
}

func (h *Handler) getSession(w http.ResponseWriter, r *http.Request) {
	session, err := h.services.Sessions.Get(r.Context(), r.PathValue("session"))
	writeResponse(w, session, err)
}

func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := h.services.Sessions.List(r.Context())
	writeResponse(w, sessions, err)
}

func (h *Handler) updateSession(w http.ResponseWriter, r *http.Request) {
	var input service.UpdateSessionRequest
	if err := readRequest(w, r, &input); err != nil {
		writeError(w, err)

		return
	}

	err := h.services.Sessions.Update(r.Context(), r.PathValue("session"), input)
	writeResponse(w, nil, err)
}

func (h *Handler) deleteSession(w http.ResponseWriter, r *http.Request) {
	err := h.services.Sessions.Delete(r.Context(), r.PathValue("session"))
	writeResponse(w, nil, err)
}

func (h *Handler) execute(w http.ResponseWriter, r *http.Request) {
	var content []kit.Content
	if err := readRequest(w, r, &content); err != nil {
		writeError(w, err)

		return
	}

	id, err := h.services.Sessions.Execute(r.Context(), r.PathValue("session"), content...)
	writeResponse(w, id, err)
}

func (h *Handler) steer(w http.ResponseWriter, r *http.Request) {
	var content []kit.Content
	if err := readRequest(w, r, &content); err != nil {
		writeError(w, err)

		return
	}

	err := h.services.Sessions.Steer(r.Context(), r.PathValue("session"), content...)
	writeResponse(w, nil, err)
}

func (h *Handler) resume(w http.ResponseWriter, r *http.Request) {
	id, err := h.services.Sessions.Resume(r.Context(), r.PathValue("session"))
	writeResponse(w, id, err)
}

func (h *Handler) compact(w http.ResponseWriter, r *http.Request) {
	id, err := h.services.Sessions.Compact(r.Context(), r.PathValue("session"))
	writeResponse(w, id, err)
}
