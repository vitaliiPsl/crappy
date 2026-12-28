package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/vitaliipsl/crappy/harness/event"
	"github.com/vitaliipsl/crappy/harness/interaction"
	"github.com/vitaliipsl/crappy/internal/client/tui/navigation"
	"github.com/vitaliipsl/crappy/internal/client/tui/routes"
	"github.com/vitaliipsl/crappy/internal/client/tui/screens/session"
	"github.com/vitaliipsl/crappy/internal/client/tui/screens/sessions"
	"github.com/vitaliipsl/crappy/internal/client/tui/theme"
)

func TestModelSignalsActivityInOtherSessions(t *testing.T) {
	screen := session.New(t.Context(), session.Services{}, "session-1")

	root := newTestModel(screen, &testPage{})
	defer root.navigator.Close()

	events := make(chan event.Event, 2)
	events <- event.Event{SessionID: "session-1", Type: interaction.NotifiedEntryType}

	events <- event.Event{SessionID: "session-2", Type: interaction.RequestedEntryType}

	close(events)

	root.events = events
	root.Update(tea.WindowSizeMsg{Width: 100, Height: 20})

	_, next := root.Update(root.waitForEvent())
	if strings.Contains(root.View().Content, "New activity") {
		t.Fatal("active session received a duplicate alert")
	}

	_, next = root.Update(next())
	if !strings.Contains(root.View().Content, "New activity · Ctrl+P") {
		t.Fatal("missing activity indicator for another session")
	}

	if message := next(); message != nil {
		t.Fatalf("closed connection produced %v", message)
	}

	root.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})

	if strings.Contains(root.View().Content, "New activity") {
		t.Fatal("opening sessions did not clear the activity indicator")
	}
}

func TestModelTogglesSessions(t *testing.T) {
	root := newTestModel(session.New(t.Context(), session.Services{}, "session-1"), sessions.New(t.Context(), sessions.Services{}, "session-1", theme.Default()))
	defer root.navigator.Close()

	toggle := func() {
		_, command := root.Update(tea.KeyPressMsg(tea.Key{Code: 'p', Mod: tea.ModCtrl}))
		root.Update(command())
	}

	toggle()

	if root.navigator.Current().Name() != routes.SessionsName {
		t.Fatalf("current route = %q, want sessions", root.navigator.Current().Name())
	}

	if root.navigator.Current().Param(routes.ParamSessionID) != "session-1" {
		t.Fatalf("session ID = %q, want session-1", root.navigator.Current().Param(routes.ParamSessionID))
	}

	toggle()

	if root.navigator.Current().Name() != routes.SessionName {
		t.Fatalf("current route = %q, want session", root.navigator.Current().Name())
	}
}

func TestModelQuitsAndClosesPages(t *testing.T) {
	sessionPage := &testPage{}
	root := newTestModel(sessionPage, &testPage{})

	_, command := root.Update(tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl}))
	if command == nil {
		t.Fatal("Ctrl+C command is nil")
	}

	if !sessionPage.closed {
		t.Fatal("Ctrl+C did not close the active page")
	}

	if _, ok := command().(tea.QuitMsg); !ok {
		t.Fatalf("Ctrl+C command returned %T, want tea.QuitMsg", command())
	}
}

func TestModelUsesAlternateScreen(t *testing.T) {
	root := newTestModel(&testPage{}, &testPage{})

	view := root.View()
	if !view.AltScreen || view.MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("View() = AltScreen:%t MouseMode:%v", view.AltScreen, view.MouseMode)
	}
}

func TestModelForwardsTerminalSize(t *testing.T) {
	sessionPage := &testPage{}
	root := newTestModel(sessionPage, &testPage{})

	root.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	if sessionPage.width != 120 || sessionPage.height != 40 {
		t.Fatalf("page size = %dx%d, want 120x40", sessionPage.width, sessionPage.height)
	}
}

func newTestModel(sessionPage, sessionsPage tea.Model) model {
	return newModel(
		theme.Default(),
		nil,
		routes.Session("session-1"),
		map[navigation.RouteName]navigation.Factory{
			routes.SessionName:  func(navigation.Route) tea.Model { return sessionPage },
			routes.SessionsName: func(navigation.Route) tea.Model { return sessionsPage },
		},
	)
}

type testPage struct {
	closed bool
	width  int
	height int
}

func (*testPage) Init() tea.Cmd {
	return nil
}

func (p *testPage) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := message.(tea.WindowSizeMsg); ok {
		p.width = size.Width
		p.height = size.Height
	}

	return p, nil
}

func (*testPage) View() tea.View {
	return tea.NewView("test")
}

func (p *testPage) Close() {
	p.closed = true
}
