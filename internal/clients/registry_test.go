package clients_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/clients"
)

func TestRegistryBroadcastsOnlyCommittedInteractions(t *testing.T) {
	t.Parallel()

	registry := clients.NewRegistry()
	connection := connect(t, registry, clients.AllSessions)

	registry.BroadcastInteraction(event.Event{SessionID: "one", Type: interaction.NotifiedEntryType})
	registry.BroadcastInteraction(event.Event{SessionID: "one", EntryID: 1, Type: "other"})

	want := []string{interaction.NotifiedEntryType, interaction.RequestedEntryType, interaction.AnsweredEntryType, interaction.CancelledEntryType}
	for i, kind := range want {
		registry.BroadcastInteraction(event.Event{SessionID: "one", EntryID: uint64(i + 2), Type: kind})
	}

	connection.Close()

	var got []string
	for value := range connection.Events() {
		got = append(got, value.Type)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("received %v, want %v", got, want)
	}
}

func TestRegistryRoutesUntilLastSubscriptionCloses(t *testing.T) {
	t.Parallel()

	registry := clients.NewRegistry()
	terminal := connect(t, registry, clients.SubscribedSessions)

	detachFirst, err := registry.Attach(terminal.ID(), "one")
	if err != nil {
		t.Fatal(err)
	}

	detachSecond, err := registry.Attach(terminal.ID(), "one")
	if err != nil {
		t.Fatal(err)
	}

	detachFirst()
	detachFirst()

	if connections := registry.List(); len(connections) != 1 || !slices.Equal(connections[0].SessionIDs, []string{"one"}) {
		t.Fatalf("active sessions = %+v", connections)
	}

	registry.Broadcast(event.Event{Type: "active", SessionID: "one"})
	detachSecond()
	registry.Broadcast(event.Event{Type: "inactive", SessionID: "one"})
	registry.Broadcast(event.Event{Type: "global"})

	terminal.Close()
	terminal.Close()

	var received []string
	for value := range terminal.Events() {
		received = append(received, value.Type)
	}

	if !slices.Equal(received, []string{"active", "global"}) {
		t.Fatalf("received = %v", received)
	}

	if _, err := registry.Attach(terminal.ID(), "two"); !errors.Is(err, clients.ErrDisconnected) {
		t.Fatalf("attach after disconnect = %v", err)
	}

	if connections := registry.List(); len(connections) != 0 {
		t.Fatalf("connections after close = %+v", connections)
	}
}

func TestRegistryIsolatesSlowConnections(t *testing.T) {
	t.Parallel()

	registry := clients.NewRegistry()
	slow := connect(t, registry, clients.AllSessions)
	fast := connect(t, registry, clients.AllSessions)

	for id := range cap(slow.Events()) + 1 {
		registry.Broadcast(event.Event{EntryID: uint64(id + 1), Type: "update", Payload: json.RawMessage(`"ok"`)})

		select {
		case value := <-fast.Events():
			value.Payload[1] = 'x'
		default:
			t.Fatal("active client missed an update")
		}
	}

	if slow.Deliver(event.Event{Type: "overflow"}) {
		t.Fatal("full buffer accepted another event")
	}

	if current := registry.List(); len(current) != 2 {
		t.Fatalf("overflow disconnected a client: %+v", current)
	}

	if len(slow.Events()) != cap(slow.Events()) {
		t.Fatal("overflow discarded buffered events")
	}

	for id := range cap(slow.Events()) {
		value := <-slow.Events()
		if value.EntryID != uint64(id+1) || string(value.Payload) != `"ok"` {
			t.Fatalf("queued event %d changed: %+v", id+1, value)
		}
	}

	registry.Broadcast(event.Event{Type: "resumed"})

	select {
	case value := <-slow.Events():
		if value.Type != "resumed" {
			t.Fatalf("next event = %+v", value)
		}
	default:
		t.Fatal("delivery did not resume after draining the buffer")
	}
}

func connect(t *testing.T, registry *clients.Registry, scope clients.Scope) *clients.Connection {
	t.Helper()

	c, err := registry.Connect(scope)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(c.Close)

	return c
}
