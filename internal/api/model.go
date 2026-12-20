package api

import (
	"context"
	"net/http"

	"github.com/vitaliipsl/crappy/internal/service"
)

type ModelClient struct {
	*transport
}

func (c *ModelClient) Get(ctx context.Context) (service.ModelSelection, error) {
	var value service.ModelSelection

	err := c.call(ctx, "GET", "/model", nil, &value)

	return value, err
}

func (h *Handler) model(w http.ResponseWriter, r *http.Request) {
	selection, err := h.services.Model.Get(r.Context())
	writeResponse(w, selection, err)
}
