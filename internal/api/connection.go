package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/vitaliipsl/crappy/internal/clients"
)

func (t *transport) connect(ctx context.Context, scope clients.Scope) (*Subscription, error) {
	response, err := t.request(ctx, "GET", "/connect?scope="+url.QueryEscape(string(scope)), nil)
	if err != nil {
		return nil, err
	}

	clientID := response.Header.Get(clientIDHeader)
	if clientID == "" {
		_ = response.Body.Close()

		return nil, fmt.Errorf("assistant omitted client ID")
	}

	stream := NewSubscription(ctx, response.Body)
	t.clientID = clientID
	t.disconnected = stream.ctx.Done()

	return stream, nil
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	scope := clients.Scope(r.URL.Query().Get("scope"))
	if scope == "" {
		scope = clients.AllSessions
	}

	connection, err := h.services.Clients.Connect(scope)
	if err != nil {
		writeError(w, err)

		return
	}
	defer connection.Close()

	w.Header().Set(clientIDHeader, connection.ID())
	h.writeEvents(w, r, connection)
}
