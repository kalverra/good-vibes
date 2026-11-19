# Design: Write standard, why-focused commit messages for runs

## Context

Commit creation in orchestrated runs spans three packages:

- **`internal/change`** parses `proposal.md` (`Meta.Tickets`, body H1 via `internal/markdown.Title`), validates task
  notes (`CheckTaskNote`), and assembles phase handoffs (`AssembleHandoff`). Only `Done` is required in a task note;
  handoff assembly copies `Done` and `Deviations`, `Open issues`, and `Next-phase notes`.
- **`internal/orchestrate`** owns run state (`Run`, `Checkpoint`), worker prompts (`prompt.go` and embedded
  `prompts/*.md`), checkpoint creation (five call sites: `lane.approveTask`, `lane.checkpointPhaseFix`,
  `runner.landLane`, `runner.saveIntegrationCheckpoint`, and `runner.saveFinalCheckpoint`), and pure commit planning
  (`CommitPlans(run *Run, per string) ([]gitx.CommitPlan, error)`).
- **`internal/cli`** calls `orchestrate.CommitPlans` from `commit` and `land`, then passes the resulting plans to
  `gitx.Repo.Replay`.

```mermaid
flowchart TD
  RUN_START[orchestrate/run.go<br/>implement.Validate] -->|proposal, todo| RUN[Run state.json]
  W[Worker turns<br/>task / phase-fix / integrate / final] -->|writes| NOTE[handoffs/notes/*.md]
  W -->|approved| CP[Checkpoint<br/>Phase, PhaseName, Message]
  CP --> PLANS[orchestrate.CommitPlans<br/>task / phase / squash / final]
  PLANS --> REPLAY[gitx.Replay]
```

Current constraints and invariants:

1. **The binary is the sole writer of checkpoints and commits.** Workers never run `git commit`; any branch movement by
   a worker is reset.
2. **`CommitPlans(run, per)` is pure.** It reads only `*Run` and `per` with no filesystem or git access, so replay
   works during a run (`materialize`), after a run (`good-vibes commit`), and from the landing screen (`land`) even
   after the worktree is gone.
3. **Backward compatibility for saved runs.** Existing `state.json` files lack any new fields on `Run` or `Checkpoint`
   and must still load and replay cleanly.
4. **No extra agent turns.** `CheckTaskNote` triggers a single repair turn only when `Done` is missing; commit prose
   must not trigger retries or fail a run when omitted.

## Approach

### 1. Run metadata and checkpoint fields

Extend `Run` and `Checkpoint` in `internal/orchestrate/state.go` with `omitempty` JSON fields so `CommitPlans` stays
pure:

```go
// Added to orchestrate.Run
Title   string   `json:"title,omitempty"`    // proposal H1 from markdown.Title(proposal.Body)
ADRPath string   `json:"adr_path,omitempty"` // repo-relative slash path, e.g. "docs/decisions/<slug>.md"
Tickets []string `json:"tickets,omitempty"`  // proposal.Meta.Tickets

// Added to orchestrate.Checkpoint
CommitSubject string `json:"commit_subject,omitempty"`
CommitBody    string `json:"commit_body,omitempty"`
```

In `internal/orchestrate/run.go`, right after `implement.Validate` loads `proposal`, populate `r.run.Title`,
`r.run.Tickets`, and `r.run.ADRPath` (computed via `cfg.DecisionsDir(r.opts.ProjectDir)` -> `filepath.Rel` ->
`filepath.ToSlash(filepath.Join(rel, r.opts.Slug+".md"))`; empty when no decision doc type is configured). Backfill
empty fields on resume as well so resumed runs pick up metadata.

`Checkpoint.Message` stays unchanged because status, TUI, and run reports already display it as the task label.

### 2. Data flow for commit prose

```mermaid
sequenceDiagram
  participant O as Orchestrator
  participant W as Worker
  participant N as handoffs/notes/*.md
  participant C as change.ParseCommitNote
  participant S as Checkpoint (state.json)
  participant P as orchestrate.CommitPlans

  O->>W: Prompt with ## Commit guidance
  W->>N: Write note (Done, ..., Commit)
  O->>N: Read note at checkpoint time
  O->>C: ParseCommitNote(noteBody)
  C-->>O: subject, body (empty if absent)
  O->>S: Save CommitSubject, CommitBody
  P->>S: Read Run metadata + Checkpoints
  P-->>O: Normalized gitx.CommitPlan list
```

### 3. Parsing `## Commit` from worker notes (`internal/change/handoff.go`)

Add `ParseCommitNote(body string) (subject, commitBody string)`:

- Read the `## Commit` section via `markdown.SectionBody(body, "Commit")`. If missing or blank, return `"", ""`.
- Split into lines; take the first non-empty line as `subject`, stripping leading markdown list/heading/quote markers
  (`- `, `* `, `# `, `> `).
- Join the remaining lines after the first line (trimming leading/trailing blank lines) as `commitBody`.
- Leave `CheckTaskNote` and `AssembleHandoff` unchanged: `## Commit` is optional so it never blocks a run or forces a
  note-fix turn, and `AssembleHandoff` only copies `Done` and `forwardSections`, so `## Commit` never leaks into phase
  handoffs.

Add filename helpers in `internal/change/handoff.go`:

- `FinalFixNoteName() string` -> `"final-fix.md"`
- `IntegrateNoteName(group string) string` -> `fmt.Sprintf("integrate-%s.md", group)` (using a sanitized token).

### 4. Worker prompts and checkpoint writers

- **Task and phase-fix prompts (`internal/orchestrate/prompt.go`):** In `writeTaskNotes` and `writePhaseFixNote`, add
  `- Commit:` to the section list: first line is an imperative, capitalized subject (target <=50 chars, max 72, no
  trailing period, no markdown backticks); blank line; then 1–3 sentences explaining *why* the change was made rather
  than restating the diff.
- **Task and phase-fix checkpoints (`internal/orchestrate/lane.go`):** In `approveTask` and `checkpointPhaseFix`, read
  the note file, call `change.ParseCommitNote`, and store `CommitSubject` and `CommitBody` on the new `Checkpoint`.
- **Parallel group lane landing (`internal/orchestrate/group.go`):** `landLane` has no worker turn of its own; it
  inspects `saved.Checkpoints` from the finished lane and sets the landed phase checkpoint's `CommitSubject` to the
  cleaned phase name and `CommitBody` to a concise bullet list of the lane tasks' `CommitSubject` (or fallback) and
  *why* lines.
- **Integration and final-gate workers (`internal/orchestrate/prompts/integration-worker.md`,
  `internal/orchestrate/prompts/final-worker.md`, `internal/orchestrate/integrate.go`, `internal/orchestrate/final.go`):**
  Pass `NotePath` on `integrationPrompt` and `finalWorkerPrompt` with brief instructions to write `## Commit` in that
  note file. `saveIntegrationCheckpoint` and `saveFinalCheckpoint` read the file if present and parse `## Commit`; if
  absent, `CommitSubject`/`CommitBody` stay empty and `CommitPlans` uses its deterministic fallback.

### 5. Normalization, wrapping, and trailers (`internal/orchestrate/commit.go`)

```mermaid
flowchart LR
  IN[Checkpoint + Run] --> SUB[Subject<br/>worker or fallback]
  SUB --> NORM[normalizeSubject<br/>single line, no backticks,<br/>no trailing period, <=72 chars]
  IN --> BODY[Body<br/>worker or grouped bullets]
  BODY --> WRAP[wrapBody at 72 cols<br/>preserve paragraphs & lists]
  IN --> TR[formatTrailers<br/>Change, ADR, Phase, Ticket]
  NORM & WRAP & TR --> MSG[CommitPlan.Message]
```

Formatting rules enforced deterministically in `internal/orchestrate/commit.go`:

- **`cleanPhaseName(phase int, name string) string`:** Strip a repeated `Phase <N>:` prefix (case-insensitive) plus
  surrounding whitespace, eliminating `Phase 1: Phase 1: ...` across all groupings and trailers.
- **`normalizeSubject(raw string) string`:**
  1. Collapse whitespace/newlines to single spaces and trim.
  2. Strip markdown backticks (`` ` ``) so fallback TODO subjects do not carry markdown syntax into `git log --oneline`.
  3. Trim trailing `.`, `;`, and `:`.
  4. Capitalize the first rune when it is a lowercase ASCII letter and not a Conventional Commits prefix (`type:` /
     `type(scope):`).
  5. Enforce a hard cap of 72 runes: if longer, cut at the last space at or before rune 69 and append `...` (or hard-cut
     at 69 + `...` when a single token exceeds 72).
- **`fallbackSubject(message string) (subject, overflowBody string)`:** For checkpoints with empty `CommitSubject`, take
  the first sentence (split before `. ` when present) as the candidate subject, then run `normalizeSubject`. If the raw
  `message` had additional sentences or was truncated, return the cleaned full `message` as `overflowBody` so context is
  not lost.
- **`wrapBody(body string, width int) string` (`width = 72`):** Split on blank lines into paragraphs. Wrap prose
  paragraphs at 72 columns without breaking single long tokens (URLs, paths). For markdown list lines (`- ` or `* `),
  wrap continuation lines with a 2-space hanging indent. Leave indented code blocks (4+ spaces) and fenced blocks
  unwrapped.
- **`formatTrailers(run *Run, phase int, phaseName string) string`:** Emit valid `git interpret-trailers` lines
  (no spaces in keys), separated from the body/subject by one blank line:
  - `Change: <run.Slug>` (always)
  - `ADR: <run.ADRPath>` (when `run.ADRPath != ""`)
  - `Phase: <N> (<cleanedName>)` when `phase > 0` and cleaned name is non-empty, or `Phase: <N>` when name is empty
    (omitted for `--per squash` and final-gate commits)
  - `Ticket: <ticket>` (one line per unique non-empty entry in `run.Tickets`, preserving order)

Grouping behavior in `CommitPlans`:

| Grouping | Subject | Body | Trailers |
| --- | --- | --- | --- |
| `--per task` (regular) | `CommitSubject` or `fallbackSubject(Message)` | `CommitBody` (or overflow from truncated `Message`) | `Change`, `ADR`, `Phase`, `Ticket` |
| `--per task` / `--per phase` (`Final: true`) | `CommitSubject` or `Address final gate findings for <slug>` | `CommitBody` (omitted when empty) | `Change`, `ADR`, `Ticket` |
| `--per phase` | `cleanPhaseName(phase, name)` or `Phase <N> of <slug>` | Bullet list of each task's concise subject (+ first sentence of `CommitBody` when present) | `Change`, `ADR`, `Phase`, `Ticket` |
| `--per squash` | `run.Title` or `Complete <slug>` | One section per phase (`Phase <N>: <cleanedName>`) with concise task bullets, plus final-gate bullet if present | `Change`, `ADR`, `Ticket` |

### Trade-offs and rejected options

- **Snapshot proposal metadata on `Run` vs. passing `Config`/`Proposal` into `CommitPlans`:** Snapshotting `Title`,
  `ADRPath`, and `Tickets` on `Run` keeps `CommitPlans(run, per)` pure and avoids breaking callers or failing when
  `changes/<slug>/` is deleted. The minor cost is three small `omitempty` fields in `state.json`.
- **Optional `## Commit` vs. mandatory in `CheckTaskNote`:** Making `## Commit` mandatory would spend extra LLM repair
  turns if a worker forgot the section. Keeping it optional with a strong deterministic fallback guarantees zero extra
  turns while still producing clean commits on every run.
- **Free-form imperative default vs. forced Conventional Commits:** Not every downstream repo uses Conventional Commits.
  Standard imperative subjects with `normalizeSubject` preserving an explicit `type(scope):` prefix if a repo's prompt
  or worker uses one works everywhere without new config surface.

## Verification

- Standard suite: `go test ./...` and `good-vibes docs lint` (plus `good-vibes check commit-messages`).
- **Commit formatter table tests (`internal/orchestrate/commit_test.go`):**
  - Per-task with worker `CommitSubject` + `CommitBody`, verifying <=72-char subject, 72-col wrapped body, and valid
    trailers.
  - Per-task fallback on a 300+ character multi-sentence raw TODO `Message` with backticks and trailing period,
    verifying clean truncation, overflow into body, and no duplicate `Phase N: Phase N:`.
  - Per-phase and squash groupings with worker prose, with mixed legacy/new checkpoints, and with a final-gate
    checkpoint (verifying `Final` gets its own commit in task/phase and folds into squash).
  - Trailer verification with `git interpret-trailers --parse` in an integration test (`internal/cli/commit_test.go`) to
    prove git itself parses `Change`, `ADR`, `Phase`, and `Ticket` as valid trailers.
  - Legacy `Run` with empty `Title`, `ADRPath`, `Tickets`, `CommitSubject`, and `CommitBody` replays without error and
    omits empty `ADR`/`Ticket` trailers.
- **Note parsing & prompt tests (`internal/change/handoff_test.go`, `internal/orchestrate/prompt_checks_test.go`):**
  - `ParseCommitNote` extracts subject + multi-paragraph body, strips leading markdown markers, handles missing/empty
    `## Commit`, and `AssembleHandoff` excludes `## Commit`.
  - Worker, phase-fix, final-worker, and integration-worker prompts include `## Commit` guidance.
- **Orchestrated run tests (`internal/orchestrate/run_test.go`):**
  - End-to-end run with fake harness writing `## Commit` in task, phase-fix, parallel-lane, and final-fix notes produces
    checkpoints with populated `CommitSubject`/`CommitBody` and `Run` metadata (`Title`, `ADRPath`, `Tickets`).

## Risks

- **Existing tests asserting exact old commit subjects/footers** (such as `internal/cli/commit_test.go` checking
  `"Phase 2: API\nPhase 1: Storage"` or `Final gate fixes for <slug>`): caught immediately by `go test ./...` and
  updated in Phase 1.
- **Worker puts multiple sentences on line 1 of `## Commit` or adds markdown formatting:** `normalizeSubject` caps at 72
  chars, strips backticks and trailing punctuation, and collapses newlines, so malformed worker output cannot break git
  history.
- **Parallel group lane landing drops task summaries if lane checkpoints are empty:** `landLane` falls back cleanly to
  `cleanPhaseName` with an empty `CommitBody`.
- **Custom decision dir or disabled decision doc type:** Using `cfg.DecisionsDir(projectDir)` respects custom
  `docs.types.decision.dir` and omits `ADR:` cleanly when disabled.

## TODO

Effort: medium (coordinates run metadata, note parsing, four worker prompts, five checkpoint writers, and pure commit
formatting across all four replay shapes with backward-compatible fallbacks)

### Phase 1: Standard commit formatter, trailers, and run metadata

- [x] Add `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject`/`CommitBody`
  (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`, populate the `Run` metadata from the
  proposal and `cfg.DecisionsDir` on run start and resume in `internal/orchestrate/run.go`, and add unit tests verifying
  legacy `state.json` compatibility and metadata snapshotting.
- [x] Rewrite `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and `final`) strips
  duplicated `Phase N:` prefixes, normalizes subjects (imperative, capitalized, no backticks or trailing period, <=72
  chars), wraps bodies at 72 columns, emits valid git trailers (`Change`, `ADR`, `Phase`, `Ticket`), and falls back
  deterministically when `CommitSubject`/`CommitBody` are empty; update `internal/orchestrate/commit_test.go` and
  `internal/cli/commit_test.go` (including a `git interpret-trailers --parse` check).

### Phase 2: Capture commit prose from worker notes and update living docs

- [x] Add `change.ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go` (keeping
  `CheckTaskNote` and `AssembleHandoff` unchanged), add `## Commit` instructions to `writeTaskNotes` and
  `writePhaseFixNote` in `internal/orchestrate/prompt.go`, and wire `approveTask`, `checkpointPhaseFix`, and parallel
  `landLane` (`internal/orchestrate/lane.go`, `internal/orchestrate/group.go`) to populate `CommitSubject` and
  `CommitBody` on checkpoints with unit and run tests.
- [x] Add optional `NotePath` and `## Commit` guidance to `prompts/final-worker.md` and `prompts/integration-worker.md`
  (`internal/orchestrate/prompt.go`, `internal/orchestrate/final.go`, `internal/orchestrate/integrate.go`) and wire
  `saveFinalCheckpoint` and `saveIntegrationCheckpoint` to read `## Commit` with deterministic fallbacks, with tests.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` ("Handoffs and commits") and `docs/reference/config.md`
  ("Commits") to document the commit message format, `## Commit` task note section, fallback behavior, and git trailers
  (`Change`, `ADR`, `Phase`, `Ticket`).

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
