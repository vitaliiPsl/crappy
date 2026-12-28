package prompt_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/prompt"
)

func TestNotifyUserRecordsNonemptyMessage(t *testing.T) {
	ctx := t.Context()
	store := entry.NewMemoryStore()

	events := event.NewBroker("session", store)
	defer events.Close()

	broker := interaction.NewBroker(ctx, "session", events)
	defer broker.Close()

	tool := prompt.NewNotifyTool(broker, "execution")
	send := func(text string) error {
		_, err := tool.Execute(kit.NewRunContext(ctx), kit.NewToolCall("call", prompt.NotifyToolName, map[string]any{"message": text}))

		return err
	}

	if err := send("  "); err == nil {
		t.Fatal("empty notification accepted")
	}

	if err := send("  Deployed  "); err != nil {
		t.Fatal(err)
	}

	entries, err := store.List(ctx, "session", 0)
	if err != nil || len(entries) != 1 || entries[0].ExecutionID != "execution" || entries[0].Type != interaction.NotifiedEntryType {
		t.Fatalf("entries = %+v, %v", entries, err)
	}

	var notification interaction.Notification
	if err := json.Unmarshal(entries[0].Payload, &notification); err != nil || notification.Message != "Deployed" {
		t.Fatalf("notification = %+v, %v", notification, err)
	}

	events.Close()

	if err := send("Failed"); !errors.Is(err, event.ErrClosed) {
		t.Fatalf("failed commit = %v", err)
	}
}
