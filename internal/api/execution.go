package api

import (
	"context"
	"net/http"
	"net/url"

	"github.com/vitaliipsl/crappy/harness/execution"
)

type ExecutionsClient struct {
	*transport
}

func (c *ExecutionsClient) Get(ctx context.Context, id, executionID string) (execution.Status, error) {
	var value execution.Status

	err := c.session(ctx, id, "GET", "/executions/"+url.PathEscape(executionID), nil, &value)

	return value, err
}

func (c *ExecutionsClient) Wait(ctx context.Context, id, executionID string) (execution.Status, error) {
	var value execution.Status

	err := c.session(ctx, id, "GET", "/executions/"+url.PathEscape(executionID)+"/wait", nil, &value)

	return value, err
}

func (c *ExecutionsClient) Cancel(ctx context.Context, id, executionID string) error {
	return c.session(ctx, id, "POST", "/executions/"+url.PathEscape(executionID)+"/cancel", nil, nil)
}

func (h *Handler) executionStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.services.Executions.Get(r.Context(), r.PathValue("session"), r.PathValue("execution"))
	writeResponse(w, status, err)
}

func (h *Handler) waitExecution(w http.ResponseWriter, r *http.Request) {
	status, err := h.services.Executions.Wait(r.Context(), r.PathValue("session"), r.PathValue("execution"))
	writeResponse(w, status, err)
}

func (h *Handler) cancelExecution(w http.ResponseWriter, r *http.Request) {
	err := h.services.Executions.Cancel(r.Context(), r.PathValue("session"), r.PathValue("execution"))
	writeResponse(w, nil, err)
}
