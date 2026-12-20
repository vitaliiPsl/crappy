package api

import (
	"context"
	"net/http"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type UsageClient struct {
	*transport
}

func (c *UsageClient) Get(ctx context.Context, id string) (kit.Usage, error) {
	var value kit.Usage

	err := c.session(ctx, id, "GET", "/usage", nil, &value)

	return value, err
}

func (h *Handler) usage(w http.ResponseWriter, r *http.Request) {
	usage, err := h.services.Usage.Get(r.Context(), r.PathValue("session"))
	writeResponse(w, usage, err)
}
