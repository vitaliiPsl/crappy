package interaction_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
)

func TestBrokerAnswersAndRecordsInteraction(t *testing.T) {
	t.Parallel()

	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	defer events.Close()

	broker := interaction.NewBroker(t.Context(), "session", events)
	defer broker.Close()

	subscription := subscribe(t, events)

	answer := interaction.Answer{Text: "Friday"}

	finished := make(chan error, 1)
	go func() {
		got, err := broker.Ask(t.Context(), "execution", interaction.Question{Text: "Which deadline?"})
		if err == nil && got != answer {
			t.Errorf("answer = %+v, want %+v", got, answer)
		}

		finished <- err
	}()

	request := receiveRequest(t, subscription)
	if requests, err := broker.Pending(t.Context()); err != nil || !reflect.DeepEqual(requests, []interaction.Request{request}) {
		t.Fatalf("pending = %+v, %v", requests, err)
	}

	subscription.Close()

	subscription = subscribe(t, events)

	if replayed := receiveRequest(t, subscription); !reflect.DeepEqual(replayed, request) {
		t.Fatalf("replayed request = %+v, want %+v", replayed, request)
	}

	if err := broker.Respond(t.Context(), request.ID, answer); err != nil {
		t.Fatal(err)
	}

	if err := <-finished; err != nil {
		t.Fatal(err)
	}

	if err := broker.Respond(t.Context(), request.ID, interaction.Answer{Text: "Monday"}); !errors.Is(err, interaction.ErrNotFound) {
		t.Fatalf("second answer = %v, want ErrNotFound", err)
	}

	if requests, err := broker.Pending(t.Context()); err != nil || len(requests) != 0 {
		t.Fatalf("resolved pending = %+v, %v", requests, err)
	}

	entries, err := store.List(t.Context(), "session", 0)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}

	var response interaction.Response
	if err := json.Unmarshal(entries[1].Payload, &response); err != nil {
		t.Fatal(err)
	}

	if entries[1].Type != interaction.AnsweredEntryType || entries[1].ExecutionID != "execution" || response.RequestID != request.ID || response.Answer != answer {
		t.Fatalf("recorded response = %+v, entry = %+v", response, entries[1])
	}
}

func TestBrokerNotifiesWithoutAConnectedClient(t *testing.T) {
	t.Parallel()

	events := event.NewBroker("session", entry.NewMemoryStore())
	defer events.Close()

	broker := interaction.NewBroker(t.Context(), "session", events)
	defer broker.Close()

	if err := broker.Notify(t.Context(), "execution", "Draft ready"); err != nil {
		t.Fatal(err)
	}

	if pending, err := broker.Pending(t.Context()); err != nil || len(pending) != 0 {
		t.Fatalf("pending = %+v, %v", pending, err)
	}

	replayed := <-subscribe(t, events).Events()
	if replayed.Type != interaction.NotifiedEntryType || replayed.ExecutionID != "execution" {
		t.Fatalf("replayed event = %+v", replayed)
	}

	var notification interaction.Notification
	if err := json.Unmarshal(replayed.Payload, &notification); err != nil || notification.Message != "Draft ready" {
		t.Fatalf("notification = %+v, %v", notification, err)
	}

	broker.Close()

	if err := broker.Notify(t.Context(), "execution", "Late"); !errors.Is(err, interaction.ErrClosed) {
		t.Fatalf("notify after close = %v", err)
	}
}

func TestBrokerPendingCopiesChoices(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		events := event.NewBroker("session", entry.NewMemoryStore())
		defer events.Close()

		broker := interaction.NewBroker(t.Context(), "session", events)
		defer broker.Close()

		question := interaction.Question{
			Text:    "Continue?",
			Choices: []interaction.Choice{{ID: "yes", Label: "Yes"}},
		}

		go func() {
			_, err := broker.Ask(t.Context(), "execution", question)
			if !errors.Is(err, interaction.ErrClosed) {
				t.Errorf("Ask() = %v, want ErrClosed", err)
			}
		}()

		synctest.Wait()

		question.Choices[0].Label = "edited by caller"

		for range 2 {
			requests, err := broker.Pending(t.Context())
			if err != nil || len(requests) != 1 {
				t.Fatalf("Pending() = %+v, %v", requests, err)
			}

			choices := requests[0].Question.Choices
			if len(choices) != 1 || choices[0].Label != "Yes" {
				t.Fatalf("choices = %+v, want original label", choices)
			}

			choices[0].Label = "edited by reader"
		}
	})
}

func TestBrokerCancellation(t *testing.T) {
	t.Parallel()

	for _, lifetime := range []string{"caller", "session"} {
		t.Run(lifetime, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			owner, caller := t.Context(), ctx

			wantErr := context.Canceled
			wantLateErr := interaction.ErrNotFound

			if lifetime == "session" {
				owner, caller = ctx, t.Context()
				wantErr, wantLateErr = interaction.ErrClosed, interaction.ErrClosed
			}

			store := entry.NewMemoryStore()

			events := event.NewBroker("session", store)
			defer events.Close()

			broker := interaction.NewBroker(owner, "session", events)
			defer broker.Close()

			subscription := subscribe(t, events)

			finished := askAsync(caller, broker)

			request := receiveRequest(t, subscription)

			cancel()

			if err := <-finished; !errors.Is(err, wantErr) {
				t.Fatalf("Ask() = %v, want %v", err, wantErr)
			}

			entries, err := store.List(t.Context(), "session", 0)
			if err != nil || len(entries) != 2 || entries[1].Type != interaction.CancelledEntryType {
				t.Fatalf("cancelled entries = %+v, %v", entries, err)
			}

			err = broker.Respond(t.Context(), request.ID, interaction.Answer{Text: "too late"})
			if !errors.Is(err, wantLateErr) {
				t.Fatalf("late answer = %v, want %v", err, wantLateErr)
			}
		})
	}
}

func TestBrokerFailedRequestLeavesNothingPending(t *testing.T) {
	t.Parallel()

	writeErr := errors.New("disk full")
	committer := &controlledCommitter{failType: interaction.RequestedEntryType, err: writeErr}

	broker := interaction.NewBroker(t.Context(), "session", committer)
	defer broker.Close()

	_, err := broker.Ask(t.Context(), "execution", interaction.Question{Text: "Continue?"})
	if !errors.Is(err, writeErr) {
		t.Fatalf("Ask() = %v, want write failure", err)
	}

	if requests, err := broker.Pending(t.Context()); err != nil || len(requests) != 0 {
		t.Fatalf("Pending() = %+v, %v", requests, err)
	}
}

func TestBrokerFailedCancellationClearsPendingRequest(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	events := event.NewBroker("session", entry.NewMemoryStore())
	defer events.Close()

	writeErr := errors.New("disk full")
	committer := &controlledCommitter{Committer: events, failType: interaction.CancelledEntryType, err: writeErr}

	broker := interaction.NewBroker(t.Context(), "session", committer)
	defer broker.Close()

	subscription := subscribe(t, events)

	finished := askAsync(ctx, broker)

	receiveRequest(t, subscription)
	cancel()

	if err := <-finished; !errors.Is(err, context.Canceled) || !errors.Is(err, writeErr) {
		t.Fatalf("Ask() = %v, want cancellation and write failure", err)
	}

	if requests, err := broker.Pending(t.Context()); err != nil || len(requests) != 0 {
		t.Fatalf("Pending() = %+v, %v", requests, err)
	}
}

func TestBrokerKeepsRequestPendingWhenResponseCannotBeRecorded(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	events := event.NewBroker("session", entry.NewMemoryStore())
	defer events.Close()

	writeErr := errors.New("disk full")
	committer := &controlledCommitter{Committer: events, failType: interaction.AnsweredEntryType, err: writeErr}

	broker := interaction.NewBroker(ctx, "session", committer)
	defer broker.Close()

	subscription := subscribe(t, events)

	finished := askAsync(ctx, broker)

	request := receiveRequest(t, subscription)
	if err := broker.Respond(ctx, request.ID, interaction.Answer{Text: "yes"}); !errors.Is(err, writeErr) {
		t.Fatalf("failed answer = %v, want write failure", err)
	}

	if requests, err := broker.Pending(ctx); err != nil || len(requests) != 1 {
		t.Fatalf("pending after write failure = %+v, %v", requests, err)
	}

	committer.failType = ""

	if err := broker.Respond(ctx, request.ID, interaction.Answer{Text: "yes"}); err != nil {
		t.Fatal(err)
	}

	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

func TestBrokerCommittedResponseWinsCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	events := event.NewBroker("session", entry.NewMemoryStore())
	defer events.Close()

	committer := &controlledCommitter{Committer: events, onAnswer: cancel}

	broker := interaction.NewBroker(t.Context(), "session", committer)
	defer broker.Close()

	subscription := subscribe(t, events)

	finished := make(chan error, 1)
	go func() {
		answer, err := broker.Ask(ctx, "execution", interaction.Question{Text: "Continue?"})
		if answer.Text != "yes" {
			t.Errorf("answer = %+v, want the committed response", answer)
		}

		finished <- err
	}()

	request := receiveRequest(t, subscription)
	if err := broker.Respond(t.Context(), request.ID, interaction.Answer{Text: "yes"}); err != nil {
		t.Fatal(err)
	}

	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

type controlledCommitter struct {
	interaction.Committer
	failType string
	err      error
	onAnswer func()
}

func (p *controlledCommitter) Commit(ctx context.Context, executionID, entryType string, payloads ...any) error {
	if entryType == p.failType {
		return p.err
	}

	if err := p.Committer.Commit(ctx, executionID, entryType, payloads...); err != nil {
		return err
	}

	if entryType == interaction.AnsweredEntryType && p.onAnswer != nil {
		p.onAnswer()
	}

	return nil
}

func subscribe(t *testing.T, events event.Broker) event.Subscription {
	t.Helper()

	subscription, err := events.Subscribe(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(subscription.Close)

	return subscription
}

func askAsync(ctx context.Context, broker interaction.Prompter) <-chan error {
	finished := make(chan error, 1)
	go func() {
		_, err := broker.Ask(ctx, "execution", interaction.Question{Text: "Continue?"})
		finished <- err
	}()

	return finished
}

func receiveRequest(t *testing.T, subscription event.Subscription) interaction.Request {
	t.Helper()

	select {
	case value, open := <-subscription.Events():
		if !open {
			t.Fatalf("subscription closed while waiting for a request: %v", subscription.Err())
		}

		if value.Type != interaction.RequestedEntryType {
			t.Fatalf("event type = %q, want a request", value.Type)
		}

		var request interaction.Request
		if err := json.Unmarshal(value.Payload, &request); err != nil {
			t.Fatal(err)
		}

		return request
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for interaction")

		return interaction.Request{}
	}
}
