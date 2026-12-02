---
id: adr-optimize-worker-context
title: Optimize worker sessions and prompt context
type: decision
summary: First, make the Herdr runner session-aware.
area: orchestration
closed: "2026-11-04"
---

# Optimize worker sessions and prompt context

## Context

In the latest three-phase, ten-task `implement` run (`20261104-011729-herdr-panel-consolidate`), the worker agent
started Task 1 with a 31.8k-token context window
($0.04) and ended Phase 3 handoff with a 511.2k-token context window ($0.92). The phase reviewer grew from 91.0k tokens
in Phase 1 to 169.3k tokens in Phase 3.

Four compounding issues caused this bloat:

1. **The Herdr runner never reports or resets sessions.** The orchestrator clears worker and reviewer session IDs at
   phase boundaries, and task-scoped reviewers get a new session key per task. It relies on recorded session IDs to omit
   static documents on follow-up turns. The Herdr adapter always returns an empty session ID and reuses one live
   terminal per role for the whole run, so two things break at once:
   - The orchestrator treats every turn as a new conversation and injects the full proposal, design, and latest handoff
     (~25 KB / ~6.5k tokens) on all 13 worker turns and all 3 reviewer turns.
   - The terminal never clears its conversation, so one worker conversation holds 13 copies of the static documents plus
     every file read, edit diff, and test output across all 10 tasks and 3 phases. The orchestrator's "new session" at
     phase and task boundaries never happens.
2. **Multi-task worker sessions compound tool-call history within a phase.** Even within Phase 1 alone, the worker
   context grew from 31.8k tokens on Task 1 to 181.5k tokens by Task 3. In Phase 3, four tasks added 179k tokens of tool
   output. Each model call re-reads the earlier tasks' file reads, diffs, and test runs.
3. **Inlined designs leak the full TODO list and duplicate the proposal.** The worker prompt hides later tasks in its
   phase checklist, then appends the full design body, which contains the `## TODO` section for every phase and task. It
   also inlines the full proposal even though the design is the technical contract, and inlines handoff audit sections
   (`Done`, `Files touched`, `Run log`) when the next phase only needs deviations, open issues, and notes.
4. **Workers duplicate the binary's verification suite.** The worker prompt already says not to run `go test ./...`, but
   two nearby lines undo it: "Keep the worktree green. Run the tests yourself before you finish." and "The binary will
   also run: <verify commands>". Workers read these as a checklist and run `golangci-lint`, `go test`, and
   `good-vibes check` right before the binary runs the same commands.

Most of the savings come from actually resetting conversations (issues 1 and 2). Once workers are task-scoped, sending
static documents only once per session saves tokens only on fix rounds; the prompt trims in issue 3 matter more, because
every fresh session still pays for them.

## Goals and non-goals

**Goals:**

- Honor session boundaries in the Herdr runner. A turn with no session ID starts a fresh agent conversation. A turn that
  passes back the runner's session token reuses the live conversation, so static context is sent once per session.
- Make worker sessions task-scoped, matching the reviewer default, so tool calls from earlier tasks do not pile up
  across a phase. Fix rounds within a task keep the session.
- Trim prompt payloads: strip `## TODO` from inlined designs, omit the proposal when the design is present, and keep
  only forward-looking sections (`Deviations`, `Open issues`, `Next-phase notes`) of inlined handoffs.
- Give the phase handoff turn the phase's task list and touched files from run state and git, so a fresh worker can
  write an accurate handoff without the phase's conversation history.
- Stop workers from running the full lint and test suite that the binary runs right after the turn.

**Non-goals:**

- Changing the headless CLI harness protocol or replacing Herdr as the default interactive runner.
- A setting for phase-scoped workers. Add one if a real need shows up.
- Removing phase handoff files or changing their headings.
- Altering review cadence (`review_every`) or reviewer parallelism.

## Decision

First, make the Herdr runner session-aware. Each Herdr role tracks a logical session token. A turn with an empty session
ID on a role with a live agent stops that agent and starts a fresh one, then returns the new token. A turn that passes
back the current token reuses the live conversation, and the orchestrator omits static documents already in history. The
token is internal to the runner: it is never handed to a harness CLI as a real session ID. Because the token lives in
runner memory, a resumed Herdr run drops its saved sessions and starts each role's next session fresh, except that a
turn already in flight when the run stopped is still settled in its live terminal.

Restarting the agent is chosen over sending a harness's own reset command (`/clear`, `/new`). A restart works the same
way for every harness and guarantees an empty conversation. It costs a few seconds of agent startup per task and an
occasional startup dialog, which is small next to model time and token savings.

Second, make worker sessions task-scoped. A fresh worker session starts at each task and lives only across that task's
verify and review fix rounds. Phase-fix and handoff turns start fresh too. The handoff turn receives the phase's
approved tasks from the run's checkpoints and the files touched since the phase base, and the binary writes the
`Files touched` section itself.

Third, slim static prompt payloads for workers and reviewers. Strip `## TODO` from inlined designs, omit the proposal
whenever the design is present, and inline only the forward-looking sections of the previous handoff. Reword the worker
verify rules so workers run only targeted package tests and leave the full suite to the binary.

We considered keeping workers phase-scoped and only fixing the Herdr session bug. That stops cross-phase growth, but the
Phase 1 and Phase 3 logs show tool calls alone add 150k–180k tokens within a single phase. Real session resets,
task-scoped workers, and trimmed static context together fix both the cross-phase growth and the within-phase tool
history.

## Consequences

- Worker context no longer grows across tasks or phases. Each task starts a fresh worker conversation, fix rounds reuse
  it, and the handoff starts fresh. In Herdr runs the session reset is now real: the runner stops the agent and starts a
  new one instead of piling every turn into one terminal.
- Every fresh session pays less for static context. Prompts carry the design without its TODO, no proposal (except for
  final reviewers), and only the forward-looking handoff sections.
- Workers no longer re-run the full lint and test suite right before the binary does.
- Harder: each task in a Herdr run pays a few seconds of agent startup, and a startup dialog can now appear at any task,
  not only the first. A resumed Herdr run sends full documents once per role.
- Harder: the handoff worker writes from run state, the file list, and the code, not from memory of the phase. Watch
  handoff quality; revisit if notes turn generic.

## Alternatives considered

- **Send a harness reset command (`/clear`, `/new`) instead of restarting the agent.** Rejected: each harness has a
  different command and different guarantees. A restart works the same everywhere and always gives an empty
  conversation.
- **Keep workers phase-scoped and only fix the Herdr session bug.** Rejected: run logs showed tool calls alone add
  150k–180k tokens within one phase.
- **A `worker_session` setting for phase-scoped workers.** Deferred: nothing needs it today, and adding it later is
  cheap.
- **Keep Herdr sessions across a resume.** Rejected: runner tokens live in process memory, a dead terminal cannot honor
  one, and the prompt would already lack the static documents. One extra full-document turn per role on resume is a fair
  price.
- **Drop the proposal for final reviewers too.** Rejected during implementation: their prompt judges the change against
  the proposal's goals.

## Implementation notes

- `coreHost.stop` waits for the killed terminal to stop being live before `hc rm`, instead of retrying `rm` on a "still
  running" error. The hc error kind for that case was not checkable from the sandbox, and waiting first does not depend
  on it. The wait is bounded at 10 seconds; a terminal that ignores the kill stops the run with a message.
- Neither `stop` path is covered against a real `hc` or `herdr`; tests use fakes. Orchestrate tests also cannot build a
  Herdr runner, so the Herdr resume clear is tested at the unit level.
- Approval alone did not make the handoff fresh after phase review fix rounds. `endPhase` also clears the worker session
  unless the handoff turn itself is pending from before a resume.
- If a worker still writes its own `Files touched`, the binary keeps it instead of adding its own list.
- Inlined handoffs keep their own `##` headings inside the prompt's handoff section, so a markdown parser reading the
  prompt ends that section early. Agents are not affected.

## Follow-ups

- Run a real Herdr implement in the desktop app and the multiplexer to confirm `hc kill`/`rm` and `pane close` rotate
  agents cleanly, and measure per-task startup time against the token savings.
- Compare worker and reviewer context sizes per task against `20261104-011729-herdr-panel-consolidate` to confirm the
  savings.
- Replace a worker-written `Files touched` section with the binary's list using `markdown.DropSection`, so the section
  is always authoritative.
- Demote inlined handoff headings (for example `##` to `####`) so prompts keep a clean section structure.
