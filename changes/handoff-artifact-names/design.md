# Design: Make handoff transcripts unmistakable

## Context

`internal/orchestrate` owns both artifacts involved in a phase handoff. `lane.endPhase` renders a prompt whose output is
`changes/<slug>/handoffs/phase-<n>.md` in the run worktree. That Markdown file is the canonical handoff: later prompts
read it, checkpoints include it, and close-out reads it. The same method calls `runWorker` with the separate log name
`handoff-p<n>.log`.

`runWorker` treats the log name as opaque display and storage metadata. Its `turn.logName` reaches `callHarness`, which
uses `runner.openLog` to create or truncate the file in `.good-vibes/runs/<id>/`. The transcript keeps the adapter's raw
stream with mode `0600`. A failed turn's `transcriptHint` uses the same name in the stop reason.

There is no stored transcript schema or lookup keyed to the old name. `watch.newestLog` discovers every top-level `.log`
by modification time, so the renamed file remains visible without a watch change. Run-view review discovery uses
`handoff-p<phase>-` only for review verdict Markdown, not worker logs. Other worker call sites already put the role
first: task workers use `worker-p<phase>-t<task>-a<attempt>.log`, phase fixes use
`worker-p<phase>-review-a<attempt>.log`, and final-gate workers use `worker-final-a<attempt>.log`.

```mermaid
flowchart LR
  endPhase[lane.endPhase] --> runWorker[runWorker]
  runWorker --> turn[turn.logName]
  turn --> openLog[runner.openLog]
  openLog --> oldTranscript["run/handoff-pN.log"]
  endPhase --> handoff["worktree/changes/slug/handoffs/phase-N.md"]
  handoff --> prompts[Later worker prompts and close-out]
  oldTranscript --> watch[watch newest .log]
  oldTranscript --> hint[Failure transcript hint]
```

The invariants are that a handoff has one canonical Markdown destination, its worker has one complete debugging
transcript per phase, and resume keeps today's create-or-truncate behavior. Historical files stay untouched.

## Approach

### One call-site rename

Change the log name passed by `lane.endPhase` to `worker-handoff-p<phase>.log`. Do not add a helper, a new directory, or
a second copy. The role-first prefix is enough to distinguish this from a handoff document, and putting the phase after
the handoff step keeps the existing phase-number information.

The rest of the turn pipeline needs no branch or conversion. The new string flows through transcript creation, Herdr
output, `watch`, and failure hints exactly as the old string did. Review verdict names and review-transcript names stay
unchanged because they are not the verbose worker artifact that caused the confusion.

```mermaid
sequenceDiagram
  participant E as lane.endPhase
  participant W as runWorker
  participant H as callHarness
  participant F as run transcript
  participant M as phase-N.md
  E->>W: prompt, worker-handoff-pN.log, StepHandoff
  W->>H: turn.logName
  H->>F: create/truncate and write full stream
  alt turn succeeds
    H-->>E: worker result
    E->>M: read note, append files and run log, checkpoint
  else turn fails
    H-->>E: stop reason with worker-handoff-pN.log
  end
```

Do not write a legacy symlink or fallback reader. A new run writes only the new name; an old run keeps only the name it
already has. This avoids mixed copies and leaves the change limited to new output.

### Make the reader contract explicit

Update the orchestrated-run concept doc where it defines handoffs and transcripts. Name the new worker transcript next
to the canonical Markdown handoff and say the transcript is for diagnosing the turn, not for reading handoff content.
The stopping-and-observing section should use the same terminology.

Add a short **Transcript** definition to the glossary and tighten **Handoff** to identify the Markdown note. In both the
implement and close skills, add one rule: when seeking handoff content, read `phase-<n>.md` in the change's handoff
folder; do not read run-folder `.log` files as handoffs. This does not prohibit reading a transcript for debugging.

Apply skill edits to their embedded sources and this repo's installed copies together:

- `internal/templates/files/skills/implement/SKILL.md` and `close/SKILL.md` for future `init` runs.
- `.agents/skills/implement/SKILL.md` and `close/SKILL.md` for this repo's agents.

The existing `.claude/skills` entries are links to the repo copies, so they need no separate edits. No proposal, design,
root instruction template, prompt renderer, or status schema changes.

### Rejected options

- **Guidance alone.** The existing positive path instruction did not overcome the misleading artifact name.
- **A transcript subdirectory.** `watch`, failure hints, and users' debugging habits already use the flat run folder;
  relocation adds compatibility surface without clarifying the writer's role.
- **A compact replacement log.** The complete raw stream is required for harness failures and must remain unchanged.
- **Renaming all handoff-related artifacts.** Review verdicts are already small Markdown outputs, so widening the rename
  would create churn without addressing the context leak.

## Verification

- Extend the existing successful fake-harness run coverage to assert that phase 1 and phase 2 produce
  `worker-handoff-p1.log` and `worker-handoff-p2.log`, do not produce the old names, and still write their canonical
  `phase-<n>.md` handoffs. This proves the filename change does not alter the handoff data flow.
- Add a handoff-turn failure case to the orchestration integration coverage. Make only `StepHandoff` fail, then assert
  the stop reason points to `worker-handoff-p1.log` and the transcript exists. This covers the debugging path that must
  remain usable.
- Run `go test ./...`, `golangci-lint run ./...`, `good-vibes check handoff-artifact-names`, and `good-vibes docs lint`
  as the standard gate.
- Inspect the final diff for one old-purpose reference left in active writers or living guidance. Historical decisions
  and existing run folders are intentionally not rewritten.

## Risks

- **External scripts may match `handoff-p*.log`.** The repository has no consumer of that worker-log name, but a user's
  script outside the repo could. Such a script must accept the new name for new runs and the old name for history; no
  alias will hide that transition.
- **Renaming could accidentally drop the failure hint.** The failure integration case checks the exact new path, rather
  than only checking that a successful run creates a file.
- **Skill sources and installed copies could drift.** Both pairs are edited in the same task and reviewed as exact
  counterparts. Other already-initialized repos update when their owners refresh their skills; their current canonical
  handoff path remains correct meanwhile.
- **An agent can still choose to read a log.** This change makes the safe choice obvious but cannot sandbox an
  investigative agent. Verification pins the artifact contract; it does not claim a probabilistic model-behavior test.

## TODO

Effort: easy (one existing logging call site and adjacent docs require narrow reasoning; existing fake-run tests cover
the behavior without new state or cross-package invariants)

### Phase 1: Distinguish handoff notes from worker transcripts

- [x] Rename the handoff-worker transcript to `worker-handoff-p<phase>.log` and cover successful multi-phase handoffs
      plus a failed handoff turn, including absence of the old name and the new failure hint. Docs: update
      `docs/concepts/orchestrated-runs.md` and `GLOSSARY.md` with the two artifact roles and new name.
- [x] Docs: add the handoff-versus-transcript reading rule to the embedded implement and close skills and their
      `.agents/skills/` counterparts, keeping each pair identical.
