package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/execution"
)

var (
	ErrExecutionNotActive    = errors.New("execution is not active")
	ErrExecutionNotFound     = errors.New("execution not found")
	ErrExecutionUnfinished   = errors.New("execution is unfinished")
	ErrExecutionNotResumable = errors.New("execution is not resumable")
)

type Execution struct {
	cancel context.CancelFunc
	done   chan struct{}

	mu     sync.Mutex
	record execution.Record
	err    error
}

func newExecution(record execution.Record) *Execution {
	created := &Execution{
		record: record,
		done:   make(chan struct{}),
	}
	if record.Status.Terminal() {
		close(created.done)
	}

	return created
}

func (e *Execution) ID() string {
	return e.snapshot().ID
}

func (e *Execution) Status() (execution.Status, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.err != nil {
		return "", e.err
	}

	return e.record.Status, nil
}

func (e *Execution) Done() <-chan struct{} {
	return e.done
}

func (e *Execution) Wait(ctx context.Context) (execution.Status, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-e.done:
	}

	return e.Status()
}

func (e *Execution) snapshot() execution.Record {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.record
}

func (e *Execution) update(record execution.Record) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.record = record
}

func (e *Execution) stop(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	select {
	case <-e.done:
		return
	default:
		e.err = err
		close(e.done)
	}
}

func (s *Session) Execution(ctx context.Context, id string) (*Execution, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if s.current != nil && s.current.ID() == id {
		return s.current, nil
	}

	for _, queued := range s.queue {
		if queued.ID() == id {
			return queued, nil
		}
	}

	return s.loadExecution(ctx, id)
}

func (s *Session) loadExecution(ctx context.Context, id string) (*Execution, error) {
	entries, err := s.Entries(ctx, 0)
	if err != nil {
		return nil, err
	}

	for _, value := range slices.Backward(entries) {
		if value.Type != execution.EntryType || value.ExecutionID != id {
			continue
		}

		record, err := decodeExecution(value)
		if err != nil {
			return nil, err
		}

		if !record.Status.Terminal() {
			return nil, ErrExecutionUnfinished
		}

		return newExecution(record), nil
	}

	return nil, ErrExecutionNotFound
}

func decodeExecution(value entry.Entry) (execution.Record, error) {
	var record execution.Record
	if err := json.Unmarshal(value.Payload, &record); err != nil {
		return execution.Record{}, fmt.Errorf("decode execution %s: %w", value.ExecutionID, err)
	}

	return record, nil
}
