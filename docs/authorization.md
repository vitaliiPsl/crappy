# Authorization foundation

Crappy enforces [authorization policy](../internal/authorization/policy.go)
on each tool call. The harness provides contributors and interactions.
Crappy owns the decisions.

**Until model review is available, `review` asks the user.** With no
configuration, every tool call waits for approval, including `ask_user`
and `notify_user`. Unattended executions can wait for a client to connect.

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
| `review` | Ask the user for now. A future model reviewer may allow, deny or ask. |

Look up the registered tool name exactly, including case. An explicit entry
wins. Otherwise use `default`, which is `review` when omitted. Support
`review`, `ask` and `deny` as defaults so new tools never inherit an
unconditional grant. Reject duplicate keys, empty names, patterns and
invalid decisions at startup. A configured MCP tool may be offline.
Only user-controlled settings supply rules. Repository instructions and
tool output cannot change them.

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
to the model as user messages. Record their origin where Crappy creates
each input. A message role, a prefix in its text, or a client connection ID
cannot establish who authorized an action.

| Source | Use in review |
| --- | --- |
| User-controlled policy | Standing permissions and restrictions |
| Direct request or steering from a trusted user | Task instructions, corrections and revocations |
| Answer to a question | Evidence scoped to the original question |
| Schedule firing | Reference to the original delegation and this occurrence |
| Background job completion | Status and a link to the work that started it |
| Repository instructions, skills, memory, model output and tool results | Context only, excluded from the initial reviewer input by default |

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

For `ask` and `review` the [interaction broker](notifications.md) shows
the tool name and its JSON arguments. Only **Allow once** (`choice_id` =
`allow`) on that pending request authorizes the call. Denial, free text,
cancellation and prompt errors leave the tool untouched.

Crappy rejects the call if the arguments change while approval is pending.
Tools own target resolution. A symlink can point to a different file
without changing the path in the arguments, which this check cannot detect.

**Check** — Deny a background command and verify no job exists. Approve
one edit and verify only that edit runs. Change its target and confirm a
new prompt appears. Exercise `review` with the temporary `ask` fallback.

### 3. Preserve input origin

Start with a single execution. Have Crappy assign an origin to each input
at the service or dispatcher boundary. Keep origin separate from how the
input was delivered. Both a person and a job can steer a running agent.

- Reuse [execution.Request](../harness/execution/execution.go) and its
  persisted input. Keep Crappy's source names and reference IDs in Crappy.
  The harness only needs to carry opaque metadata if the current path loses it.
- Persist the origin together with the queued input. For [steering](../harness/session/steering.go)
  accepted into a running execution, persist it with the message when
  [the executor](../harness/agent/executor.go) applies it. Preserve it if
  steering falls back to the queue.
- Keep provider messages and the client request format unchanged. Treat
  missing origin as unknown. Never infer it from historical message text.

**Check** — Copy a scheduled request or job notification verbatim into a
client request. Execute and steer should both record the client as the
source. The original automated inputs should retain their own origins.
Exercise both steering paths and a failed journal write. Verify the model
sees the same content as before and resume never duplicates an input.

### 4. Link automated work to its source

Record how a schedule was created. A [client-created schedule](../internal/service/schedule.go)
and an [agent-created schedule](../internal/schedule/tools.go) have different
origins. For the latter, link to the creating execution and the instructions
available at creation. Keep that link separate from the [last dispatched
execution](../internal/schedule/manager.go). Identify a firing by schedule ID
and due time.

Carry the originating execution ID and job ID through [background work](../internal/background/tool.go).
A completion may arrive while another task is active in the same session.
It must never transfer authority between those tasks.

**Check** — Fire a recurring schedule twice across a restart. Both occurrences
trace to the original request. Complete a job from task A during task B and
verify B gains no permissions from A. Missing links leave authority unknown.

### 5. Reconstruct the applicable instructions

Build a read-only query in Crappy over the existing session journal. Start
from the execution being reviewed and follow its recorded links. Read original
inputs, applied steering and matched question/answer pairs in journal order.
Count an input once across execution status changes and transcript replay.

Keep later restrictions and revocations visible. Exclude unrelated requests
and queued work. An ordinary answer such as “yes” carries its question with it
and never becomes a reusable approval. Read original entries independently of
[compacted history](../harness/agent/history.go). Report missing or ambiguous
evidence explicitly.

**Check** — Compare the evidence before compaction, after compaction and after
restart. Include a later “don't push”, an unrelated queued request, a cancelled
question, and a summary that incorrectly claims approval.

### 6. Assemble one review input

At [tool invocation](../internal/authorization/contributor.go), combine the applicable
instructions with current trusted policy, the exact tool arguments and
any target the tool can resolve. Mark unknown targets explicitly. Keep
the source of each item visible. For shell commands include the command
and working directory. Omit the agent's description.
Keep raw tool results and assistant explanations out of the first version.

Build this input only for `review`. Inspect it in tests before replacing
the temporary `ask` fallback with a model call.

**Check** — Propose the same push after “push this fix”, “ask before pushing”
and “never push”. Verify the action stays identical and the evidence differs.
Repeat with a tool result claiming approval and confirm it adds no authority.

## Boundary for the first release

The remaining stages prepare reproducible reviewer input. Model integration,
remembered grants and sandboxing come later.
The initial trust assumption is a trusted local client. Remote identity needs
its own verification. Steering buffered in memory can still be lost before it
is applied. A reviewer must not assume unrecorded input survived a restart.
