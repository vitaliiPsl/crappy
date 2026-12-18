package state

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("session not found")

type Store interface {
	Get(ctx context.Context, sessionID string) (Record, error)
	Save(ctx context.Context, record Record) error
	Update(ctx context.Context, sessionID string, update func(*Record) error) error
	List(ctx context.Context) ([]Record, error)
	Delete(ctx context.Context, sessionID string) error
}
