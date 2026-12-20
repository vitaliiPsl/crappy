package clients_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/internal/clients"
)

func TestConnectionRoutesWithoutRegistry(t *testing.T) {
	t.Parallel()

	connection, err := clients.NewConnection(clients.SubscribedSessions)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()

	detach, err := connection.Attach("one")
	if err != nil {
		t.Fatal(err)
	}

	if !connection.Accepts("") || !connection.Accepts("one") || connection.Accepts("two") {
		t.Fatalf("unexpected routing for %+v", connection.Info())
	}

	if connection.Deliver(event.Event{SessionID: "two"}) {
		t.Fatal("queued an event for an unrelated session")
	}

	if !connection.Deliver(event.Event{SessionID: "one"}) {
		t.Fatal("missed an event for an attached session")
	}

	detach()

	if connection.Accepts("one") || connection.Deliver(event.Event{SessionID: "one"}) {
		t.Fatal("detached session still receives events")
	}

	if !connection.Deliver(event.Event{Type: "global"}) {
		t.Fatal("missed a global event")
	}

	connection.Close()

	var sessions []string
	for message := range connection.Events() {
		sessions = append(sessions, message.SessionID)
	}

	if !slices.Equal(sessions, []string{"one", ""}) {
		t.Fatalf("received sessions = %v", sessions)
	}
}

func TestConnectionClosesOnceDuringDelivery(t *testing.T) {
	t.Parallel()

	connection, err := clients.NewConnection(clients.AllSessions)
	if err != nil {
		t.Fatal(err)
	}

	var group sync.WaitGroup
	for range 10 {
		group.Go(func() { connection.Deliver(event.Event{SessionID: "one"}) })
		group.Go(connection.Close)
	}

	group.Wait()

	select {
	case <-connection.Done():
		if err := connection.Err(); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("connection still open")
	}

	if connection.Accepts("") || connection.Deliver(event.Event{}) {
		t.Fatal("closed connection still receives events")
	}

	if _, err := connection.Attach("one"); !errors.Is(err, clients.ErrDisconnected) {
		t.Fatalf("attaching after close = %v", err)
	}
}
