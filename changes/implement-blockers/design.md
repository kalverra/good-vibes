# Design: Make blocked runs easy to clear

## Context

Every hosted and headless turn passes through `lane.callHarness`. That is the one place that can offer an explicit
blocker protocol to workers, reviewers, fix turns, handoffs, and close-out without changing every prompt template. The
Herdr runner currently reports only `Blocked`, `Prompted`, `Agent`, and `Session` in `harness.Result`; it does not carry
a question or remedy.

`Cursor.Pending` is a resume marker, not a blocker description. It is set only when a prompt is already in flight. An
unprompted startup dialog therefore leaves no role in `Pending`, and views fall back to parsing the stop reason. The two
fields must stay separate:

- `Pending` answers "must resume settle an in-flight turn instead of prompting again?".
- The new blocker answers "who needs a person, where are they, and what should the person do?".

The `lane-recorder` design makes `recorder.SaveWith`, `recorder.Save`, and `recorder.Stop` the only lane mutation and
stop paths. Blocker writes use those seams. Its first-reason-wins halt and lane-qualified `EventStopped` remain the
rules for parallel groups.

`runview` is the only reader that assembles saved run state. The feed, status, watch, and the dashboard's saved view
must read the blocker there. The live dashboard also receives `EventStopped`. The Herdr panel already has a stop banner
with agent and resume actions, but it infers the blocker from live status and stop text and shows no structured question
or remedy.

```mermaid
flowchart LR
  RUNNER[Herdr runner] -->|Blocked, Prompted, Agent| LANE[lane]
  LANE -->|Pending only when prompted| CURSOR[cursor]
  LANE -->|free-form stop reason| STOP[run stop]
  CURSOR --> VIEW[runview: pending role]
  STOP --> PANEL[panel infers role from text]
  STOP --> TERMINAL[person copies resume command]
```

Constraints:

- A blocker is saved for prompted and unprompted turns; `Pending` keeps its current exactly-once meaning.
- A repeated block on resume must not resubmit an in-flight prompt.
- An explicit request from a headless turn can stop a run even when the harness exited cleanly and has no pane.
- Parallel reviewers may block together; the first blocked outcome in turn order supplies the stop, as today, and its
  lane and role stay attached.
- Older runs with only `Pending` and `StopReason` keep their current display fallback.
- Herdr remains optional. A display or navigation failure never changes the run result.

## Approach

### A blocker record beside the pending marker

Add a small persisted value to each cursor:

```go
type Blocker struct {
    Role     string `json:"role"`
    Agent    string `json:"agent,omitempty"`
    Question string `json:"question,omitempty"`
    Remedy   string `json:"remedy,omitempty"`
}

type Cursor struct {
    // existing fields...
    Pending string   `json:"pending,omitempty"`
    Blocker *Blocker `json:"blocker,omitempty"`
}
```

`Role` is the unqualified cursor role, such as `worker` or `reviewer-2`; `runview` adds the lane qualification. `Agent`
is the hosted agent name when one exists. `Question` describes the decision or missing information. `Remedy` is an
optional concrete action. Phase, task, step, lane, change, and run id come from the cursor and run, so the blocker does
not duplicate them on disk.

Replace `stopBlocked`'s free-form-only stop with one ordered operation:

1. `SaveWith` sets or clears `Pending` from `Prompted`, exactly as today, and writes `Blocker` for both prompted and
   unprompted results.
2. A repeated hosted block with no new explicit request preserves the saved question and remedy for that role while
   refreshing the agent name.
3. `Stop` uses a short reason such as `worker needs you: Which environment should this deploy target?`. With no explicit
   question it says `worker is blocked in Herdr agent <name>`. The resume command stays in the existing next-step line,
   not in the reason.
4. The recorder's `EventStopped` carries a copy of the stopping cursor's blocker, so the live dashboard need not read
   the state file or infer a role from text.

A successful unblocked turn clears both markers for that role. Clearing `Blocker` also happens when an unblocked result
later fails validation or exits nonzero, because the run no longer waits on that answer. Clearing `Pending` stays after
a successful result only; an error while settling a resumed turn must not cause a later prompt replay. Reviewer marker
writes remain after the reviewer goroutines join.

### An explicit request every agent can write

Add a transport-only request to `harness.Result`:

```go
type BlockRequest struct {
    Question string `json:"question"`
    Remedy   string `json:"remedy,omitempty"`
}

type Result struct {
    // existing fields...
    BlockRequest *BlockRequest // filled by callHarness, not by adapters
}
```

For each turn, `callHarness` derives a unique request path beside that turn's worktree run files, using the existing
unique transcript name:

```text
<worktree>/.good-vibes/runs/<run-id>/blockers/<turn-name>.json
```

It appends this guidance to the prompt after any built-in or custom template:

```text
## If you need a person

If a decision, permission, or missing information prevents this turn from
finishing, state the question in your normal output and write this file:
<absolute path>

{"question":"What do you need answered?","remedy":"The concrete next action"}

Then end your turn. Do not guess or start other work. Remedy is optional.
```

The path lives inside the lane's worktree, so hosted permissions and parallel lane isolation still apply. Central prompt
composition covers fresh and continued sessions and custom templates. The request file is ignored run metadata, never
part of a checkpoint or review diff.

After a turn returns without a harness error, `callHarness` reads the request path. A missing file changes nothing. A
valid file sets `Result.Blocked = true` and carries the parsed `BlockRequest`, even when the harness ended idle or a
headless process exited zero. It does not change `Prompted`: a hosted turn still blocked in its pane remains pending,
while a turn that already ended gets a fresh prompt on resume in the same saved conversation.

The JSON decoder rejects unknown fields, an empty question, and oversized text. A malformed request returns a turn error
naming the path and parse problem rather than silently dropping the agent's request. Consume a valid request when it is
read so a resume cannot apply it twice; the persisted blocker carries its contents from that point. If a process dies
between consuming the file and saving the blocker, the hosted blocked state still recovers as a generic block; tests
cover the normal stop and resume paths and this limitation is documented in Risks.

```mermaid
sequenceDiagram
  participant L as lane.callHarness
  participant A as worker or reviewer
  participant F as turn blocker file
  participant R as lane recorder
  participant P as person

  L->>A: existing prompt + request path
  A->>F: question + optional remedy
  A-->>L: blocked, idle, or clean exit
  L->>F: read and consume valid request
  L->>R: SaveWith Pending + Blocker
  L->>R: Stop with concise reason
  R-->>P: EventStopped + saved blocker
  P->>A: answer or clear the condition
  P->>L: explicit resume
  alt original prompt is still in flight
    L->>A: settle the same turn
  else turn already ended or never started
    L->>A: send the prompt once
  end
```

### One read model and actionable plain output

`runview` gains a resolved blocker with role, agent, question, remedy, lane, phase, task, and step. The sequential
cursor supplies it directly. For a group, read each lane's own blocker and qualify its role with the existing
`-p<phase>` rule; the first lane in design order is the run-level answer. Keep `View.Pending` unchanged for
compatibility.

The status feed adds an optional `blocker` to the run and each lane. This is additive, so the feed version stays
unchanged and older panels ignore it. The panel continues to match the blocker's role to a live labeled terminal; the
feed does not persist terminal addresses.

`status`, the stopped-run report, and plain output render the same fields:

```text
blocked: reviewer-2 in Herdr agent deep-lens-reviewer-2-phase1
question: Should the new check include generated files?
next: Answer the reviewer, then resume.
open: herdr agent focus deep-lens-reviewer-2-phase1   # multiplexer Herdr only
resume: good-vibes implement deep-lens --run 20261124-140020-deep-lens
```

The `open` line appears only when an agent name and multiplexer Herdr are present. Desktop output points to the panel's
**Open** action instead. A headless blocker omits navigation and keeps its session and resume behavior. With no saved
blocker, these surfaces keep today's stop-reason and pending-role fallback.

The dashboard and watch show the question and remedy beside the stopped role. The dashboard's existing attach key still
opens the selected harness session when one exists; no automatic focus or resume is added.

### Herdr recovery in one banner

The desktop panel's stop banner reads `run.blocker` first, then its current live-agent fallback. It shows:

- `<Role> needs you` plus phase and task when available;
- the full question and remedy as wrapped text rather than a truncated stop reason;
- **Open <role>** beside **Resume**.

**Open** uses Herdr's explicit `terminal.show` command when the matched agent has a native pane, and `terminal.peek`
when it is a sub-agent without one. This is a person-initiated focus change, so it does not violate the runner's
no-focus-stealing rule. **Resume** keeps the existing idle-shell-or-new-tab behavior and exact feed command.

Herdr's existing blocked-agent toast already opens the agent that reported blocked. The run-level stop notification now
carries the concise question or generic block reason instead of resume instructions. An explicit request whose agent
already ended still notifies through the run terminal; the banner supplies the direct agent action. Multiplexer Herdr
uses the same reason in its existing notification and the printed `herdr agent focus` command.

```mermaid
flowchart LR
  STATE[run or lane blocker] --> VIEW[runview]
  VIEW --> FEED[status feed]
  VIEW --> STATUS[status + stopped report]
  VIEW --> WATCH[watch + saved dashboard]
  EVENT[EventStopped] --> DASH[live dashboard]
  FEED --> BANNER[Herdr stop banner]
  BANNER -->|terminal.show or peek| AGENT[blocked agent]
  BANNER -->|existing resume action| RESUME[resume]
```

### Rejected options

- **Parse the last transcript lines for a question.** Agent output has no stable shape, and a parser would invent
  questions from ordinary prose. The explicit file is small and works for every harness.
- **Add a blocker-writing CLI.** Agents would need the main project directory and run identity, and a concurrent CLI
  write could race the run's save lock. A per-turn file inside the lane worktree needs neither.
- **Extend `Pending` into a struct.** That would mix prompt replay with display data and make old resume behavior harder
  to preserve. Separate fields keep the invariant visible.
- **Let each view infer the blocked role.** That preserves today's stop-text parsing and lane drift. `runview` owns one
  resolved answer.
- **Automatically resume when blocked status clears.** A status transition cannot prove that a person answered the
  question or approved the permission. Resume stays explicit.

## Verification

- **Explicit headless request.** A fake worker writes a valid request and exits zero. The run stops with the question,
  remedy, role, phase, and task; no checkpoint is written. Resume continues the saved conversation with one new prompt.
- **Hosted prompted block.** A runner returns `Blocked`, `Prompted`, and an explicit request. The record has both
  `Pending` and `Blocker`; resume settles the same turn and sends no second prompt. A second block preserves the
  question, and a successful unblocked result clears both markers.
- **Hosted unprompted block.** A startup dialog saves the blocker but no `Pending`; resume sends the prompt once after
  the dialog clears.
- **Request protocol.** Cover missing file, valid request without remedy, malformed JSON, unknown fields, empty and
  oversized questions, consumed-file behavior, custom prompts, fix turns, reviewers, handoffs, and close-out. Prove the
  file stays inside the correct lane worktree and out of the tree diff.
- **Parallel blockers.** Two reviewers and two group lanes block. The first outcome in the existing order owns the stop
  reason, its recorder emits the matching blocker, and `runview` qualifies the correct lane role. Run under the race
  detector.
- **Read model and compatibility.** Runview and feed tests cover sequential, lane, and old pending-only records. The
  feed golden gains the optional blocker without a version bump. Status and stopped-report tests pin question, remedy,
  navigation, and resume output.
- **Terminal surfaces.** Dashboard tests render an `EventStopped` blocker and preserve attach behavior; watch tests
  render the saved blocker. Plain and multiplexer output tests pin the open hint only where supported.
- **Herdr panel.** Exercise blocker-first rendering, legacy fallback, wrapped question/remedy, native-pane Open,
  sub-agent peek, and Resume through the mod driver where possible. Run `herdr-app check` on the installed mod.
- **Manual desktop pass.** Block a real hosted worker, receive the notification, use **Open** to reach its actual pane,
  answer it, and resume from the banner. Repeat for an explicit request that ended idle and for a parallel reviewer.
  Confirm no focus move occurs until the person clicks.
- Run `go test -race ./...`, `golangci-lint run ./...`, and `good-vibes docs lint`.

## Risks

- **Prompt replay.** Confusing `Blocker` with `Pending` could send an in-flight prompt twice. Separate fields and the
  prompted/unprompted resume tests pin the invariant.
- **Lost explicit request on a crash.** Consuming the file before the blocker save leaves a small crash window. A hosted
  run still recovers through blocked status, but the question text could be lost. Keep the request in the transcript as
  well, and test the normal persisted path; a later durable inbox can close this without changing the UX.
- **Stale blocker after a different failure.** Clear the blocker on every unblocked turn result, including a later
  validation failure, while leaving `Pending` alone on settle errors. Tests cover this transition.
- **Concurrent marker writes.** Reviewer goroutines must not save cursors directly. All marker changes go through the
  lane recorder after the join, with parallel and race tests.
- **Malformed or huge request text.** Strict decoding and size limits turn it into a visible turn error instead of
  corrupting state or flooding the feed.
- **Wrong pane or focus theft.** The panel matches the run label and lane-qualified role, uses an explicit click, and
  falls back to peek for a sub-agent. Automated matching tests plus the desktop pass cover navigation.
- **Older panels and runs.** Optional feed fields and the existing pending/stop-reason fallback preserve both. Setup
  tests still pin the embedded panel to the current feed version.

## TODO

### Phase 1: Raise and persist one structured blocker

Complexity: high (adds an agent protocol and joins prompt replay, recorder stops, reviewer concurrency, and lane state)
Risk: high (a mistake can duplicate a live turn or lose blocker state; hosted, headless, resume, and race tests cover
the critical paths, but crash recovery is only partly testable)

- [x] Add the explicit per-turn blocker request through `callHarness`, the cursor's separate `Blocker` and `Pending`
      lifecycle, blocker-aware recorder stops and `EventStopped`, and successful-turn clearing. Cover explicit headless
      requests, prompted and unprompted hosted blocks, repeated blocks, malformed requests, custom prompts, and parallel
      reviewers and lanes. Add `Blocker` to `GLOSSARY.md` and update the blocker and resume sections of
      `docs/concepts/orchestrated-runs.md`. Amend `ARCHITECTURE.md`'s **Orchestration and adapters** section for
      orchestration's blocker coordination and the recorder's blocker event.

### Phase 2: Put the question and recovery action in every view

Complexity: high (carries one resolved blocker through runview, feed, CLI, live and saved terminal views, and Herdr
navigation without reintroducing stop-text inference) Risk: high (persistent and wire state affect every run view, while
pane focus and notification behavior need manual desktop verification)

- [x] Resolve sequential and lane blockers in `runview`, add optional run and lane blockers to the feed without a
      version bump, and render question, remedy, supported open action, and resume in status, stopped reports, watch,
      and the dashboard. Keep old-run fallbacks and existing attach/resume semantics. Update
      `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and the run-state reference; amend
      `ARCHITECTURE.md`'s **Storage and read models** section for the resolved blocker.
- [x] Make the Herdr stop banner read the feed blocker, show wrapped question and remedy, open the exact native pane or
      sub-agent, and resume from the same banner; use the concise blocker reason in existing desktop and multiplexer
      notifications. Add mod-driver coverage, run `herdr-app check`, and perform the manual hosted recovery pass. Update
      `docs/guides/herdr.md` and amend `ARCHITECTURE.md`'s **Herdr integration** section for the panel's open/resume
      recovery flow.

## Reviews

- [x] Final review: claude@claude-opus-5-5
