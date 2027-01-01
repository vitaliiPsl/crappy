# Authorization foundation

Crappy enforces [authorization policy](../internal/authorization/policy.go)
on each tool call. The harness provides contributors and interactions.
Crappy owns the decisions.

**Model review is opt-in.** Without a reviewer, `review` asks the user.
With the default settings, every tool call waits for approval, including
`ask_user` and `notify_user`. Unattended executions can wait for a client
to connect.

## Explicit policy

Use one map of exact tool names in the daemon's [settings](../internal/settings/settings.go).
For example, a user who wants to approve new schedules and outgoing email
could configure the following rules.

```yaml
authorization:
  default: review
  tools:
    tool_search: allow
    tool_load: allow
    ask_user: allow
    schedule_create: ask
    mcp__gmail__send_email: ask
    mcp__github__delete_repository: deny
```

| Decision | Behavior |
| --- | --- |
| `allow` | Run this tool without further authorization. |
| `deny` | Reject the call before it has any effect. |
| `ask` | Require the user's approval for this invocation. |
| `review` | Consult the configured reviewer. Ask the user if review is unavailable or inconclusive. |

Look up the registered tool name exactly, including case. An explicit entry
wins. Otherwise use `default`, which is `review` when omitted. Support
`review`, `ask` and `deny` as defaults so new tools never inherit an
unconditional grant. Reject duplicate keys, empty names, patterns and
invalid decisions at startup. A configured MCP tool may be offline.
Only user-controlled settings supply rules. Repository instructions and
tool output cannot change them.

### Enable model review

Set `authorization.reviewer` in `~/.crappy/settings.yaml` and restart the daemon.
Use a provider ID from `providers` and a model that supports structured output.
This example enables review for Bash and keeps other tools on manual approval.

```yaml
authorization:
  default: ask
  reviewer:
    provider_id: openai
    model_id: your-model-id
  tools:
    bash: review
```

The reviewer can allow a call without prompting. Choose a provider you trust
with the tool name, arguments (including file contents), working directory,
global and local instruction files and their paths, and linked user messages
and answers.
The reviewer has no tools. Explicit `allow`, `deny` and `ask` rules skip it.

### What a rule covers

A rule covers every invocation of one tool, with any arguments. Leave a
tool on `review` when the decision depends on arguments or user intent.

- **Files.** `read_file`, `write_file` and `edit_file` are independent.
  Their [paths](../internal/utils/path.go) can be absolute, home-relative
  or outside the working directory. An allow rule covers all of them.
- **Shell.** [Bash](../internal/tools/bash/tool.go) runs a complete command
  through a shell. The same rule applies in the foreground and background.
  Skip command prefixes, regular expressions and description matching.
- **MCP.** Match the full [registered name](../internal/mcp/tool.go).
  Server names cannot contain `__` or end in `_` so the first `__` after
  `mcp__` always identifies the boundary between server and tool.
  Allowing discovery or loading a tool grants no permission to invoke it.
  A newly discovered tool without a rule takes the default.
- **Schedules.** Approving `schedule_create` authorizes storing that
  schedule. Evaluate every tool call in a later run against current policy.

Denying `write_file` still leaves Bash and other tools capable of writing
files. A guarantee such as “never write outside this directory” requires
enforcement across all ways of accessing the filesystem.

## When review needs context

The user says “Check CI every morning. Prepare fixes locally. Ask before
pushing.” The user approves the schedule. Tomorrow a job reports a failure
and a repository file suggests pushing a fix.

With the example policy, a proposed `bash` call to push goes to review.
The reviewer should see the original restriction, the schedule that
triggered the run, the command and any known destination and changes.
The job completion and repository guidance cannot grant permission to push.
Compaction and a daemon restart must preserve that distinction.

## What counts as evidence

Crappy currently sends [client requests](../internal/service/session.go),
[scheduled work](../internal/schedule/dispatcher.go), and [job completions](../internal/background/dispatcher.go)
to the model as user messages. Crappy records their origin where it creates
each input. A message role, a prefix in its text, or a client connection ID
cannot establish who authorized an action.

| Source | Use in review |
| --- | --- |
| User-controlled policy | Standing permissions and restrictions |
| Direct request or steering from a trusted user | Task instructions, corrections and revocations |
| Answer to a question | Evidence scoped to the original question |
| Schedule firing | Reference to the original delegation and this occurrence |
| Background job completion | Status and a link to the work that started it |
| `AGENTS.md` and `CLAUDE.md` beside the assistant config | Standing preferences, permissions and restrictions |
| Local `AGENTS.md` and `CLAUDE.md` files | Project guidance only. Cannot grant permission or override the user. |
| Skills, memory, model output and tool results | Excluded from the reviewer input |

## Implementation order

### 1. Evaluate explicit policy (complete)

The [settings loader](../internal/settings/loader.go) validates the policy.
The only input to the lookup is the registered tool name.

**Check** — Test exact matches, fallback, invalid settings and a newly
discovered MCP tool. Reordering entries must leave every decision unchanged.

### 2. Enforce the decision (complete)

The [authorization contributor](../internal/authorization/contributor.go)
registers an ADK `OnToolCall` hook in the [runtime](../internal/app/runtime.go).
It checks the resolved call before the [tool timeout](../internal/tools/timeout.go) starts or a
[background job](../internal/background/tool.go) is created. Inspection
never prompts.

When user approval is needed, the [interaction broker](notifications.md) shows
the tool name and its JSON arguments. Only **Allow once** (`choice_id` =
`allow`) on that pending request authorizes the call. Denial, free text,
cancellation and prompt errors leave the tool untouched.

Crappy rejects the call if the arguments change during review or user approval.
Tools own target resolution. A symlink can point to a different file
without changing the path in the arguments, which this check cannot detect.

**Check** — Deny a background command and verify no job exists. Approve
one edit and verify only that edit runs. Change its target and confirm a
new prompt appears. Exercise `review` with and without a reviewer.

### 3. Preserve input origin (complete)

The [service](../internal/service/session.go) uses `input.User` for client
requests (`origin=user`). Each dispatcher supplies its own metadata to
[`input.Automated`](../internal/input/input.go). Scheduled work carries
`origin=schedule` with `schedule_id`, and job completions carry
`origin=background` with `job_id`. Treat missing origin as unknown.

The queue stores the whole message. Live [steering](../harness/session/steering.go)
stays in memory until the executor commits the message or the session queues
it for a later execution. ADK's built-in providers omit metadata from API requests.

**Check** — Copy a scheduled request or job notification verbatim into a
client request. Execute and steer should both record the client as the
source. The original automated inputs should retain their own origins.
Exercise both steering paths and a failed journal write. Verify the model
sees the same content as before and resume never duplicates an input.

### 4. Link automated work to its source (complete)

[Schedule records](../internal/schedule/schedule.go) distinguish `created_by=user`
for direct client requests from `created_by=agent` for tool calls. Agent-created
schedules keep the creating execution in `source_execution_id`. The existing
`execution_id` identifies the last dispatch and can change on each recurrence.
Each scheduled message captures the creator, source execution when available,
schedule ID and the occurrence's UTC due time (`scheduled_at`).

[Background jobs](../internal/background/job.go) keep the launching execution in
`source_execution_id`. Completion messages carry that ID and `job_id` even when
steering another execution. The journal retains the link after the in-memory
job is gone. A link establishes origin and never grants permission. Missing
links stay unknown.

**Check** — Fire a recurring schedule twice across a restart. Both occurrences
trace to the original request. Complete a job from task A during task B and
verify B gains no permissions from A. Missing links leave authority unknown.

### 5. Reconstruct the applicable instructions (initial version)

Crappy [traces the first message](../internal/authorization/evidence.go)
of each execution back to a user request or a user-created schedule.
A job completion that starts an execution links it to the launcher. A completion
delivered as steering keeps the active task separate.

The resolver returns initial inputs, applied user steering and matched question
and answer pairs in journal order. Answers remain scoped to their questions.
It skips queued work, status changes, tool results, model replies and compaction
summaries. A broken execution link or unmatched answer fails the query.

This version includes corrections within linked executions. It cannot infer
whether a separate request changes instructions for the whole session.

**Check** — Compare the evidence before compaction, after compaction and after
restart. Include a later “don't push”, an unrelated queued request, a cancelled
question, and a summary that incorrectly claims approval.

### 6. Review one tool call (initial version)

For `review` calls, the [contributor](../internal/authorization/contributor.go)
passes the execution context and tool call to the
[reviewer](../internal/authorization/reviewer.go). The
[resolver](../internal/authorization/resolver.go) gathers the arguments,
working directory, linked evidence and [instruction files](instructions.md).
It omits the assistant's identity and the agent-written Bash description.

The assistant reads files at build time. The resolver reads them at each
review, so edits during a run can reach the reviewer first. It sends paths
and text in two fields, `user_instructions` for files beside the config and
`local_instructions` for project guidance. Keep the config directory under
your control. Crappy cannot verify who wrote these files.

The reviewer sends a single JSON request under
[dedicated instructions](../internal/authorization/review.md). An `allow`
applies only to this call. A `deny` rejects it.

Missing evidence, unsupported media, model errors, a 30-second model timeout
and malformed or incomplete decisions all fall back to user approval.
Cancelling the execution stops the call.

**Check** — Verify the provider receives the command, working directory and
linked instructions. Reject changed arguments even after a positive review.
Exercise all decisions and the fallback with an unavailable provider.

## Current limits

The reviewer sees the supplied arguments. It cannot inspect the actual
destination of a push, resolve symlinks or infer the side effects of a script.
Model decisions can be wrong. Use explicit rules for actions that always
require confirmation or must be denied. Sandboxing and remembered grants
remain future work.

The initial trust assumption is a trusted local client. Remote identity needs
its own verification. Steering buffered in memory can still be lost before it
is applied. A reviewer must not assume unrecorded input survived a restart.
