# Design: Replace blocker/nit verdicts with compact, actionable reviews

## Context

- Reviewer prompts live in `internal/orchestrate/prompts/{reviewer,handoff-reviewer,final-reviewer}.md`, paired with
  `final-worker.md` and worker prompt builders in `internal/orchestrate/prompt.go`.
- `orchestrate.ParseVerdict` (`internal/orchestrate/review.go`) splits YAML front matter (`verdict: approve|changes`,
  `reviewer:`) from the Markdown body, scans for bullets prefixed with `blocker:` or `nit:`, and populates
  `Verdict{Reviewer, Approved, Blockers, Nits, Path}`.
- Only `Blockers` trigger a worker fix round (`task`, `phaseReview`, `integrate`, `finalGate`). `Nits` are appended to
  `Cursor.Nits` (`internal/orchestrate/state.go`), written into phase handoff run logs (`internal/orchestrate/lane.go`),
  and grouped under `## Open nits` in `changes/<slug>/summary.md` (`internal/orchestrate/summary.go`).
- Downstream readers surface both counts separately:
  - `runview.Review` (`internal/runview/review.go`) and `feed.Review` (`internal/feed/feed.go`) expose `Blockers` and
    `Nits`.
  - `internal/tui/{dashboard,dashboard_events,dashboard_render}.go` tracks `blockers` and `nits` on agent cards, the
    Gate Consensus card, and the Focus Mode inspector.
  - `internal/watch/render.go` prints `%d blocker(s), %d nit(s)` and a trailing `nits` section.
  - `internal/herdr/mod/{panel,board}.js` formats `review.blockers` and `review.nits`.

```mermaid
flowchart LR
  Prompts["prompts/{reviewer,handoff-reviewer,final-reviewer}.md"] --> Turn[Reviewer turn]
  Turn -->|writes verdict.md| Parse["orchestrate.ParseVerdict"]
  Parse -->|Blockers| Loop["Task / Phase / Final fix loop"]
  Parse -->|Nits| State["Cursor.Nits & handoff run log"]
  State --> Summary["summary.md (Open nits)"]
  Parse --> Views["runview -> feed / tui / watch / herdr"]
```

## Approach

### Compact `/pr-review` verdict format

Every reviewer prompt (`reviewer.md`, `handoff-reviewer.md`, `final-reviewer.md`) asks for the same compact structure:

```markdown
---
verdict: approve
reviewer: {{.Reviewer}}
---

## Intent

1-2 sentences on what the change does and whether execution matches the design.

## Good

- Short bullets on sound patterns or decisions worth keeping.
```

When anything needs fixing, the reviewer sets `verdict: changes` and adds `## Bad`:

```markdown
## Bad

- [Category] path/to/file.go:42 — Violated rule or defect. Fix: concrete change to make.
```

Prompt rules that optimize expensive reviewer output tokens:

- **Rank findings** in priority order: `Correctness`, `Architecture/Design`, `Tests`, `Performance`, `Naming/Comments`.
- **Every finding is mandatory.** There is no `nit` or optional tier. If an issue is worth writing down, it goes under
  `## Bad` and the worker must fix it; if not, omit it.
- **Omit `## Bad` on `verdict: approve`.** Keep `## Intent` to 1–2 sentences and `## Good` to 1–3 one-line bullets.
- **No diff narration, no restated rules, no code blocks** unless a single inline expression is the shortest way to name
  the fix.
- **Stop immediately** after writing the verdict file.

### Verdict model and parser (`internal/orchestrate/review.go`)

```go
type Verdict struct {
	Reviewer string
	Approved bool
	Intent   string
	Good     []string
	Issues   []string
	Path     string

	// Deprecated: filled only from legacy blocker:/nit: labels. They stay
	// until phase 2 moves the views to Issues.
	Blockers []string
	Nits     []string
}
```

`ParseVerdict` parses the Markdown body by `## <Heading>` sections (case-insensitive):

- Under `## Intent`, non-empty lines outside code fences join into `Intent`.
- Under `## Good`, each Markdown bullet (with its indented continuation lines) appends to `Good` (ignoring a bare
  placeholder like `None` or `None.`).
- Under `## Bad` (or legacy `## Findings`), each Markdown bullet appends to `Issues`.
- **Legacy compatibility:** outside `## Good`, a bullet prefixed with `blocker:` or `nit:` (from older run directories
  or custom prompt templates) strips the label and appends to `Issues`.
- If `verdict: changes` has `len(Issues) == 0`, `ParseVerdict` appends `"reviewer requested changes; see " + path`.
- `Approved` is `verdict == "approve" && len(Issues) == 0`. Any item in `Issues` rejects approval and triggers a worker
  fix round.

Legacy `blocker:` and `nit:` labels also fill the deprecated `Blockers` and `Nits` slices, so phase-2 views keep
compiling and older displays still show a count until they move to `Issues`.

```mermaid
flowchart TD
  Body[Verdict Markdown body] --> Split[Section scanner]
  Split -->|## Intent| Intent["Verdict.Intent"]
  Split -->|## Good| Good["Verdict.Good"]
  Split -->|## Bad or ## Findings| Issues["Verdict.Issues"]
  Split -->|legacy blocker:/nit: bullet| Issues
  Issues -->|len > 0 or verdict == changes| Reject["Approved = false -> Worker fixes all"]
  Issues -->|len == 0 and verdict == approve| Approve["Approved = true"]
```

### Worker feedback (`mergeFeedback` and fix prompts)

`mergeFeedback` (`internal/orchestrate/review.go`), `renderPhaseFix` (`internal/orchestrate/prompt.go`), and
`final-worker.md` present each reviewer's verdict clearly so the worker fixes every issue without undoing good patterns:

- Include `Intent` when present.
- Include `Good` bullets (if any) as context on what to preserve.
- List all `Issues` under `### Issues to fix` and instruct the worker to fix every item across the change.

### State, handoffs, summary, and views

- **Run state (`internal/orchestrate/state.go`):**
  - `Cursor.Nits` is no longer written; the field stays only so older `state.json` files load their saved notes. Rename
    `GateState.Blockers` and `GateVerdict.Blockers` to `Issues`, reading legacy `"blockers"` JSON keys on unmarshal so
    old `state.json` files still load, and remove `GateVerdict.Nits`.
  - `Event` gains `Issues int`. `Event.Blockers` and `Event.Nits` stay as deprecated zero fields until phase 2 moves
    the views to `Issues`.
- **Handoffs and run summary (`internal/orchestrate/lane.go`, `run.go`, `summary.go`):**
  - Remove `nits:` from the handoff run log and remove `## Open nits` from `BuildSummary`.
  - In `writeSummaryOutcome` and `writeSummaryGate`, report `issues: %d` and `Open issues:` instead of `blockers` and
    `nits`.
  - `renderReviewerCheck` (for handoff reviews) renders each reviewer's `Intent`, `Good`, and `Issues`.
- **Views and UI (`runview`, `feed`, `tui`, `watch`, `herdr/mod`):**
  - `runview.Review` and `feed.Review` carry `Intent string`, `Good []string`, `Issues int` (replacing `Blockers` and
    `Nits`). Bump `feed.Version` to `5` and update `internal/herdr/mod/{panel,board}.js` to read `review.issues` and
    display `"N issue(s)"`.
  - `watch/render.go` prints `%d issue(s)` on a rejected review and drops `renderNits`.
  - `tui` dashboard agent cards, Gate Consensus card, and Focus Mode inspector show `issues` instead of
    `blockers · nits` (e.g., `approved 1 · issues 2`, `2 Issues`), and the inspector's verdict detail renders the
    reviewer's `Intent`, `Good`, and `Bad` items.

**Rejected alternatives:**

- **Keeping `nit` but telling workers to fix nits too.** Two labels with identical behavior waste prompt and output
  tokens on classification arguments.
- **JSON verdict files.** Markdown with YAML front matter is easier for humans to read in `.good-vibes/runs/<id>/` and
  less brittle for agents to write than escaped multi-line JSON strings.

## Verification

- **Parser unit tests (`internal/orchestrate/review_test.go`):**
  - Parses `verdict: approve` with `## Intent` and `## Good` (`Approved == true`, `Issues` empty).
  - Parses `verdict: changes` with multi-line bullets under `## Bad` (`Approved == false`, `Intent`, `Good`, `Issues`
    populated).
  - `verdict: approve` that still includes bullets under `## Bad` sets `Approved == false` and returns the issues.
  - Code fences inside `## Bad` bullets do not split findings or trigger headings.
  - Legacy `- blocker:` and `- nit:` bullets under `## Findings` both parse into `Issues`.
- **Orchestrator & summary tests (`internal/orchestrate/run_test.go`, `summary_test.go`, `prompt_checks_test.go`):**
  - Task, phase, handoff, integration, and final reviews send work back on any `## Bad` item and pass `Intent`, `Good`,
    and `Issues` to the worker prompt.
  - Generated handoffs and `summary.md` goldens contain no `Open nits` section and report unified issue counts.
- **View, feed, watch, and TUI tests (`internal/runview`, `internal/feed`, `internal/watch`, `internal/tui`):**
  - Update golden JSON (`internal/feed/testdata/document.golden.json`) and test fixtures to the new verdict format and
    `feed.Version = 5`.
  - TUI and watch tests verify unified issue counts and inspector rendering.
- Run `good-vibes check`, `good-vibes docs lint`, `go test ./...`, and `golangci-lint run ./...`.

## Risks

- **Reviewers writing `## Bad: none` on an approved review.** A naive bullet parser could treat `- None` under `## Bad`
  as an issue and reject an approved review. `ParseVerdict` will ignore bare `none` / `n/a` lines and the prompt will
  explicitly say to omit `## Bad` when `verdict: approve`.
- **Custom reviewer prompt templates.** A user overriding `implement.prompts.reviewer` might still emit `- blocker:` or
  `- nit:`. Keeping legacy label recognition inside `ParseVerdict` ensures custom templates continue to work and treat
  both as issues to fix.
- **Herdr panel version check.** Bumping `feed.Version` makes an outdated installed Herdr mod refuse the feed until
  refreshed. `herdr.app = "on"` refreshes the mod automatically on `implement`, and `herdr setup` updates it manually.

## TODO

Effort: medium (touches prompts, verdict parser, orchestrator state, summary goldens, feed schema, TUI, watch, and Herdr
JS views across multiple packages, while keeping the linear review-fix loop intact)

### Phase 1: Update reviewer prompts, verdict parser, and orchestrator feedback

Effort: medium (coordinates prompt contracts, Markdown section parsing with legacy fallback, and orchestrator state and
summary output)

- [x] Update `internal/orchestrate/prompts/{reviewer,handoff-reviewer,final-reviewer,final-worker}.md` and
      `internal/orchestrate/prompt.go` to use the compact `Intent` / `Good` / `Bad` review format and require workers to
      fix all findings.
- [x] Update `Verdict`, `ParseVerdict`, and `mergeFeedback` in `internal/orchestrate/review.go` to parse `Intent`,
      `Good`, and `Issues` (with fallback for legacy `blocker:`/`nit:` bullets), drop `Nits` from `internal/orchestrate`
      (`state.go`, `lane.go`, `final.go`, `integrate.go`, `run.go`, `summary.go`), and update orchestrator tests and
      summary goldens.

### Phase 2: Update runview, feed, TUI, watch, Herdr panel, and docs

Effort: easy (mechanical propagation of the unified `Issues` count and `Intent`/`Good` fields through read-only views,
UI renderers, and documentation)

- [ ] Update `internal/runview`, `internal/feed` (bumping `Version` to `5` and updating `document.golden.json`),
      `internal/watch`, `internal/tui`, and `internal/herdr/mod/{panel,board}.js` to replace `Blockers`/`Nits` with
      unified `Issues` and display `Intent` and `Good` where verdicts are inspected.
- [ ] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` to describe the `Intent` / `Good`
      / `Bad` verdict format and unified issue handling.
