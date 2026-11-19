---
slug: commit-messages
status: implementing
created: "2026-11-19"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-19T20:51:20Z"
effort: medium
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
- **Duplicated phase prefixes and invalid git trailers.** The footer prints
  `Phase 1: Phase 1: Support optional ...` because the phase heading already carries `Phase N:`. Worse, `Phase 1:` has a
  space in its key, so `git interpret-trailers` and `git log --format='%(trailers)'` do not parse it as a trailer.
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

- Every commit follows standard git best practices: an imperative, capitalized subject (targeting 50 characters, capped at
  72, no trailing period), a blank line, and a body wrapped at 72 characters explaining *why* the change was made rather
  than restating the diff.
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
