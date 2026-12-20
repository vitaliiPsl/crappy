package clients

import (
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/vitaliipsl/crappy/harness/event"
)

const eventBufferSize = 64

var (
	ErrInvalidScope = errors.New("invalid client scope")
	ErrDisconnected = errors.New("client disconnected")
)

type Scope string

const (
	AllSessions        Scope = "all"
	SubscribedSessions Scope = "active"
)

type ConnectionInfo struct {
	ID         string
	Scope      Scope
	SessionIDs []string
}

type Connection struct {
	id       string
	scope    Scope
	registry *Registry

	events chan event.Event
	done   chan struct{}

	mu            sync.Mutex
	subscriptions map[string]int
	closed        bool
}

func NewConnection(scope Scope) (*Connection, error) {
	if scope != AllSessions && scope != SubscribedSessions {
		return nil, ErrInvalidScope
	}

	return &Connection{
		id:            uuid.NewString(),
		scope:         scope,
		events:        make(chan event.Event, eventBufferSize),
		done:          make(chan struct{}),
		subscriptions: make(map[string]int),
	}, nil
}

func (c *Connection) ID() string {
	return c.id
}

func (c *Connection) Info() ConnectionInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	return ConnectionInfo{
		ID:         c.id,
		Scope:      c.scope,
		SessionIDs: slices.Sorted(maps.Keys(c.subscriptions)),
	}
}

func (c *Connection) Attach(sessionID string) (func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, ErrDisconnected
	}

	c.subscriptions[sessionID]++

	return sync.OnceFunc(func() { c.detach(sessionID) }), nil
}

func (c *Connection) Accepts(sessionID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.acceptsLocked(sessionID)
}

func (c *Connection) Deliver(message event.Event) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.acceptsLocked(message.SessionID) {
		return false
	}

	message.Payload = slices.Clone(message.Payload)

	select {
	case c.events <- message:
		return true
	default:
		return false
	}
}

func (c *Connection) Events() <-chan event.Event {
	return c.events
}

func (c *Connection) Done() <-chan struct{} {
	return c.done
}

func (*Connection) Err() error {
	return nil
}

func (c *Connection) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return
	}

	c.closed = true
	if c.registry != nil {
		c.registry.remove(c.id)
	}

	close(c.events)
	close(c.done)
}

func (c *Connection) detach(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.subscriptions[sessionID]--
	if c.subscriptions[sessionID] == 0 {
		delete(c.subscriptions, sessionID)
	}
}

func (c *Connection) acceptsLocked(sessionID string) bool {
	return !c.closed && (sessionID == "" || c.scope == AllSessions || c.subscriptions[sessionID] > 0)
}
