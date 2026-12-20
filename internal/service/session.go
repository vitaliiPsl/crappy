package service

import (
	"context"
	"fmt"
	"os"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	compactionexec "github.com/vitaliipsl/crappy/harness/compaction/executor"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/session/state"
	"github.com/vitaliipsl/crappy/internal/utils"
	"github.com/vitaliipsl/crappy/internal/workdir"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type Sessions struct {
	harness *harness.Harness
	store   state.Store
}

func NewSessions(h *harness.Harness, store state.Store) *Sessions {
	return &Sessions{harness: h, store: store}
}

func (s *Sessions) Create(ctx context.Context, directory string) (state.Record, error) {
	if directory == "" {
		var err error

		directory, err = os.Getwd()
		if err != nil {
			return state.Record{}, fmt.Errorf("get process workdir: %w", err)
		}
	}

	directory, err := utils.ResolvePath(directory)
	if err != nil {
		return state.Record{}, err
	}

	opened, err := s.harness.CreateSession(ctx, map[string]any{workdir.StateKey: directory})
	if err != nil {
		return state.Record{}, err
	}

	return s.store.Get(ctx, opened.ID())
}

func (s *Sessions) Get(ctx context.Context, sessionID string) (state.Record, error) {
	if sessionID == "" {
		return state.Record{}, harness.ErrSessionRequired
	}

	return s.store.Get(ctx, sessionID)
}

func (s *Sessions) List(ctx context.Context) ([]state.Record, error) {
	return s.store.List(ctx)
}

func (s *Sessions) Delete(ctx context.Context, sessionID string) error {
	return s.harness.DeleteSession(ctx, sessionID)
}

func (s *Sessions) Execute(ctx context.Context, sessionID string, content ...kit.Content) (string, error) {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return "", err
	}

	current, err := opened.Execute(ctx, execution.NewRequest(agent.ExecutorName, kit.NewUserMessage(content...)))
	if err != nil {
		return "", err
	}

	return current.ID(), nil
}

func (s *Sessions) Steer(ctx context.Context, sessionID string, content ...kit.Content) error {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return err
	}

	return opened.Steer(ctx, execution.NewRequest(agent.ExecutorName, kit.NewUserMessage(content...)))
}

func (s *Sessions) Resume(ctx context.Context, sessionID string) (string, error) {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return "", err
	}

	current, err := opened.Resume(ctx)
	if err != nil {
		return "", err
	}

	return current.ID(), nil
}

func (s *Sessions) Compact(ctx context.Context, sessionID string) (string, error) {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return "", err
	}

	current, err := opened.Execute(ctx, execution.NewRequest(compactionexec.ExecutorName, nil))
	if err != nil {
		return "", err
	}

	return current.ID(), nil
}

func (s *Sessions) Subscribe(ctx context.Context, sessionID string, afterID uint64) (event.Subscription, error) {
	opened, err := s.harness.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return opened.Subscribe(ctx, afterID)
}
