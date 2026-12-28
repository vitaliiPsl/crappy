package clients

import (
	"maps"
	"slices"
	"sync"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

type Registry struct {
	// Concurrent broadcasts must reach shared recipients in the same order.
	broadcastMu sync.Mutex

	mu          sync.Mutex
	connections map[string]*Connection
}

func NewRegistry() *Registry {
	return &Registry{connections: make(map[string]*Connection)}
}

func (r *Registry) Connect(scope Scope) (*Connection, error) {
	connection, err := NewConnection(scope)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	connection.registry = r
	r.connections[connection.ID()] = connection

	return connection, nil
}

func (r *Registry) Attach(clientID, sessionID string) (func(), error) {
	r.mu.Lock()
	connection, ok := r.connections[clientID]
	r.mu.Unlock()

	if !ok {
		return nil, ErrDisconnected
	}

	return connection.Attach(sessionID)
}

func (r *Registry) BroadcastInteraction(message event.Event) {
	if message.EntryID == 0 {
		return
	}

	switch message.Type {
	case interaction.RequestedEntryType, interaction.AnsweredEntryType, interaction.CancelledEntryType, interaction.NotifiedEntryType:
		r.Broadcast(message)
	}
}

func (r *Registry) Broadcast(message event.Event) {
	r.broadcastMu.Lock()
	defer r.broadcastMu.Unlock()

	for _, connection := range r.snapshot() {
		connection.Deliver(message)
	}
}

func (r *Registry) List() []ConnectionInfo {
	connections := r.snapshot()
	result := make([]ConnectionInfo, 0, len(connections))

	for _, connection := range connections {
		result = append(result, connection.Info())
	}

	return result
}

func (r *Registry) snapshot() []*Connection {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Collect(maps.Values(r.connections))
}

func (r *Registry) remove(clientID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.connections, clientID)
}
