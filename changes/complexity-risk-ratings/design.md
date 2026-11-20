# Design: Split ratings into complexity and risk

## Context

Ratings currently flow through a single `change.Effort` value (`easy`, `medium`, `hard`) wired across ten packages.
Every layer assumes one axis and a design-level fallback:

```mermaid
flowchart TD
  PROP["proposal.md<br/>effort: medium"] --> CHG["internal/change<br/>Effort, ParseTodo, EffectiveEffort"]
  DES["design.md<br/>Todo.Effort + Phase.Effort"] --> CHG
  CHG --> CHK["internal/check<br/>effortFinding"]
  CHG --> IMPL["internal/implement<br/>Brief.Effort, Brief.PhaseEffort"]
  CFG["internal/config<br/>implement.effort: map[level]profile"] --> ORCH["internal/orchestrate<br/>RunProfile, PlanStart, Draft"]
  IMPL --> ORCH
  ORCH --> CLI["internal/cli<br/>withRunProfile, chooseStart, --print"]
  ORCH --> TUI["internal/tui<br/>start screen, dashboard"]
  CHG --> RV["internal/runview<br/>View.Effort, Phase.Effort, Segment.Effort"]
  RV --> FEED["internal/feed (v8)<br/>status --json"]
  RV --> WATCH["internal/watch"]
  RV --> CLI2["internal/cli/change_cmds.go<br/>status table & detail"]
  FEED --> HERDR["internal/herdr/mod<br/>feed.js, panel.js"]
```

Key constraints and invariants in the codebase:

- **Package layering:** `internal/config` cannot import `internal/change` (because `change` loads `docs` and `docs`
  loads `config`). Valid level names (`low`, `medium`, `high`) must be mirrored in `internal/config` validation, as
  `validateEffort` does today.
- **Strict proposal front matter:** `change.LoadProposal` decodes YAML with `KnownFields(true)`. Removing `Effort` from
  `change.Meta` is a clean break that immediately fails any `changes/*/proposal.md` still carrying `effort:`. All active
  changes in `changes/` must be migrated in the same step that drops `Meta.Effort`.
- **Single planning seam:** `internal/orchestrate` (`PlanStart`, `StartChoice`, `Draft`) owns all new-run planning,
  roster fill-in, and final-gate inheritance. `internal/cli` parses flags, loads config, and prints; `internal/tui`
  renders and sends edits through `Draft`.
- **Round budgets are run-wide:** `PhaseLineup` carries worker, reviewers, and cadence, while `Roles.MaxRounds` owns the
  run's round budget. `FinalLineup` owns the final gate's worker, reviewers, and round budget.
- **Read-model and feed contract:** `internal/runview` is the sole assembler of run and change status for `status`,
  `watch`, the dashboard, and `internal/feed`. `internal/feed` is versioned (`feed.Version = 8`) and mirrored by
  `FEED_VERSION` in `internal/herdr/mod/feed.js`.
- **Config key docs:** `internal/config/defaults.toml` holds the `# docgen:keys-begin` table that `tools/docgen` renders
  into `docs/reference/config.md`. The final gate checks `docs-generated`, `docs-names`, and `docs-fences`.

## Approach

Replace `effort` with two orthogonal three-level axes — **complexity** (`low`, `medium`, `high`) and **risk** (`low`,
`medium`, `high`) — parsed per phase in designs, derived as the maximum across phases for the change as a whole, and
mapped directly from config tables into worker and review settings inside `orchestrate.PlanStart`.

### 1. Domain types, parsing, and validation (`internal/change`, `internal/check`)

Share one `Level` type across both axes so parsing, badges, and ranking live in one place, while field names keep the
axes distinct:

```go
// internal/change/rating.go
type Level string

const (
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

type Ratings struct {
	Complexity Level
	Risk       Level
}
```

- `ParseLevel(s string) (Level, bool)` trims and folds case; `""` is valid (unrated); unknown values return
  `(Level(trimmed), false)` so `check` can report them.
- `(l Level) Badge() string` returns `"low"`, `"med"`, `"high"`, or `""`.
- `(l Level) Rank() int` orders `low=1`, `medium=2`, `high=3`, unrated/invalid=0. `MaxLevel(a, b Level) Level` picks the
  higher rank.
- `change.Meta` carries `Complexity Level \`yaml:"complexity,omitempty"\`` and `Risk Level \`yaml:"risk,omitempty"\``.
- `change.Phase` carries `Complexity`, `ComplexityReason`, `ComplexityLine`, `Risk`, `RiskReason`, and `RiskLine`.
- `ParseTodo` parses `Complexity: <level> (<reason>)` and `Risk: <level> (<reason>)` under each `### Phase` heading
  before its first task checkbox, alongside `Parallel: <name>` in any order. If `Complexity:` or `Risk:` appears under
  `## TODO` before Phase 1, `ParseTodo` records the line number in `Todo.DesignRatingLines` so `check` rejects it.
- Derivation rules:
  - `(p Phase) Ratings() Ratings` returns the phase's own ratings with no fallback.
  - `(t *Todo) MaxRatings() Ratings` computes `MaxLevel` independently across all phases for complexity and risk.
  - `EffectiveRatings(todo *Todo, meta Meta) Ratings` uses `todo.MaxRatings()` per axis when any phase rates that axis,
    falling back to `meta.Complexity` or `meta.Risk` only when no phase rated that axis (or no design exists yet).
- `internal/check` validates proposal `complexity`/`risk`, rejects `Todo.DesignRatingLines` with an error telling the
  author to rate each phase instead, and validates every phase's `Complexity` and `Risk` lines with file and line
  numbers.
- `internal/change/prbody.go` adds `"complexity is"`, `"risk is"`, and `"complexity and risk"` to
  `isDecisionMetaParagraph` while keeping `"effort is"` so historical ADRs still render cleanly.

### 2. Direct axis config tables (`internal/config`)

Replace `implement.effort` (profile indirection) with two direct maps on `ImplementConfig`:

```go
type ImplementConfig struct {
	// ...
	Complexity map[string]ComplexityConfig `toml:"complexity"`
	Risk       map[string]RiskConfig       `toml:"risk"`
}

type ComplexityConfig struct {
	Worker    string `toml:"worker"`
	MaxRounds int    `toml:"max_rounds"`
}

type RiskConfig struct {
	Reviewers     []string    `toml:"reviewers"`
	ReviewCadence string      `toml:"review_cadence"`
	Final         FinalConfig `toml:"final"`
}
```

- Keys in both maps must be `"low"`, `"medium"`, or `"high"`.
- `ComplexityConfig.MaxRounds` must be `>= 0`.
- `RiskConfig.ReviewCadence` must be `""`, `"change"`, `"phase"`, or `"task"`.
- `RiskConfig.Final` reuses the existing final-gate validation (`MaxRounds >= 0`, `Land` mode, `Verify` checks).
- Distinguishing omitted vs empty reviewers: in `go-toml/v2`, an omitted `reviewers` key leaves `Reviewers == nil`
  (inherit base reviewers), whereas `reviewers = []` decodes as a non-nil empty slice (explicitly verify-only for that
  risk level).
- No built-in model assignments ship in `defaults.toml`; only commented examples and the `# docgen:keys-begin` entries
  for `implement.complexity.<level>.*` and `implement.risk.<level>.*`.

### 3. Orthogonal composition in start planning (`internal/implement`, `internal/orchestrate`, `internal/cli`)

Because complexity and risk live directly in `config.Config`, `cli.withRunProfile` no longer reads change files before
config load, and `cli.chooseStart` no longer reloads all named profiles for `--no-pick` or `--print`.
`orchestrate.RunProfile` simplifies to `--profile` then `implement.profile`.

```mermaid
flowchart LR
  subgraph Inputs
    BASE["Base config<br/>(plain or implement.profile)"]
    PHASE["Phase Complexity + Risk"]
    MAX["Change MaxRatings<br/>(max across phases)"]
  end

  PHASE -->|"implement.complexity[c]"| WORKER["Phase worker"]
  PHASE -->|"implement.risk[r]"| REV["Phase reviewers & cadence"]
  WORKER --> LINEUP["PhaseLineup"]
  REV -->|"bare tiers inherit<br/>phase worker harness"| LINEUP

  MAX -->|"implement.complexity[maxC].max_rounds"| BUDGET["Run MaxRounds"]
  MAX -->|"implement.risk[maxR].final"| FINAL["FinalConfig overlay<br/>→ PlanFinal(roster)"]

  BASE --> LINEUP
  BASE --> BUDGET
  BASE --> FINAL
  LINEUP --> CHOICE["StartChoice: 'by rating'"]
  BUDGET --> CHOICE
  FINAL --> CHOICE
```

Composition rules inside `orchestrate.PlanStart`:

- **Base roles:** `baseRoles, err := ResolveRoles(cfg)`.
- **Per-phase lineup (`buildRatingRoster`):**
  - Start from `baseRoles.ForPhase(phase.Number, phase.Name)`.
  - If `phase.Complexity` matches a configured `implement.complexity.<level>` with non-empty `Worker`, parse that worker
    against `cfg.DefaultHarness` and `KnownHarnesses(cfg)`.
  - If `phase.Risk` matches a configured `implement.risk.<level>`:
    - When `r.Reviewers != nil`, parse each reviewer against the phase's resolved `worker.Harness` (so bare tiers follow
      the complexity-selected worker harness; empty slice clears reviewers).
    - When `r.ReviewCadence != ""`, set `lineup.Cadence`.
  - Record `ratingUsed = true` whenever any phase or the change's max rating matched a configured complexity or risk
    entry.
- **Run-wide round budget:** If `maxC := brief.Ratings.Complexity` matches `implement.complexity[maxC]` with
  `MaxRounds > 0` and `!in.ExplicitMaxRounds`, set `ratingRoles.MaxRounds = c.MaxRounds`.
- **Final gate overlay:** If `maxR := brief.Ratings.Risk` matches `implement.risk[maxR]` with any non-zero `Final` field
  (`Worker`, `Reviewers != nil`, `MaxRounds > 0`, `!Verify.Empty()`, `Land != ""`), overlay those fields onto a copy of
  `cfg.Implement.Final` stored on the `"by rating"` `StartChoice.cfg`. `StartChoice.PlanFinal(roster)` then plans the
  final gate from that overlaid config, and `Draft` keeps using it on subsequent interactive edits.
- **Precedence:** Explicit `--profile` still selects that profile as the initial choice; explicit role flags
  (`flags.overridesRoles()`) still nil `Brief` so flags win across every phase; start-screen edits in `Draft` still win.

### 4. Read model, feed v9, and UI surfaces (`internal/runview`, `internal/feed`, `internal/watch`, `internal/cli`, `internal/tui`, `internal/herdr`)

```mermaid
flowchart LR
  CHG["change.EffectiveRatings<br/>+ Phase.Complexity/Risk"] --> RV["runview.View<br/>View.Ratings, Phase, Segment"]
  RV --> FEED["feed v9 JSON<br/>complexity, risk + reasons"]
  RV --> STATUS["cli status & --print"]
  RV --> WATCH["watch frame"]
  RV --> DASH["tui dashboard"]
  FEED --> PANEL["herdr panel.js<br/>FEED_VERSION = 9"]
  BRIEF["implement.Brief<br/>Ratings + Phase reasons"] --> FORM["tui start screen<br/>badges + detail reasons"]
```

- **`internal/runview`:**
  - `View.Ratings change.Ratings` replaces `View.Effort`.
  - `Phase` carries `Complexity`, `ComplexityReason`, `Risk`, `RiskReason` (no `Inherited` flag; lane-only phases stay
    unrated).
  - `Segment` computes shared `Complexity`/`ComplexityReason` and shared `Risk`/`RiskReason` independently across its
    phases.
- **`internal/feed` (v9) and `internal/herdr/mod`:**
  - Bump `feed.Version` to `9` and `FEED_VERSION` in `internal/herdr/mod/feed.js` to `9`.
  - Replace `effort`, `effort_inherited`, `effort_reason` JSON fields with `complexity`, `complexity_reason`, `risk`,
    `risk_reason` on `Change` (levels only), `Phase`, and `Segment`.
  - Replace `effortChip` in `panel.js` with `ratingChips` rendering compact `flex-none` `C:<badge>` and `R:<badge>`
    chips (with `high` in `t.ansi3` and hover tooltip carrying each axis's reason) in the change switcher, card header,
    folded segments, compact phase rows, and active phase cards.
- **CLI `status` and `watch`:**
  - `status` table replaces `EFFORT` with `COMPLEXITY` and `RISK` columns (`low`, `med`, `high`, or blank).
  - Single-change `status <slug>` and `implement --print` print `complexity <level>, risk <level>` (omitting empty axes)
    and compact `[c:<badge> r:<badge>]` per phase in `writeSavedRoster`.
  - `watch` renders `c:<badge> r:<badge>` on the header, current phase line, and group lane rows.
- **TUI start screen and dashboard (`internal/tui`):**
  - Header and dashboard render compact complexity/risk badges (`high` in `warnStyle`).
  - Phase rows in the start screen show `c:<badge> r:<badge>` (no `(from change)` suffix).
  - `renderPlan` in the right detail pane renders the selected phase's `Complexity: <level> — <reason>` and
    `Risk: <level> — <reason>` lines directly above the task list whenever either axis is set, fitted to the pane width.

### 5. Clean cutover strategy and rejected options

- **Staged additive build, then clean removal in the final phase:** Removing `change.Effort` and `cfg.Implement.Effort`
  in Phase 1 would break compilation in `runview`, `feed`, `watch`, `tui`, and `cli` until all of them were updated.
  Keeping `effort` intact during Phases 1–4 lets every phase compile and pass `go test ./...`, and Phase 5 removes all
  legacy `effort` code, migrates active `changes/`, and updates templates, skills, and docs in one clean cutover.
- **Rejected: separate `Complexity` and `Risk` Go types.** Both axes share the exact same three-level scale, parsing,
  badge formatting, and `MaxLevel` ranking. One `change.Level` type paired in `change.Ratings` avoids duplicate helpers
  while struct field names keep the axes unambiguous.
- **Rejected: design-level `Complexity:`/`Risk:` fallback.** Silently inheriting a design rating hides cheap phases
  inside hard changes and lets a `medium` design under-review a `high`-risk phase. Explicit per-phase ratings with
  max-across-phases derivation solve both.
- **Rejected: `implement.complexity` / `implement.risk` pointing at profile names.** That would force a 3x3 matrix of
  combo profiles or ambiguous merge rules between two profiles. Direct axis tables compose cleanly with zero
  duplication.

## Verification

Standard checks: `go test -race ./...`, `golangci-lint run ./...`,
`GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/`, `good-vibes check`, and
`go run ./cmd/good-vibes docs generate --check && go run ./cmd/good-vibes docs names && go run ./cmd/good-vibes docs fences`.

Behavioral and edge-case scenarios to cover in tests:

- **Parsing & validation (`change`, `check`):**
  - Proposal front matter parses `complexity` and `risk` (case-insensitive, trimmed, optional); rejects legacy `effort:`
    via `KnownFields(true)`; `check` reports unknown levels with line numbers.
  - Design `## TODO` parses `Complexity:` and `Risk:` in any order alongside `Parallel:` before a phase's first task;
    unrated phases stay empty (no inheritance); `Todo.MaxRatings()` picks the max per axis independently;
    `EffectiveRatings` falls back to proposal ratings per axis only when no phase rates that axis.
  - Design-level `Complexity:` or `Risk:` line before Phase 1 is recorded in `Todo.DesignRatingLines` and reported as an
    error by `check`.
- **Config & composition (`config`, `orchestrate`):**
  - `implement.complexity` and `implement.risk` reject unknown levels, negative `max_rounds`, invalid `review_cadence`,
    and invalid `final` settings.
  - Omitted `reviewers` in `implement.risk.<level>` inherits base reviewers, while `reviewers = []` explicitly clears
    reviewers for that risk level.
  - Low-complexity / high-risk phase gets the low-complexity worker with the high-risk reviewers and cadence; bare-tier
    reviewers inherit the complexity-selected worker harness.
  - Run-wide `MaxRounds` follows the max complexity across phases unless `--max-rounds` was explicitly passed.
  - Final gate overlays `implement.risk[maxRisk].final` onto `cfg.Implement.Final`, and interactive `Draft` edits keep
    that overlaid config when replanning the final gate.
  - Explicit `--profile` and explicit `--worker`/`--reviewer` flags still win over ratings.
- **Read models, feed, and views (`runview`, `feed`, `cli`, `watch`, `tui`, `herdr`):**
  - `runview.Segment` surfaces a shared complexity or risk independently when phases share one axis and differ on the
    other.
  - `feed` emits `version: 9` with `complexity`, `complexity_reason`, `risk`, `risk_reason` and no `effort*` fields;
    golden JSON matches.
  - `status`, `watch`, and `implement --print` display both ratings cleanly when both, one, or neither axis is set.
  - Start screen renders badges on header/phase rows and displays both `Complexity` and `Risk` reasons in the detail
    pane when a phase is selected, updating as focus moves between phases.
  - Herdr embedded mod passes `TestCheckEmbeddedMod` with `FEED_VERSION = 9`.

## Risks

- **Active `changes/` breakage on cutover:** Removing `Meta.Effort` in Phase 5 breaks `LoadProposal` on any active
  change in `changes/` that still has `effort:`. Mitigation: migrate all active `changes/*/proposal.md` and
  `changes/*/design.md` in the same Phase 5 task that drops `Meta.Effort`, and verify with `good-vibes check`.
- **Mid-run design edits during Phase 5:** When an orchestrated run executes Phase 5 on this change itself, replacing
  `Effort:` lines with `Complexity:`/`Risk:` in `changes/complexity-risk-ratings/design.md` must not alter phase numbers
  or task checkbox text so `ParseTodo` and `RevertTicks` keep matching every task.
- **TOML empty-slice vs omitted-slice semantics:** If a config layer merge flattens `[]string{}` to `nil`,
  `implement.risk.low.reviewers = []` would silently inherit base reviewers instead of disabling them. Mitigation: add a
  dedicated config-layering test asserting non-nil empty slice preservation across defaults, user, and project layers.
- **Herdr panel JS lacks a DOM test harness:** Only syntax validation (`TestCheckEmbeddedMod`) and `feed` golden tests
  run automatically. Mitigation: keep `ratingChips` small, defensive against missing/empty strings, and verify the feed
  contract in `feed_test.go`.
- **User configs with `[implement.effort]`:** Existing user/project configs carrying `[implement.effort]` will fail to
  load after the clean break, which is intentional; `docs/reference/config.md` and error messages from unknown config
  keys make the migration clear.

## TODO

Effort: medium (spans change parsing, config schema, start-plan composition, read models, TUI/CLI/Herdr surfaces, and a
clean cutover across active changes and docs without concurrency or worktree hazards)

### Phase 1: Add complexity and risk parsing, config schema, and check rules

- [x] Add `change.Level`, `change.Ratings`, `Meta.Complexity`/`Meta.Risk`, per-phase `Complexity:`/`Risk:` parsing (plus
      `Todo.DesignRatingLines`, `MaxRatings`, `EffectiveRatings`), `prbody` meta-paragraph prefixes, and `check`
      validation rules with unit tests in `internal/change` and `internal/check`.
- [x] Add `implement.complexity` (`worker`, `max_rounds`) and `implement.risk` (`reviewers`, `review_cadence`, `final`)
      tables, validation, and `# docgen:keys` entries in `internal/config`, with tests verifying layering and omitted vs
      explicit empty `reviewers = []`.

### Phase 2: Compose complexity and risk in start planning and CLI implement

- [ ] Add `Ratings` to `implement.Brief`, compose `implement.complexity` and `implement.risk` directly in
      `orchestrate.PlanStart` (`by rating` choice, per-phase worker/reviewers/cadence, max-complexity `MaxRounds`, and
      max-risk `FinalConfig` overlay), simplify `RunProfile`, and cover precedence and `Draft` replanning in
      `internal/orchestrate` tests.
- [ ] Wire `internal/cli/implement.go` to the rating-based `PlanStart` (passing explicit `--max-rounds` flag state,
      dropping `changeEffort`/`effortProfiles`, and printing complexity/risk in `--print` and `--resume --print`) with
      CLI characterization and implement tests.

### Phase 3: Surface complexity and risk in runview, feed v9, watch, CLI status, and Herdr panel

- [ ] Update `internal/runview` to expose `View.Ratings`, per-phase `Complexity`/`Risk` and reasons (without
      inheritance), and independent per-axis `Segment` sharing, with `runview` tests.
- [ ] Bump `internal/feed` to `Version = 9` with `complexity`, `risk`, and reason fields (updating fixtures and golden
      JSON), and update `internal/herdr/mod/feed.js` (`FEED_VERSION = 9`) and `panel.js` (`ratingChips` with hover
      reasons) with feed and embedded-mod tests.
- [ ] Update `internal/cli/change_cmds.go` (`status` table, single-change view, and roster output) and
      `internal/watch/render.go` to display complexity and risk badges, with CLI and watch tests.

### Phase 4: Show complexity, risk, and phase reasons in TUI start screen and dashboard

- [ ] Update `internal/tui/form.go` and `internal/tui/picker.go` to render complexity/risk badges on the header and
      phase rows and display the selected phase's `Complexity` and `Risk` reasons in the detail pane (`renderPlan`),
      updating `tui` tests.
- [ ] Update `internal/tui/dashboard_render.go` to display complexity and risk badges on the dashboard header, focus
      summary, active phase header, and phase rows, with dashboard rendering tests.

### Phase 5: Remove legacy effort, migrate active changes, and update templates, skills, and docs

Effort: easy (mechanical removal of dead effort fields, migration of active change files, and doc/template updates once
all new paths are tested)

- [ ] Remove legacy `effort` types, fields, parsing, config keys, validation, and tests across `internal/change`,
      `internal/config`, `internal/check`, `internal/implement`, and `internal/tui`, and migrate active
      `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` so
      `good-vibes check` passes.
- [ ] Update proposal/design templates (`internal/templates/files/proposal.md`, `design.md`) and embedded/installed
      propose and design skills (`internal/templates/files/skills/{propose,design}/SKILL.md`,
      `.agents/skills/gv-{propose,design}/SKILL.md`) with complexity and risk rubrics anchored in agent failure modes
      and automated verification coverage.
- [ ] Docs: amend `GLOSSARY.md` (replace `Effort` with `Complexity` and `Risk`; update `Start plan` to `by-rating
      roster`), amend `README.md` (update the `Key features` routing bullet), update living docs in `docs/` (`config`,
      `change-files`, `commands`, `change-lifecycle`, `orchestrated-runs`, `implement-sessions`, `getting-started`,
      `herdr`), and regenerate `docs/reference/config.md` and `docs/llms.txt`.
