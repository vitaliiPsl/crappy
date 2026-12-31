package schedule

import (
	"errors"
	"fmt"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/go-playground/validator/v10/non-standard/validators"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

type State string

const (
	Scheduled   State = "scheduled"
	Dispatching State = "dispatching"
	Dispatched  State = "dispatched"
	Cancelled   State = "cancelled"
	Failed      State = "failed"
)

const (
	CreatedByUser  = "user"
	CreatedByAgent = "agent"
)

var (
	ErrNotFound   = errors.New("schedule not found")
	ErrNotPending = errors.New("schedule is no longer pending")
	ErrInvalid    = errors.New("invalid schedule")
)

var validatorInstance = newValidator()

type CreateRequest struct {
	SessionID         string    `validate:"required"`
	CreatedBy         string    `validate:"oneof=user agent"`
	SourceExecutionID string    `validate:"required_if=CreatedBy agent,excluded_if=CreatedBy user"`
	Instruction       string    `validate:"notblank"`
	At                time.Time `validate:"required_without=Cron,excluded_with=Cron"`
	Cron              string
}

type Record struct {
	ID                string `json:"id"`
	SessionID         string `json:"session_id"`
	CreatedBy         string `json:"created_by,omitempty"`
	SourceExecutionID string `json:"source_execution_id,omitempty"`

	Instruction string    `json:"instruction"`
	At          time.Time `json:"at"`
	Cron        string    `json:"cron,omitempty"`

	LastExecutionID string `json:"execution_id,omitempty"`
	State           State  `json:"state"`
}

func newRecord(request CreateRequest) (Record, error) {
	if err := validatorInstance.Struct(request); err != nil {
		return Record{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	at := request.At.UTC()
	if request.Cron != "" {
		next, err := nextOccurrence(request.Cron, time.Now())
		if err != nil {
			return Record{}, err
		}

		at = next
	}

	return Record{
		ID:                uuid.NewString(),
		SessionID:         request.SessionID,
		CreatedBy:         request.CreatedBy,
		SourceExecutionID: request.SourceExecutionID,
		Instruction:       request.Instruction,
		At:                at,
		Cron:              request.Cron,
		State:             Scheduled,
	}, nil
}

func nextOccurrence(spec string, after time.Time) (time.Time, error) {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

	schedule, err := parser.Parse(spec)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: cron %q: %w", ErrInvalid, spec, err)
	}

	next := schedule.Next(after.Local())
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("%w: cron %q has no upcoming occurrence", ErrInvalid, spec)
	}

	return next.UTC(), nil
}

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	if err := v.RegisterValidation("notblank", validators.NotBlank); err != nil {
		panic(err)
	}

	return v
}
