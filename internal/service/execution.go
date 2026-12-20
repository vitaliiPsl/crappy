package service

import (
	"context"
	"errors"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session"
)

type Executions struct {
	harness *harness.Harness
}

func NewExecutions(h *harness.Harness) *Executions {
	return &Executions{harness: h}
}

func (s *Executions) Get(ctx context.Context, sessionID, executionID string) (execution.Status, error) {
	current, err := s.lookup(ctx, sessionID, executionID)
	if err != nil {
		return "", err
	}

	return current.Status()
}

func (s *Executions) Wait(ctx context.Context, sessionID, executionID string) (execution.Status, error) {
	current, err := s.lookup(ctx, sessionID, executionID)
	if err != nil {
		return "", err
	}

	return current.Wait(ctx)
}

func (s *Executions) Cancel(ctx context.Context, sessionID, executionID string) error {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return err
	}

	if err := opened.Cancel(ctx, executionID); !errors.Is(err, session.ErrExecutionNotActive) {
		return err
	}

	return nil
}

func (s *Executions) lookup(ctx context.Context, sessionID, executionID string) (*session.Execution, error) {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return opened.Execution(ctx, executionID)
}
