package harness

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/harness/session"
	"github.com/vitaliipsl/crappy/harness/session/state"
)

var (
	ErrClosed          = errors.New("harness is closed")
	ErrAlreadyRunning  = errors.New("harness is already running")
	ErrSessionRequired = errors.New("an existing session is required")
)

type Store interface {
	SessionStore() state.Store
	EntryStore() entry.Store
}

type Option func(*Harness)

func WithExecutor(name string, executor execution.Executor) Option {
	return func(h *Harness) { h.executors.Register(name, executor) }
}

func WithSubscriber(subscriber event.Subscriber) Option {
	return func(h *Harness) { h.subscribers = append(h.subscribers, subscriber) }
}

type Harness struct {
	sessions    state.Store
	entries     entry.Store
	executors   *execution.Registry
	subscribers []event.Subscriber

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	mu      sync.Mutex
	opened  map[string]*session.Session
	stop    sync.Once
	running bool
}

func New(store Store, options ...Option) *Harness {
	ctx, cancel := context.WithCancel(context.Background())

	h := &Harness{
		sessions:  store.SessionStore(),
		entries:   store.EntryStore(),
		executors: execution.NewRegistry(),

		ctx:    ctx,
		cancel: cancel,
		done:   make(chan struct{}),
		opened: make(map[string]*session.Session),
	}

	for _, option := range options {
		option(h)
	}

	return h
}

func (h *Harness) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	h.mu.Lock()
	if h.ctx.Err() != nil {
		h.mu.Unlock()

		return ErrClosed
	}

	if h.running {
		h.mu.Unlock()

		return ErrAlreadyRunning
	}

	h.running = true
	h.mu.Unlock()

	select {
	case <-ctx.Done():
		_ = h.Shutdown(context.Background())

		return ctx.Err()
	case <-h.done:
		return nil
	}
}

func (h *Harness) Shutdown(ctx context.Context) error {
	h.stop.Do(func() {
		h.cancel()

		go h.closeSessions()
	})

	select {
	case <-h.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Harness) CreateSession(ctx context.Context, values map[string]any) (*session.Session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.checkOpen(ctx); err != nil {
		return nil, err
	}

	record, err := state.NewRecord(values)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.Save(ctx, record); err != nil {
		return nil, fmt.Errorf("save session: %w", err)
	}

	return h.openSession(ctx, record.ID)
}

func (h *Harness) Session(ctx context.Context, sessionID string) (*session.Session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.checkSession(ctx, sessionID); err != nil {
		return nil, err
	}

	if opened := h.opened[sessionID]; opened != nil {
		return opened, nil
	}

	if _, err := h.sessions.Get(ctx, sessionID); err != nil {
		return nil, err
	}

	return h.openSession(ctx, sessionID)
}

func (h *Harness) DeleteSession(ctx context.Context, sessionID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.checkSession(ctx, sessionID); err != nil {
		return err
	}

	// Keep the runtime cached while closing so lookups cannot construct a replacement.
	if opened := h.opened[sessionID]; opened != nil {
		h.mu.Unlock()
		opened.Close()
		h.mu.Lock()
	}

	if err := h.sessions.Delete(ctx, sessionID); err != nil {
		return err
	}

	delete(h.opened, sessionID)

	return nil
}

func (h *Harness) PendingPrompts(ctx context.Context, sessionID string) ([]interaction.Request, error) {
	opened, err := h.liveSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if opened == nil {
		return []interaction.Request{}, nil
	}

	return opened.PendingPrompts(ctx)
}

func (h *Harness) Respond(ctx context.Context, sessionID, requestID string, answer interaction.Answer) error {
	opened, err := h.liveSession(ctx, sessionID)
	if err != nil {
		return err
	}

	if opened == nil {
		return interaction.ErrNotFound
	}

	return opened.Respond(ctx, requestID, answer)
}

func (h *Harness) checkOpen(ctx context.Context) error {
	if h.ctx.Err() != nil {
		return ErrClosed
	}

	return ctx.Err()
}

func (h *Harness) checkSession(ctx context.Context, sessionID string) error {
	if err := h.checkOpen(ctx); err != nil {
		return err
	}

	if sessionID == "" {
		return ErrSessionRequired
	}

	return nil
}

func (h *Harness) liveSession(ctx context.Context, sessionID string) (*session.Session, error) {
	if err := h.checkSession(ctx, sessionID); err != nil {
		return nil, err
	}

	h.mu.Lock()
	opened := h.opened[sessionID]
	h.mu.Unlock()

	if opened != nil {
		return opened, nil
	}

	_, err := h.sessions.Get(ctx, sessionID)

	return nil, err
}

func (h *Harness) openSession(caller context.Context, sessionID string) (*session.Session, error) {
	values := state.New(h.sessions, sessionID)
	events := event.NewBroker(sessionID, h.entries, h.subscribers...)
	interactions := interaction.NewBroker(h.ctx, sessionID, events)

	opened, err := session.New(h.ctx, sessionID, values, h.entries, events, interactions, h.executors)
	if err != nil {
		if h.ctx.Err() != nil {
			return nil, ErrClosed
		}

		return nil, fmt.Errorf("open session %s: %w", sessionID, err)
	}

	if h.ctx.Err() != nil {
		opened.Close()

		return nil, ErrClosed
	}

	h.opened[sessionID] = opened

	if err := caller.Err(); err != nil {
		return nil, err
	}

	return opened, nil
}

func (h *Harness) closeSessions() {
	h.mu.Lock()
	opened := slices.Collect(maps.Values(h.opened))
	h.mu.Unlock()

	for _, s := range opened {
		s.Close()
	}

	close(h.done)
}
