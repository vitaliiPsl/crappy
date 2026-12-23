package api

import (
	"errors"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/clients"
	"github.com/vitaliipsl/crappy/internal/schedule"
	"github.com/vitaliipsl/crappy/internal/service"
)

const clientIDHeader = "Client-ID"

var serviceErrors = map[string]error{
	"invalid_scope":           clients.ErrInvalidScope,
	"client_disconnected":     clients.ErrDisconnected,
	"prompt_not_found":        interaction.ErrNotFound,
	"prompts_closed":          interaction.ErrClosed,
	"schedule_not_found":      schedule.ErrNotFound,
	"schedule_not_pending":    schedule.ErrNotPending,
	"invalid_schedule":        schedule.ErrInvalid,
	"empty_session_update":    service.ErrEmptySessionUpdate,
	"session_required":        harness.ErrSessionRequired,
	"session_not_found":       state.ErrNotFound,
	"execution_not_active":    session.ErrExecutionNotActive,
	"execution_not_resumable": session.ErrExecutionNotResumable,
	"subscription_closed":     event.ErrClosed,
	"subscription_lagged":     event.ErrSubscriptionLagged,
}

type Health struct {
	PID int `json:"pid"`
}

type ResponseError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

type streamRecord struct {
	Event *event.Event   `json:"event,omitempty"`
	Error *ResponseError `json:"error,omitempty"`
}

func (e *ResponseError) Error() string {
	return e.Message
}

func (e *ResponseError) Is(target error) bool {
	return e.Code != "" && serviceErrors[e.Code] == target
}

func responseError(err error) *ResponseError {
	response := &ResponseError{Message: err.Error()}
	if errors.As(err, &response) {
		return response
	}

	for code, target := range serviceErrors {
		if errors.Is(err, target) {
			response.Code = code

			break
		}
	}

	return response
}
