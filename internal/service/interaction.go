package service

import (
	"context"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

type Interactions struct {
	harness *harness.Harness
}

func NewInteractions(h *harness.Harness) *Interactions {
	return &Interactions{harness: h}
}

func (s *Interactions) List(ctx context.Context, sessionID string) ([]interaction.Request, error) {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return opened.PendingPrompts(ctx)
}

func (s *Interactions) Respond(ctx context.Context, sessionID, requestID string, answer interaction.Answer) error {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return err
	}

	return opened.Respond(ctx, requestID, answer)
}
