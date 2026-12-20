package api

import (
	"context"
	"net/http"

	"github.com/vitaliipsl/crappy/internal/service"
)

type ContextClient struct {
	*transport
}

func (c *ContextClient) Get(ctx context.Context, id string) (service.ContextReport, error) {
	var value service.ContextReport

	err := c.session(ctx, id, "GET", "/context", nil, &value)

	return value, err
}

func (h *Handler) context(w http.ResponseWriter, r *http.Request) {
	report, err := h.services.Context.Get(r.Context(), r.PathValue("session"))
	writeResponse(w, report, err)
}
