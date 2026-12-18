package session

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/vitaliipsl/crappy/harness/execution"
)

func (s *Session) Execute(ctx context.Context, request execution.Request) (*Execution, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.checkOpen(ctx); err != nil {
		return nil, err
	}

	queued, err := s.enqueue(ctx, request)
	if err != nil {
		return nil, err
	}

	s.startNext()

	return queued, nil
}

func (s *Session) Resume(ctx context.Context) (*Execution, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.checkOpen(ctx); err != nil {
		return nil, err
	}

	current := s.current
	if current == nil {
		return nil, ErrExecutionNotResumable
	}

	record := current.snapshot()
	if record.Status == execution.Running {
		return nil, ErrExecutionNotResumable
	}

	if _, err := s.executors.Resolve(record.Executor); err != nil {
		return nil, err
	}

	if err := s.startExecution(ctx, current); err != nil {
		return nil, err
	}

	return current, nil
}

func (s *Session) Cancel(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.checkOpen(ctx); err != nil {
		return err
	}

	if s.current != nil && s.current.ID() == id {
		return s.cancelCurrent(ctx)
	}

	return s.cancelQueued(ctx, id)
}

func (s *Session) cancelCurrent(ctx context.Context) error {
	if s.current.snapshot().Status == execution.Running {
		s.current.cancel()

		return nil
	}

	if err := s.commitExecution(ctx, s.current, execution.Cancelled, ""); err != nil {
		return err
	}

	s.current.stop(nil)
	s.current = nil
	s.startNext()

	return nil
}

func (s *Session) cancelQueued(ctx context.Context, id string) error {
	for i, queued := range s.queue {
		if queued.ID() != id {
			continue
		}

		if err := s.commitExecution(ctx, queued, execution.Cancelled, ""); err != nil {
			return err
		}

		queued.stop(nil)

		s.queue = slices.Delete(s.queue, i, i+1)

		return nil
	}

	return ErrExecutionNotActive
}

func (s *Session) enqueue(ctx context.Context, request execution.Request) (*Execution, error) {
	if _, err := s.executors.Resolve(request.Executor); err != nil {
		return nil, err
	}

	input, err := json.Marshal(request.Input)
	if err != nil {
		return nil, fmt.Errorf("encode execution input: %w", err)
	}

	queued := newExecution(execution.Record{
		ID:       uuid.NewString(),
		Executor: request.Executor,
		Input:    input,
	})
	if err := s.commitExecution(ctx, queued, execution.Queued, ""); err != nil {
		return nil, err
	}

	s.queue = append(s.queue, queued)

	return queued, nil
}

func (s *Session) startNext() {
	if s.ctx.Err() != nil || s.current != nil || len(s.queue) == 0 {
		return
	}

	next := s.queue[0]
	if next.snapshot().Status == execution.Interrupted {
		s.current = next
	} else if err := s.startExecution(s.ctx, next); err != nil {
		s.halt(err)

		return
	}

	s.queue = slices.Delete(s.queue, 0, 1)
}
