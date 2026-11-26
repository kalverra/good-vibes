---
id: adr-commit-messages
title: Write standard, why-focused commit messages for runs
type: decision
summary: Ask the worker to write a short commit subject and *why*-focused body in the task or fix note it already produces at the end of its turn, while the proposal, design, and diff are in context.
touched:
    - internal/change
    - internal/cli
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/orchestrate/testdata/round_trace
related:
    - change-lifecycle
    - commands
    - config
    - orchestrated-runs
area: changes
closed: "2026-11-19"
---

# Write standard, why-focused commit messages for runs

## Context

Orchestrated `good-vibes implement` runs build git commit messages directly from raw `## TODO` checkboxes, raw phase
headings, and static placeholders. That produces noisy git history that breaks standard conventions and hides why a
change happened.

```mermaid
flowchart LR
  TODO[Raw TODO checkbox<br/>and phase heading] --> CP[Checkpoint]
  CP --> FMT[String template]
  FMT --> GIT["Git commit<br/>(200+ char subject, no why,<br/>broken trailers)"]
```

What breaks today:

- **Subjects are raw worker instructions.** A `## TODO` task tells the worker what files, types, and tests to edit.
  Dumping it verbatim into the commit subject produces 200–550+ character single-line subjects with trailing periods and
  markdown backticks, restating *what* changed (already clear from the diff) instead of *why*. In
  [smartcontractkit/pr-triage@86fc15af](https://github.com/smartcontractkit/pr-triage/commit/86fc15af399d517d1a8b644a702307a09a7e077b),
  the subject is 227 characters of implementation detail with no commit body at all.
- **Duplicated phase prefixes and invalid git trailers.** The footer prints `Phase 1: Phase 1: Support optional ...`
  because the phase heading already carries `Phase N:`. Worse, `Phase 1:` has a space in its key, so
  `git interpret-trailers` and `git log --format='%(trailers)'` do not parse it as a trailer.
- **Lookup breaks after close-out.** `Change: <slug>` names the active change folder, which `good-vibes done` deletes
  when folding the change into an ADR. A reader inspecting git history later gets no pointer to the lasting ADR, and any
  external tickets linked on the proposal are left off the commit.
- **No *why* in any commit grouping.** Per-task commits have no body. Per-phase commits repeat the duplicated phase
  heading above a list of raw TODO checkboxes. Squashed commits use `Complete <slug>` above every raw TODO line. Final
  gate fixes use `Final gate fixes for <slug>` with no explanation of what the gate fixed.

## Goals and non-goals

**Why now:** every orchestrated run writes commits straight into repository history, both in `good-vibes` and in
downstream repos. Fixing commit generation now stops every future run from leaving history that humans have to rebase by
hand.

**Success looks like:**

- Every commit follows standard git best practices: an imperative, capitalized subject (targeting 50 characters, capped
  at 72, no trailing period), a blank line, and a body wrapped at 72 characters explaining *why* the change was made
  rather than restating the diff.
- Every commit ends with valid, machine-readable git trailers that link it to the change, its lasting ADR, its phase
  (without a duplicated `Phase N:` prefix), and any external tickets declared on the proposal.
- Per-task, per-phase, squash, and final-gate commits all produce clean, *why*-focused subjects and bodies instead of
  raw TODO dumps or opaque placeholders.
- Capturing commit prose adds zero extra LLM turns in the common path by piggybacking on the worker turn that already
  writes the task or fix note.
- Missing or malformed worker prose (including older checkpoints from prior runs) falls back deterministically to a
  clean, bounded, well-formed message.

**Non-goals:**

- Forcing a commit-prefix dialect such as Conventional Commits by default. Optional repo-level style settings can be
  decided in design or a follow-up.
- Letting agents run `git commit` directly. The binary remains the sole writer of checkpoints and commits.
- Rewriting commits that are already pushed to a repository.
- Spending a separate LLM turn per task solely to draft commit messages.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[Worker turn] --> B2["Task note<br/>(Done, Deviations)"]
    B2 --> B3[Checkpoint saves<br/>raw TODO text]
    B3 --> B4[Template stamps raw text<br/>and broken footer]
    B4 --> B5[Git commit]
  end
  subgraph After
    A1[Worker turn] --> A2["Task note<br/>(adds commit subject + why)"]:::new
    A2 --> A3[Binary parses, normalizes,<br/>saves on checkpoint]:::new
    META["Proposal metadata<br/>(title, ADR, tickets)"]:::new --> A4
    A3 --> A4["Commit formatter<br/>(task, phase, squash, final)"]:::new
    A4 --> A5["Standard git commit<br/>with valid trailers"]:::new
  end
  classDef new stroke-width:3px
```

Ask the worker to write a short commit subject and *why*-focused body in the task or fix note it already produces at the
end of its turn, while the proposal, design, and diff are in context. The binary parses that prose, enforces standard
git formatting (imperative length cap, no trailing period, blank line, 72-character body wrapping, stripped duplicate
phase prefixes), stores it on the checkpoint, and appends valid git trailers (`Change`, `ADR`, `Phase`, and any proposal
`Ticket` entries) when replaying commits. For per-phase and squash groupings, the binary composes the commit from the
cleaned phase name or proposal title and the collected *why* summaries, with deterministic fallbacks whenever worker
prose is absent.

**Why this way.** Piggybacking on the existing task note costs zero extra agent turns, unlike adding a dedicated
commit-drafting LLM call per checkpoint. Purely deterministic reformatting of raw TODO text can fix wrapping and
trailers, but code alone cannot supply the *why* that implementation checklists omit.

**Why `medium`.** The change coordinates across worker prompts, note parsing, checkpoint records, all four commit replay
shapes, and deterministic fallbacks for legacy checkpoints, requiring careful contract alignment across boundaries
without changing git worktree or concurrency invariants.

## Consequences

Git history from orchestrated runs is easier to read and query: subjects stay under 72 characters, bodies explain why a
change happened, and `Change`, `ADR`, `Phase`, and `Ticket` trailers parse with `git interpret-trailers`. Keeping
proposal metadata (`Title`, `ADRPath`, `Tickets`) on `Run` and commit prose (`CommitSubject`, `CommitBody`) on
`Checkpoint` keeps commit planning pure and lets replay work after the change folder is deleted.

The trade-off is five new `omitempty` fields in `state.json` that must remain backward-compatible with older runs, plus
an extra `## Commit` instruction in worker prompts. We would revisit adding repository-level commit dialect
configuration if downstream projects need strict Conventional Commits enforcement.

## Alternatives considered

- **Dedicated commit-drafting LLM turn per checkpoint.** Rejected because it adds an extra LLM call and latency to every
  checkpoint. Piggybacking on the note the worker already writes at the end of its turn costs zero extra turns while the
  diff and design are in context.
- **Purely deterministic reformatting of raw TODO lines.** Rejected because code can wrap lines, strip backticks, and
  fix trailers, but cannot supply the *why* missing from implementation checklists.
- **Requiring `## Commit` in `CheckTaskNote`.** Rejected because a missing section would trigger repair turns or block a
  run. Making it optional with deterministic fallbacks guarantees zero extra turns and handles legacy checkpoints.
- **Reading `proposal.md` and project config inside `CommitPlans`.** Rejected because `CommitPlans` must remain pure and
  work after `changes/<slug>/` is deleted. Snapshotting metadata onto `Run` at start and resume avoids filesystem
  coupling.
- **Forcing Conventional Commits by default.** Rejected because not all repositories use that dialect. Preserving an
  explicit `type(scope):` prefix when present while defaulting to capitalized imperative subjects works across repos
  without new config.

## Implementation notes

- The design named the integration prompt template `prompts/integration-worker.md` and the task approval method
  `approveTask`; in the codebase they are `prompts/integration.md` and `lane.approve`.
- `docs/concepts/orchestrated-runs.md` was already at its 1200-line budget, so documenting the commit format required
  raising `budget.max_lines` to 1220.
- `wrapBody` uses the 72-column constant directly instead of accepting a width parameter to satisfy `golangci-lint`'s
  `unparam` check.
- Limits: if a worker omits `## Commit` or writes *what* instead of *why*, the binary enforces formatting bounds and
  falls back deterministically without spending a retry turn. `ADRPath` is snapshotted from the decision doc config at
  run start or resume; if no decision doc type is configured, `ADR:` is omitted, and later config changes do not rewrite
  an existing run's snapshot.

## Follow-ups

- Propose optional repository-level commit style settings (such as enforcing Conventional Commits prefixes or custom
  trailer keys) if downstream repositories need strict dialect validation beyond preserving explicit `type(scope):`
  prefixes.

## Docs checked

- docs/concepts/change-lifecycle.md — still true: covers the change lifecycle, proposal front matter, TODO/Reviews
  grammar, and ADR close-out without describing task note sections or commit message formatting.
  (agy@gemini-4-neon-medium)
- docs/reference/commands.md — still true: covers `commit` and `sign` flags, replay idempotency, and landing behavior
  without stating old commit message formats or trailer syntax. (agy@gemini-4-neon-medium)
