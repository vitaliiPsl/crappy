package service

import (
	"context"
	"time"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/internal/schedule"
)

type Schedules struct {
	sessions *Sessions
	manager  *schedule.Manager
}

func NewSchedules(sessions *Sessions, manager *schedule.Manager) *Schedules {
	return &Schedules{sessions: sessions, manager: manager}
}

func (s *Schedules) Create(ctx context.Context, sessionID, instruction string, at time.Time) (schedule.Record, error) {
	if _, err := s.sessions.Get(ctx, sessionID); err != nil {
		return schedule.Record{}, err
	}

	return s.manager.Create(ctx, schedule.CreateRequest{
		SessionID:   sessionID,
		CreatedBy:   schedule.CreatedByUser,
		Instruction: instruction,
		At:          at,
	})
}

func (s *Schedules) Get(ctx context.Context, sessionID, id string) (schedule.Record, error) {
	return s.manager.Get(ctx, sessionID, id)
}

func (s *Schedules) List(ctx context.Context, sessionID string) ([]schedule.Record, error) {
	if sessionID == "" {
		return nil, harness.ErrSessionRequired
	}

	return s.manager.List(ctx, sessionID)
}

func (s *Schedules) Cancel(ctx context.Context, sessionID, id string) (schedule.Record, error) {
	return s.manager.Cancel(ctx, sessionID, id)
}
