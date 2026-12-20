package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/compaction"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/session/state"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

type Usage struct {
	sessions state.Store
	entries  entry.Store
}

func NewUsage(store harness.Store) *Usage {
	return &Usage{sessions: store.SessionStore(), entries: store.EntryStore()}
}

func (s *Usage) Get(ctx context.Context, sessionID string) (kit.Usage, error) {
	if sessionID == "" {
		return kit.Usage{}, harness.ErrSessionRequired
	}

	if _, err := s.sessions.Get(ctx, sessionID); err != nil {
		return kit.Usage{}, err
	}

	entries, err := s.entries.List(ctx, sessionID, 0)
	if err != nil {
		return kit.Usage{}, err
	}

	var total kit.Usage
	for _, stored := range entries {
		usage, err := UsageFromEvent(event.FromEntry(stored))
		if err != nil {
			return kit.Usage{}, err
		}

		total.Add(usage)
	}

	return total, nil
}

func UsageFromEvent(value event.Event) (kit.Usage, error) {
	switch value.Type {
	case agent.MessageEntryType, compaction.EntryType:
		var measured struct {
			Usage kit.Usage `json:"usage"`
		}
		if err := json.Unmarshal(value.Payload, &measured); err != nil {
			return kit.Usage{}, fmt.Errorf("decode %s usage: %w", value.Type, err)
		}

		return measured.Usage, nil
	default:
		return kit.Usage{}, nil
	}
}
