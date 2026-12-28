package api

import (
	"context"
	"net/http"
	"net/url"

	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/service"
)

type InteractionsClient struct {
	*transport
}

func (c *InteractionsClient) Get(ctx context.Context, sessionID string) (service.InteractionState, error) {
	var state service.InteractionState

	err := c.session(ctx, sessionID, "GET", "/interactions", nil, &state)

	return state, err
}

func (c *InteractionsClient) Respond(ctx context.Context, sessionID, requestID string, answer interaction.Answer) error {
	return c.session(ctx, sessionID, "POST", "/interactions/"+url.PathEscape(requestID)+"/respond", answer, nil)
}

func (h *Handler) getInteractions(w http.ResponseWriter, r *http.Request) {
	state, err := h.services.Interactions.Get(r.Context(), r.PathValue("session"))
	writeResponse(w, state, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request) {
	var answer interaction.Answer
	if err := readRequest(w, r, &answer); err != nil {
		writeError(w, err)

		return
	}

	err := h.services.Interactions.Respond(r.Context(), r.PathValue("session"), r.PathValue("request"), answer)
	writeResponse(w, nil, err)
}
