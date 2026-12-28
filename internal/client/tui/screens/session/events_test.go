package session

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness"
	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/compaction"
	compactionexec "github.com/vitaliipsl/crappy/harness/compaction/executor"
	"github.com/vitaliipsl/crappy/harness/entry"
	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/client/tui/navigation"
	"github.com/vitaliipsl/crappy/internal/service"
	"github.com/vitaliipsl/crappy/internal/storage/jsonl"
)

func TestExplicitUpdateAppearsOnce(t *testing.T) {
	for _, format := range []string{"plain", "markdown"} {
		screen := New(t.Context(), Services{}, "session", WithRendering(format))
		screen.Update(tea.WindowSizeMsg{Width: 80, Height: 18})
		screen.applyEvent(executionEvent(t, interaction.NotifiedEntryType, "run", interaction.Notification{Message: "Deployment live"}))

		if view := ansi.Strip(screen.View().Content); strings.Count(view, "Deployment live") != 1 {
			t.Fatalf("missing update in %s: %q", format, view)
		}

		screen.Close()
	}
}

func TestMalformedInteractionLeavesPromptOpen(t *testing.T) {
	screen := New(t.Context(), Services{}, "session")
	defer screen.Close()

	request := interaction.Request{ID: "question", Question: interaction.Question{Text: "Continue?"}}
	screen.applyEvent(executionEvent(t, interaction.RequestedEntryType, "run", request))
	screen.applyEvent(executionEvent(t, interaction.AnsweredEntryType, "run", "invalid response"))

	if screen.notice == nil || screen.prompt.Current().ID != request.ID {
		t.Fatalf("notice = %v, prompt = %+v", screen.notice, screen.prompt.Current())
	}
}

func TestRunningFeedbackSurvivesReplayAndResetsOnResume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := New(t.Context(), Services{}, "session")
		defer screen.Close()

		screen.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

		running := executionEvent(t, execution.EntryType, "run", execution.Record{Status: execution.Running})
		stream := event.NewSubscription(t.Context())
		stream.Start(0, []entry.Entry{{
			ID: 1, ExecutionID: "run", Type: running.Type, Payload: running.Payload,
			CreatedAt: time.Now().Add(-92 * time.Second),
		}})
		screen.subscription = stream

		tick := screen.applyEvent(<-stream.Events())

		before := ansi.Strip(screen.statusView())
		if !strings.HasSuffix(before, "Working · 1m 32s") {
			t.Fatalf("replayed status = %q", before)
		}

		frame := tick()
		if _, ok := frame.(navigation.BroadcastMessage); !ok {
			t.Fatal("spinner would stop when opening another screen")
		}

		_, next := screen.Update(frame)
		if next == nil || ansi.Strip(screen.statusView()) == before {
			t.Fatal("spinner did not advance")
		}

		screen.applyEvent(executionEvent(t, execution.EntryType, "run", execution.Record{Status: execution.Interrupted}))

		running.CreatedAt = time.Now()
		resumed := screen.applyEvent(running)

		if status := ansi.Strip(screen.statusView()); !strings.HasSuffix(status, "Working · 0s") {
			t.Fatalf("resumed status = %q", status)
		}

		if _, command := screen.Update(next()); command != nil {
			t.Fatal("stale tick started another spinner after resume")
		}

		screen.applyEvent(executionEvent(t, execution.EntryType, "run", execution.Record{Status: execution.Completed}))

		if _, command := screen.Update(resumed()); command != nil {
			t.Fatal("spinner continued after completion")
		}
	})
}

func TestExecutionOutcomesStayWithTheirResponses(t *testing.T) {
	screen := New(t.Context(), Services{}, "session")
	defer screen.Close()

	screen.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	applyStatus(t, screen, "first", execution.Running, start.Add(-time.Hour))
	applyStatus(t, screen, "first", execution.Interrupted, start.Add(-time.Minute))
	applyStatus(t, screen, "first", execution.Running, start)
	screen.applyEvent(executionEvent(t, agent.MessageEntryType, "first", kit.NewModelMessage(kit.NewTextContent("Done"))))
	applyStatus(t, screen, "first", execution.Completed, start.Add(92*time.Second))
	applyStatus(t, screen, "second", execution.Running, start.Add(5*time.Minute))
	screen.applyEvent(executionEvent(t, agent.MessageEntryType, "second", kit.NewUserMessage(kit.NewTextContent("Next"))))
	applyStatus(t, screen, "second", execution.Failed, start.Add(6*time.Minute))

	view := ansi.Strip(screen.View().Content)
	answer := strings.Index(view, "Done")
	duration := strings.Index(view, "Completed · 1m 32s")
	next := strings.Index(view, "Next")

	failure := strings.Index(view, "Failed · 1m 0s")
	if answer < 0 || duration <= answer || next <= duration || failure <= next || strings.Contains(view, "Interrupted") {
		t.Fatalf("unexpected execution outcomes: %q", view)
	}
}

func TestUsageRebuildsFromJournal(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	storage, err := jsonl.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	h := harness.New(storage)
	t.Cleanup(func() { _ = h.Shutdown(context.Background()) })

	opened, err := h.CreateSession(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}

	measured := func(text string, usage kit.Usage) kit.Message {
		message := kit.NewModelMessage(kit.NewTextContent(text))
		message.Usage = usage

		return message
	}

	records := []struct {
		executionID string
		entryType   string
		payload     any
	}{
		{"first", execution.EntryType, execution.Record{Status: execution.Running, Executor: agent.ExecutorName}},
		{"first", agent.MessageEntryType, kit.NewUserMessage(kit.NewTextContent("question"))},
		{"first", compaction.EntryType, compaction.Compaction{Usage: kit.Usage{InputTokens: 50, OutputTokens: 10}}},
		{"first", agent.MessageEntryType, measured("answer", kit.Usage{InputTokens: 1200, OutputTokens: 200, CacheReadTokens: 100})},
		{"first", execution.EntryType, execution.Record{Status: execution.Completed}},
		{"manual", execution.EntryType, execution.Record{Status: execution.Running, Executor: compactionexec.ExecutorName}},
		{"manual", compaction.EntryType, compaction.Compaction{Usage: kit.Usage{InputTokens: 300, OutputTokens: 40}}},
		{"manual", execution.EntryType, execution.Record{Status: execution.Completed}},
		{"second", execution.EntryType, execution.Record{Status: execution.Running, Executor: agent.ExecutorName}},
		{"second", agent.MessageEntryType, measured("reply", kit.Usage{InputTokens: 400, OutputTokens: 60})},
		{"second", execution.EntryType, execution.Record{Status: execution.Completed}},
	}
	for _, record := range records {
		if err := opened.Commit(ctx, record.executionID, record.entryType, record.payload); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		screen := New(ctx, Services{Sessions: service.NewSessions(h, storage.SessionStore())}, opened.ID())
		screen.Update(screen.subscribe()())

		for range records {
			screen.Update(screen.waitForEvent()())
		}

		screen.Close()

		if want := (kit.Usage{InputTokens: 1950, OutputTokens: 310, CacheReadTokens: 100}); screen.sessionUsage != want {
			t.Fatalf("session usage = %+v, want %+v", screen.sessionUsage, want)
		}
	}
}

func TestJournalReplayPreservesCompletedResumedResponse(t *testing.T) {
	call := kit.NewToolCall("call-1", "bash", map[string]any{"command": "go test ./..."})
	records := []struct {
		id      string
		kind    string
		payload any
	}{
		{"analysis", execution.EntryType, execution.Record{Status: execution.Queued}},
		{"analysis", execution.EntryType, execution.Record{Status: execution.Running}},
		{"analysis", agent.MessageEntryType, kit.NewUserMessage(kit.NewTextContent("Analyze repository"))},
		{"analysis", agent.MessageEntryType, kit.NewModelMessage(kit.NewToolCallContent(call))},
		{"analysis", agent.MessageEntryType, kit.NewToolMessage(kit.NewToolResultContent(kit.NewToolResult(call, kit.ToolOutput{}, nil)))},
		{"review", execution.EntryType, execution.Record{Status: execution.Queued}},
		{"analysis", execution.EntryType, execution.Record{Status: execution.Interrupted}},
		{"analysis", execution.EntryType, execution.Record{Status: execution.Running}},
		{"analysis", agent.MessageEntryType, kit.NewModelMessage(kit.NewTextContent("Repository analysis response"))},
		{"analysis", execution.EntryType, execution.Record{Status: execution.Completed}},
		{"review", execution.EntryType, execution.Record{Status: execution.Running}},
		{"review", agent.MessageEntryType, kit.NewUserMessage(kit.NewTextContent("Review core instructions"))},
		{"review", agent.MessageEntryType, kit.NewModelMessage(kit.NewTextContent("Instructions review response"))},
		{"review", execution.EntryType, execution.Record{Status: execution.Completed}},
	}

	for range 2 {
		screen := New(context.Background(), Services{}, "session")
		screen.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

		for _, record := range records {
			screen.applyEvent(executionEvent(t, record.kind, record.id, record.payload))
			_ = screen.View()
		}

		view := screen.View().Content
		tool := strings.Index(view, "go test ./...")
		response := strings.Index(view, "Repository analysis response")
		next := strings.Index(view, "Review core instructions")

		if tool < 0 || response <= tool || next <= response || strings.Count(view, "Repository analysis response") != 1 {
			t.Fatalf("reopening lost or reordered the resumed response: %q", view)
		}

		screen.Close()
	}
}

func TestJournalReplayShowsTruncatedResponse(t *testing.T) {
	t.Parallel()

	screen := New(t.Context(), Services{}, "session")
	defer screen.Close()

	screen.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	screen.applyEvent(executionEvent(t, execution.EntryType, "report", execution.Record{Status: execution.Running}))
	screen.applyEvent(executionEvent(t, agent.MessageEntryType, "report", kit.NewModelMessage(kit.NewTextContent("first half"))))
	screen.applyEvent(executionEvent(t, agent.FinishEntryType, "report", kit.FinishReasonMaxTokens))

	screen.applyEvent(executionEvent(t, execution.EntryType, "report", execution.Record{Status: execution.Failed, Error: "response truncated"}))

	screen.applyEvent(executionEvent(t, execution.EntryType, "next", execution.Record{Status: execution.Running}))
	screen.applyEvent(executionEvent(t, agent.MessageEntryType, "next", kit.NewUserMessage(kit.NewTextContent("Next task"))))
	screen.applyEvent(executionEvent(t, execution.EntryType, "next", execution.Record{Status: execution.Failed, Error: "connection lost"}))

	view := ansi.Strip(screen.View().Content)
	partial := strings.Index(view, "first half")
	reason := strings.Index(view, "Incomplete · response truncated")
	next := strings.Index(view, "Next task")

	failure := strings.Index(view, "Failed · connection lost")
	if partial < 0 || reason <= partial || next <= reason || failure <= next || strings.Count(view, "connection lost") != 1 {
		t.Fatalf("unexpected replayed outcomes: %q", view)
	}
}

func TestCancellationOnlyShowsForStartedWork(t *testing.T) {
	screen := New(t.Context(), Services{}, "session")
	defer screen.Close()

	screen.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	applyStatus(t, screen, "active", execution.Running, start)
	applyStatus(t, screen, "queued", execution.Queued, start)
	applyStatus(t, screen, "queued", execution.Cancelled, start.Add(time.Second))
	applyStatus(t, screen, "active", execution.Cancelled, start.Add(5*time.Second))
	applyStatus(t, screen, "next", execution.Running, start.Add(6*time.Second))

	view := ansi.Strip(screen.View().Content)
	if strings.Count(view, "Cancelled") != 1 || !strings.Contains(view, "Cancelled · 5s") {
		t.Fatalf("unexpected cancellation: %q", view)
	}
}

func applyStatus(t *testing.T, screen *Model, id string, status execution.Status, at time.Time) {
	t.Helper()

	value := executionEvent(t, execution.EntryType, id, execution.Record{Status: status})
	value.CreatedAt = at
	screen.applyEvent(value)
}
