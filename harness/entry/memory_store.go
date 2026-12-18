package entry

import (
	"context"
	"slices"
	"sync"
	"time"
)

var _ Store = (*MemoryStore)(nil)

type MemoryStore struct {
	mu      sync.RWMutex
	entries map[string][]Entry
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{entries: make(map[string][]Entry)}
}

func (s *MemoryStore) Append(ctx context.Context, sessionID string, entries ...Entry) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	batch := cloneEntries(entries)

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	history := s.entries[sessionID]
	for i := range batch {
		batch[i].ID = uint64(len(history) + i + 1)
		batch[i].SessionID = sessionID
		batch[i].CreatedAt = time.Now().UTC()
	}

	s.entries[sessionID] = append(history, batch...)

	return cloneEntries(batch), nil
}

func (s *MemoryStore) List(ctx context.Context, sessionID string, afterID uint64) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	history := s.entries[sessionID]
	start := min(afterID, uint64(len(history)))

	return cloneEntries(history[start:]), nil
}

func (s *MemoryStore) Latest(ctx context.Context, sessionID, entryType string) (Entry, bool, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, false, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, entry := range slices.Backward(s.entries[sessionID]) {
		if entry.Type == entryType {
			return entry.clone(), true, nil
		}
	}

	return Entry{}, false, nil
}

func cloneEntries(entries []Entry) []Entry {
	cloned := make([]Entry, len(entries))
	for i, entry := range entries {
		cloned[i] = entry.clone()
	}

	return cloned
}
