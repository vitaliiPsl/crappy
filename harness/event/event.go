package event

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vitaliipsl/crappy/harness/entry"
)

type Publisher interface {
	Emit(ctx context.Context, executionID, eventType string, payload any) error
	Commit(ctx context.Context, executionID, entryType string, payloads ...any) error
}

// Subscriber runs inline and must tolerate concurrent calls without
// blocking or calling back into the publishing session.
type Subscriber func(Event)

type Event struct {
	EntryID     uint64 `json:"entry_id,omitempty"`
	SessionID   string `json:"session_id"`
	ExecutionID string `json:"execution_id,omitempty"`

	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`

	CreatedAt time.Time `json:"created_at,omitzero"`
}

func (e Event) clone() Event {
	e.Payload = append(json.RawMessage(nil), e.Payload...)

	return e
}

func FromEntry(value entry.Entry) Event {
	return Event{
		EntryID:     value.ID,
		SessionID:   value.SessionID,
		ExecutionID: value.ExecutionID,

		Type:      value.Type,
		Payload:   append(json.RawMessage(nil), value.Payload...),
		CreatedAt: value.CreatedAt,
	}
}

func encodePayload(eventType string, payload any) (json.RawMessage, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode %s event: %w", eventType, err)
	}

	return encoded, nil
}
