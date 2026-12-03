# Design: End agent turns on a done file

## Context

`orchestrate` decides what each turn is; `runner` hosts the turn in Herdr and reports how it ended. `runner` cannot
import `orchestrate`, so everything a turn needs crosses on `harness.Request`.

```mermaid
flowchart TD
  L[lane.callHarness] -->|clear and name block request file,<br/>append its prompt section| R[harness.Request]
  R --> A[roleAdapter.Run]
  A -->|registerTurn: TurnEnder, pin, since| H[coreHost]
  A -->|prompt / wait| H
  H -->|remember descendants| G[settleGuard]
  H -->|hc send --wait, hc wait| HC[herdr-core]
  G -->|ps -A| PS[process table]
  G -->|TurnEnded| HE[claude / opencode turn-end readers]
  A -->|Result| L
  L -->|readBlockRequest| BR[blockers/&lt;turn&gt;.json]
  L --> V[verify]
  style G fill:#fdd,stroke:#c33
  style PS fill:#fdd,stroke:#c33
  style HE fill:#fdd,stroke:#c33
```

The parts this change touches:

- **`internal/runner/settle.go`.** `settleGuard` holds a process baseline per agent, a `turnConfirmer` per agent, the
  2-second and 15-second quiet windows, and the 10-minute background limit. `settle` loops: `watch` an idle agent, and
  if it wakes, `host.waitTurn` and watch again. `SettleOptions` is only ever set by tests.
- **`internal/runner/core.go`.** `coreHost.prompt` calls `sendTurn`, which calls `guard.remember` before `hc send`, then
  `guard.settle`. `coreHost.wait` calls `waitTurn`, then `guard.settle`. `coreHost.registerTurn` forwards to the guard.
  `waitLoop` borrows `guard.poll`.
- **`internal/runner/runner.go`.** `roleAdapter.prompt` registers the harness `TurnEnder` through the `turnRegistrar`
  interface, which only `coreHost` implements. `roleAdapter.resume` returns a pending turn as settled at once when its
  agent is idle. The multiplexer host (`legacy.go`) has no guard.
- **`internal/harness`.** `TurnEnder` and its two implementations, `claudeAdapter.TurnEnded` (`claude_ledger.go`) and
  `opencodeAdapter.TurnEnded` (`opencode_ledger.go`), exist only for the guard. `Request.Hosted` exists only so
  `claudeAdapter.Start` can disallow `claudeSelfWakeTools`, which keeps an `end_turn` record final for the reader.
- **`internal/orchestrate/blocker.go`.** `prepareBlockRequest` clears `blockers/<turn>.json` before every call,
  including a resume, and `blockRequestPrompt` appends the request section. `callHarness` reads the file after `Run`
  returns. The file lives in the lane worktree's run folder, which the turn guard ignores.

Invariants to keep:

- A successful `Result` is the lane's permission to verify. A turn-end error follows the existing failure path.
- `implement.call_timeout` bounds the whole `Run`, including every wait and nudge.
- A turn pending at resume is settled, never prompted again.
- `blocked`, `error`, and exit keep their meaning, and the blocker flow keeps its request file.
- Headless runs and the multiplexer keep their current turn end.

## Approach

### 1. Name the done file beside the block request

The lane names one done file per turn, next to the block request: `<run folder>/turns/<turn>.done`, using the same
transcript stem, so two reviewers or two lanes never share a path. Both paths travel on the request:

```go
// TurnFiles are the files an agent writes to end a hosted turn.
type TurnFiles struct {
    Done  string // written last, once all the turn's work has finished
    Block string // the block request; writing it also ends the turn
}

// Request gains:
Turn TurnFiles
```

`callHarness` fills `req.Turn` and keeps appending the block request section as today. It does not touch the done file:
only the runner knows whether a prompt is actually sent or a pending turn is resumed. Headless adapters ignore
`req.Turn`.

### 2. The runner writes the done-file instructions and clears the file

`turnRegistrar` becomes `turnFileHost`, still implemented only by `coreHost`:

```go
type turnFileHost interface {
    expectTurn(name string, files harness.TurnFiles)
}
```

When the host is a `turnFileHost` and `req.Turn.Done` is set, `roleAdapter.prompt` deletes any done file at that path,
calls `expectTurn`, and appends the done section to the prompt. Headless runs and the multiplexer never see the section,
so their prompts do not change. The section says, in substance:

> When everything this turn asked for is finished, write `<done path>` last, with one line saying what you did. Do not
> write it while a command you started is still running. You may end your turn while background work runs; you will be
> woken or asked to check. If you need a person, write the block request instead.

The file's contents are not parsed. Its existence ends the turn, so a stray format cannot fail a finished turn.

`roleAdapter.resume` calls `expectTurn` without clearing the file and without a prompt, so a done file the agent wrote
before the run stopped still counts. The reviewer templates name the verdict and, when the prompt names one, the done
file as their only writes, so a hosted reviewer that follows its template still ends the turn after its verdict.

### 3. One turn-end loop replaces the settle guard

`settleGuard` becomes `turnEnd`: per-agent `TurnFiles`, a poll interval, the nudge interval, and the nudge cap. The
process baseline, `ps` parsing, confirmers, quiet windows, and background limit are deleted.

```mermaid
stateDiagram-v2
  [*] --> Working: prompt sent
  Working --> Idle: hc reports idle or done
  Idle --> Working: status working or turn counter moves
  Idle --> Confirm: done file exists
  Confirm --> Working: next poll shows working or a moved turn
  Confirm --> [*]: next poll still idle, same turn → settled
  Idle --> [*]: block request file exists → settled, lane reads it
  Working --> [*]: hc reports blocked
  Idle --> [*]: hc reports blocked
  Idle --> Nudged: idle without either file for NudgeAfter
  Nudged --> Working: nudge sent as a new turn
  Idle --> [*]: nudges reach MaxNudges → errNoDoneFile
```

```go
type SettleOptions struct {
    Poll       time.Duration // default 1s
    NudgeAfter time.Duration // default 3m of continuous idle without a file
    MaxNudges  int           // default 5 per turn; negative disables the wait
}
```

`coreHost.prompt` and `coreHost.wait` both end in `turnEnd.settle(ctx, host, name, info)`:

```mermaid
flowchart TD
  S[info from hc] --> B{blocked?}
  B -->|yes| RB[return info]
  B -->|no| W{working?}
  W -->|yes| WT[host.waitTurn] --> S
  W -->|no, idle or done| F{block file?}
  F -->|yes| RS[return info]
  F -->|no| D{done file?}
  D -->|yes| P[poll once more]
  P -->|still idle, same turn| RS
  P -->|woke| S
  D -->|no| T{idle ≥ NudgeAfter?}
  T -->|no| SL[sleep Poll, hc get] --> S
  T -->|yes, nudges < max| N[send nudge with sendTurn] --> S
  T -->|yes, nudges = max| E[errNoDoneFile]
```

The one extra poll after the done file appears replaces the quiet window, at the cost of one second. It catches a quick
wake. An agent that reports working again after the file, as OpenCode does while it writes its final message, is settled
again by the lane's finish step instead of failing the turn. The idle clock restarts whenever the agent works, so an
agent woken by its own finished background job is never nudged in the middle of real work.

A nudge is an ordinary turn sent through `sendTurn`, so the existing lost-prompt resend applies. Its text names the done
file and says: if something you started is still running, check it, and end your turn again if it is; otherwise write
the done file. Every nudge writes one warning line through the runner's existing warning path, naming the agent and the
nudge count. `errNoDoneFile` names the role, agent, file, and nudge count, and tells the person to inspect the agent and
resume. A resume of that turn starts the loop again with a fresh nudge count.

With 3-minute nudges and a cap of 5, an agent waiting on a 10-minute test run is asked about four times and stays inside
the cap; the call timeout remains the outer bound. A harness that wakes the agent itself never needs a nudge.

A missing turn-file registration, as in tests that drive the host directly, falls back to settling at the first idle
state. That is what the multiplexer does today, and every production path through `roleAdapter` registers files.

### 4. Delete the turn-end readers and the self-wake ban

`harness.TurnEnder`, both `TurnEnded` implementations and their helpers, and their tests go away. The OpenCode export
reader stays because `SessionUsage` uses it. `claudeSelfWakeTools` and `Request.Hosted` go too: an agent may now use
`Monitor` or `ScheduleWakeup` to wait on its own background work, because only the done file ends the turn.

### Rejected options

- **Merge the done file and the block request into one outcome file.** Fewer files, but it rewrites the blocker contract
  the implement-blockers ADR set, and the lane's request parsing, for no gain in the turn end.
- **Parse a status line in the done file.** It adds a way for a finished turn to fail on format. Existence is enough.
- **Keep the quiet windows as a backstop.** The one confirming poll covers the case they guarded, and keeping them keeps
  the per-harness readers alive.
- **Have the lane check the turn counter just before verify.** The lane has no Herdr handle; the confirming poll inside
  the runner gives the same protection without a new seam.

## Verification

Standard checks: `go test ./...`, `go test -race ./internal/runner ./internal/orchestrate`, `good-vibes docs lint`, and
`good-vibes check`.

Runner tests, with a fake hc and temp files:

- A turn whose agent goes idle with the done file settles after one confirming poll, with no 2-second or 15-second wait.
- A done file written before the prompt is cleared and does not end the new turn.
- The agent writes the done file, goes idle, then the next poll shows `working`: the loop waits for that turn and
  settles only after the next idle with the file still there.
- The agent writes the done file, reports idle, then reports `working` after the settle returns: the lane's finish step
  settles that turn again and the turn succeeds.
- A block request file with no done file ends the turn; the lane still reads the request and reports a blocked turn.
- `blocked` from hc returns at once, before and after a done file exists.
- Idle without a file: a nudge is sent after `NudgeAfter`; work after the nudge resets the idle clock; the turn settles
  once the file appears.
- Idle without a file through `MaxNudges` nudges returns `errNoDoneFile` naming the role, agent, file, and count, and
  the lane treats it as a failed turn, so verify is never called.
- Simulated background work: the agent goes idle without a file, later reports `working` on its own, then writes the
  file. No nudge is sent when the wake comes before `NudgeAfter`.
- A resume of a pending idle turn whose done file exists settles without clearing it or prompting; one without the file
  enters the nudge loop.
- Context cancellation and the call timeout end the loop with their existing errors.
- The multiplexer host and headless adapters get no done section in the prompt and settle as before.
- A lost nudge is resent once through the existing lost-prompt path.

Orchestration tests:

- `callHarness` sets distinct `Turn.Done` and `Turn.Block` paths per turn, reviewer, and lane.
- The turn guard ignores the done file for a reviewer and a close-out turn, as it ignores block requests.
- Every default reviewer prompt allows the done file and names it as written last, with no exclusive-write wording that
  conflicts with the done section.

Harness tests: Claude hosted starts no longer pass `--disallowedTools`; `TurnEnder` tests are gone with the code.

Live checks, in a disposable repository with an isolated Herdr core session (`HC_SESSION` and scratch XDG paths), never
the person's running core:

1. An OpenCode worker turn that runs a short shell command settles within seconds of writing its done file. The pty
   daemon that stays behind has no effect.
2. A Claude worker turn that starts a 5-minute background test and ends its turn is woken by Claude Code, or nudged, and
   verify starts only after it writes the done file.
3. The same with OpenCode. Record whether OpenCode wakes the agent itself or the nudge brings it back.
4. An agent told not to write the file fails after the nudge cap with `errNoDoneFile`, and verify does not run.

Checks 1 and 3 failed against OpenCode v2.4.4 for the status reasons in Risks; checks 2 and 4 passed.

## Risks

- **An agent writes the done file too early.** Verify can then race its background work, which the process guard only
  partly prevented. The prompt says to write it last; the confirming poll catches an immediate wake, but not one that
  starts after the poll. Live check 2 watches this in a real harness.
- **OpenCode's status is not a reliable turn-end signal.** Live check 1 saw OpenCode report `blocked` while a normal
  shell tool ran, so the loop returned a blocked turn before the done file; that transient block is still not handled.
  Live check 3 saw OpenCode wake itself when its background job finished, write the done file, report idle, and then
  report working while it wrote its final message. The confirming poll misses that, so the lane's finish step settles
  the working agent again and waits out its done turn instead of failing it.
- **An agent never writes the file.** It costs nudges and then a failed turn instead of a silent pass. The warning lines
  and the error name the file, so the cause is visible. If a model ignores the instruction often, `MaxNudges` turns that
  into a loud failure rather than slow runs.
- **A harness does not wake the agent when background work ends.** The nudge then is the only way back, and the turn
  takes up to `NudgeAfter` longer than the work. Live check 3 tells us whether OpenCode needs a shorter interval.
- **A nudge lands while a person is typing in the agent.** `hc send` already waits for a person's draft, so it is
  delayed, not lost.
- **Re-enabling Claude's self-wake tools.** An agent can schedule work that wakes it after the done file. The confirming
  poll catches a quick wake; a long schedule is the same "too early" risk above.
- **Deleting the readers removes a fast confirmation that worked.** Turns now settle on the done file plus one poll,
  which is as fast as the confirmed path was, so nothing is lost in the common case.

## TODO

### Phase 1: End hosted turns on a done file

Complexity: high (The turn end crosses orchestrate and runner, and must keep resume, blocker, call-timeout, and
verify-permission contracts while the settle guard is removed.)

Risk: high (Every desktop run's turn end changes; fakes cover the state machine, but real harness wake behavior and
agents' compliance need live checks.)

- [x] Add `harness.TurnFiles` on the request and have `callHarness` name the done file beside the block request. Replace
      the settle guard's process diff, quiet windows, background limit, and `TurnEnder` registration with the turn-end
      loop: the runner clears the file and appends the done section before a prompt, settles on the done file after one
      confirming poll or on the block request file, and resumes a pending turn without clearing its file. Delete
      `harness.TurnEnder` and both readers. Cover the runner, resume, blocker, and orchestration cases in Verification,
      add **Done file** to `GLOSSARY.md`, and rewrite the turn-end text in `docs/guides/herdr.md` and
      `docs/concepts/orchestrated-runs.md`.
- [x] Add nudges: after `NudgeAfter` of continuous idle without either file, send the nudge as a turn, warn once per
      nudge, and return `errNoDoneFile` at `MaxNudges`. Cover the idle-clock reset, background wake, cap, lost nudge,
      and no-verify failure cases, and document nudges and the failure in both docs.
- [x] Remove `claudeSelfWakeTools` and `Request.Hosted`, update the Claude start tests, and drop the self-wake row from
      `docs/concepts/orchestrated-runs.md`. Run the four live checks in an isolated Herdr core and record the OpenCode
      wake result in the phase handoff.

## Reviews

- [x] Final review: claude@claude-opus-5-5
