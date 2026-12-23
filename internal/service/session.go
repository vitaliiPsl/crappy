package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

const SessionMetadataKey = "assistant.metadata"

var ErrEmptySessionUpdate = errors.New("no session fields to update")

type CreateSessionRequest struct {
	Directory string            `json:"directory"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

type UpdateSessionRequest struct {
	Metadata map[string]string `json:"metadata,omitempty"`
}

type Sessions struct {
	harness *harness.Harness
	store   state.Store
}

func NewSessions(h *harness.Harness, store state.Store) *Sessions {
	return &Sessions{harness: h, store: store}
}

func (s *Sessions) Create(ctx context.Context, request CreateSessionRequest) (state.Record, error) {
	directory := request.Directory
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

	values := map[string]any{workdir.StateKey: directory}
	if len(request.Metadata) > 0 {
		values[SessionMetadataKey] = request.Metadata
	}

	opened, err := s.harness.CreateSession(ctx, values)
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

func (s *Sessions) Update(ctx context.Context, sessionID string, request UpdateSessionRequest) error {
	if sessionID == "" {
		return harness.ErrSessionRequired
	}

	if len(request.Metadata) == 0 {
		return ErrEmptySessionUpdate
	}

	return s.store.Update(ctx, sessionID, func(record *state.Record) error {
		metadata, err := SessionMetadata(*record)
		if err != nil {
			return err
		}

		maps.Copy(metadata, request.Metadata)

		encoded, err := json.Marshal(metadata)
		if err != nil {
			return fmt.Errorf("encode session metadata: %w", err)
		}

		if record.Values == nil {
			record.Values = make(map[string]json.RawMessage)
		}

		record.Values[SessionMetadataKey] = encoded

		return nil
	})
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

func SessionMetadata(record state.Record) (map[string]string, error) {
	var metadata map[string]string
	if raw, ok := record.Values[SessionMetadataKey]; ok {
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return nil, fmt.Errorf("decode session metadata: %w", err)
		}
	}

	if metadata == nil {
		metadata = make(map[string]string)
	}

	return metadata, nil
}
