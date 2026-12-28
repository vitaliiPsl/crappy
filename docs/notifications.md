# Notifications

Both [tools](../internal/prompt/tool.go) use the session's
[interaction broker](../harness/interaction/broker.go).

| Tool | Behavior | Journal entry |
| --- | --- | --- |
| `ask_user` | Wait for the user to answer a question | `interaction.requested` |
| `notify_user` | Record an update and continue working | `interaction.notified` |

A notification carries a message. The journal entry identifies the session
and execution. The tool succeeds once the update is saved, even if no client
is connected. A failed write returns a tool error. Final replies and execution
outcomes stay in the transcript.

## Live delivery

Crappy attaches [the client registry](../internal/clients/registry.go) to
each session broker with `harness.WithSubscriber`. It forwards committed
questions, answers, cancellations, and updates to `client.Events()`.
Opening a session or replaying its journal sends no alerts.

- `AllSessions` receives interactions even when nobody has the session open.
- `SubscribedSessions` receives interactions while the connection has a
  subscription to that session.

Each client decides how to present an interaction. A connected client can
answer a question without opening the conversation. Live delivery is best
effort. A full connection buffer drops the incoming event.

## Session state

Use `client.Sessions.Subscribe` for transcript replay and live events.
The same interaction can arrive on both streams. The TUI renders the open
conversation from its transcript stream alone.

[Interaction state](../internal/service/interaction.go) is available through
`client.Interactions.Get(ctx, sessionID)` at `GET /sessions/{session}/interactions`.
It returns live pending questions and the latest saved notification, if any.
Reading it leaves inactive sessions closed. Only the notification survives a
daemon restart as part of this state.

Answer a pending question with `client.Interactions.Respond(ctx, sessionID, requestID, answer)`
at `POST /sessions/{session}/interactions/{request}/respond`.

The TUI uses `AllSessions`. A question or update elsewhere adds a Ctrl+P
indicator to the header. The [Sessions screen](../internal/client/tui/screens/sessions/preview.go)
loads visible rows on demand and refreshes them on interaction events.
A pending question takes priority over the latest update.

Offline push and desktop alerts are out of scope.
