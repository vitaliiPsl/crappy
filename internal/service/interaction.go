package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

type InteractionState struct {
	Pending []interaction.Request     `json:"pending"`
	Latest  *interaction.Notification `json:"latest,omitempty"`
}

type Interactions struct {
	harness *harness.Harness
	entries entry.Store
}

func NewInteractions(h *harness.Harness, entries entry.Store) *Interactions {
	return &Interactions{harness: h, entries: entries}
}

func (s *Interactions) Get(ctx context.Context, sessionID string) (InteractionState, error) {
	pending, err := s.harness.PendingPrompts(ctx, sessionID)
	if err != nil {
		return InteractionState{}, err
	}

	latest, found, err := s.entries.Latest(ctx, sessionID, interaction.NotifiedEntryType)
	if err != nil {
		return InteractionState{}, err
	}

	state := InteractionState{Pending: pending}
	if !found {
		return state, nil
	}

	state.Latest = new(interaction.Notification)
	if err := json.Unmarshal(latest.Payload, state.Latest); err != nil {
		return InteractionState{}, fmt.Errorf("decode notification entry %d: %w", latest.ID, err)
	}

	return state, nil
}

func (s *Interactions) Respond(ctx context.Context, sessionID, requestID string, answer interaction.Answer) error {
	return s.harness.Respond(ctx, sessionID, requestID, answer)
}
