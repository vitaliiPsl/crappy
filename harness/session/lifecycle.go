package session

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/vitaliipsl/crappy/harness/execution"
)

func (s *Session) startExecution(ctx context.Context, current *Execution) error {
	if err := s.commitExecution(ctx, current, execution.Running, ""); err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(s.ctx)
	current.cancel = cancel
	s.current = current

	go func() {
		defer cancel()

		err := s.invokeExecutor(runCtx, current.snapshot())
		s.finishExecution(runCtx, current, err)
	}()

	return nil
}

func (s *Session) invokeExecutor(ctx context.Context, record execution.Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	executor, err := s.executors.Resolve(record.Executor)
	if err != nil {
		return err
	}

	return executor.Execute(ctx, execution.ExecuteParams{
		SessionID:    s.id,
		ExecutionID:  record.ID,
		Input:        slices.Clone(record.Input),
		State:        s.state,
		Entries:      s.entries,
		Events:       s.events,
		Interactions: s.interactions,
		Steer:        s.steer,
	})
}

func (s *Session) finishExecution(ctx context.Context, current *Execution, runErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	persistCtx := context.WithoutCancel(ctx)
	if err := s.enqueueRemainingSteering(persistCtx); err != nil {
		s.halt(err)

		return
	}

	status, failure := s.executionOutcome(ctx, runErr)
	if err := s.commitExecution(persistCtx, current, status, failure); err != nil {
		s.halt(err)

		return
	}

	current.stop(nil)
	s.current = nil
	s.startNext()
}

func (s *Session) executionOutcome(ctx context.Context, err error) (execution.Status, string) {
	switch {
	case err == nil:
		return execution.Completed, ""
	case s.ctx.Err() != nil:
		return execution.Interrupted, ""
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		return execution.Cancelled, ""
	default:
		return execution.Failed, err.Error()
	}
}

func (s *Session) commitExecution(ctx context.Context, current *Execution, status execution.Status, failure string) error {
	record := current.snapshot()
	record.Status, record.Error = status, failure

	if err := s.Commit(ctx, record.ID, execution.EntryType, record); err != nil {
		return fmt.Errorf("commit execution %s: %w", record.ID, err)
	}

	current.update(record)

	return nil
}
