package background

import (
	"errors"
	"fmt"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type State string

const (
	Running   State = "running"
	Completed State = "completed"
	Failed    State = "failed"
	Cancelled State = "cancelled"
)

var (
	ErrClosed   = errors.New("background jobs are stopped")
	ErrNotFound = errors.New("background job not found")
	ErrInvalid  = errors.New("invalid background job")
)

var validatorInstance = validator.New(validator.WithRequiredStructEnabled())

type StartRequest struct {
	SessionID         string        `validate:"required"`
	SourceExecutionID string        `validate:"required"`
	Tool              string        `validate:"required"`
	Timeout           time.Duration `validate:"gt=0"`
}

type Record struct {
	ID                string `json:"id"`
	SessionID         string `json:"session_id"`
	SourceExecutionID string `json:"source_execution_id,omitempty"`
	Tool              string `json:"tool"`
	State             State  `json:"state"`
}

type Result struct {
	Record
	Output kit.ToolOutput
	Error  string
}

func newRecord(request StartRequest, maxTimeout time.Duration) (Record, error) {
	if err := validatorInstance.Struct(request); err != nil {
		return Record{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	if request.Timeout > maxTimeout {
		return Record{}, fmt.Errorf("%w: timeout must be at most %s", ErrInvalid, maxTimeout)
	}

	return Record{
		ID:                uuid.NewString(),
		SessionID:         request.SessionID,
		SourceExecutionID: request.SourceExecutionID,
		Tool:              request.Tool,
		State:             Running,
	}, nil
}
