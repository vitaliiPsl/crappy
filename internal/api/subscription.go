package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/vitaliipsl/crappy/harness/event"
)

type subscriptionResult struct {
	err error
}

type Subscription struct {
	ctx    context.Context
	cancel context.CancelFunc
	body   io.ReadCloser

	events chan event.Event
	done   chan struct{}
	result atomic.Pointer[subscriptionResult]
}

func NewSubscription(ctx context.Context, body io.ReadCloser) *Subscription {
	ctx, cancel := context.WithCancel(ctx)

	s := &Subscription{
		ctx:    ctx,
		cancel: cancel,
		body:   body,
		events: make(chan event.Event),
		done:   make(chan struct{}),
	}

	go s.run()

	return s
}

func (s *Subscription) Events() <-chan event.Event {
	return s.events
}

func (s *Subscription) Done() <-chan struct{} {
	return s.done
}

func (s *Subscription) Err() error {
	if value := s.result.Load(); value != nil {
		return value.err
	}

	return nil
}

func (s *Subscription) Close() {
	s.finish(nil)
}

func (s *Subscription) run() {
	err := s.read()
	s.finish(err)

	close(s.events)
	close(s.done)
}

func (s *Subscription) read() error {
	stop := context.AfterFunc(s.ctx, s.Close)
	defer stop()

	decoder := json.NewDecoder(s.body)
	for {
		var record streamRecord
		if err := decoder.Decode(&record); err != nil {
			if s.ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("assistant event stream disconnected: %w", err)
		}

		if record.Error != nil {
			return record.Error
		}

		if record.Event == nil {
			return fmt.Errorf("assistant event stream omitted event")
		}

		select {
		case s.events <- *record.Event:
		case <-s.ctx.Done():
			return nil
		}
	}
}

func (s *Subscription) finish(err error) {
	if s.result.CompareAndSwap(nil, &subscriptionResult{err}) {
		s.cancel()
		_ = s.body.Close()
	}
}
