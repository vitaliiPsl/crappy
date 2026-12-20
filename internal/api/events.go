package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/vitaliipsl/crappy/harness/event"
)

func (h *Handler) sessionEvents(w http.ResponseWriter, r *http.Request) {
	after, err := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		writeError(w, &ResponseError{Code: "invalid_request", Message: "after must be an unsigned entry ID"})

		return
	}

	sessionID := r.PathValue("session")

	subscription, err := h.services.Sessions.Subscribe(r.Context(), sessionID, after)
	if err != nil {
		writeError(w, err)

		return
	}
	defer subscription.Close()

	if clientID := r.Header.Get(clientIDHeader); clientID != "" {
		detach, err := h.services.Clients.Attach(clientID, sessionID)
		if err != nil {
			writeError(w, err)

			return
		}
		defer detach()
	}

	h.writeEvents(w, r, subscription)
}

func (h *Handler) writeEvents(w http.ResponseWriter, r *http.Request, subscription event.Subscription) {
	w.Header().Set("Content-Type", "application/x-ndjson")

	control := http.NewResponseController(w)
	if err := control.Flush(); err != nil {
		return
	}

	encoder := json.NewEncoder(w)
	for {
		select {
		case <-h.lifetime.Done():
			return
		case <-r.Context().Done():
			return
		case value, ok := <-subscription.Events():
			if !ok {
				if err := subscription.Err(); err != nil {
					_ = encoder.Encode(streamRecord{Error: responseError(err)})
					_ = control.Flush()
				}

				return
			}

			if err := encoder.Encode(streamRecord{Event: &value}); err != nil {
				return
			}

			if err := control.Flush(); err != nil {
				return
			}
		}
	}
}
