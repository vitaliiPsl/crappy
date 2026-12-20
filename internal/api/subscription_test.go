package api_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"

	"github.com/vitaliipsl/crappy/internal/api"
)

func TestSubscriptionReportsUnexpectedDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stream, server := io.Pipe()

		subscription := api.NewSubscription(t.Context(), stream)
		defer subscription.Close()

		if err := server.Close(); err != nil {
			t.Fatal(err)
		}

		<-subscription.Done()

		if !errors.Is(subscription.Err(), io.EOF) {
			t.Fatalf("unexpected disconnect error = %v", subscription.Err())
		}
	})
}

func TestSubscriptionCancellationInterruptsRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		stream, server := io.Pipe()
		defer func() { _ = server.Close() }()

		subscription := api.NewSubscription(ctx, stream)
		defer subscription.Close()

		synctest.Wait()
		cancel()
		<-subscription.Done()

		if err := subscription.Err(); err != nil {
			t.Fatalf("cancellation reported a disconnect: %v", err)
		}
	})
}
