# Phase 1: Phase 1: Pairs replace rating workers and reviewers

## Done

### Task 1: Pair config and roster

- Added `[implement.pairs.<name>]` with `worker` and `reviewers`, `[implement.rating_pairs]` mapping a level to a pair,
  and a `pair` setting that profiles overlay. Config validates pair names and that rating and profile pairs exist.
- Removed the per-level rating `worker`, `reviewers`, and `final.reviewers` keys. All three now fail with one message
  naming `implement.pairs` and `implement.rating_pairs`; risk-level finals use a new `RiskFinalConfig`.
- `buildRatingRoster` now takes the higher of the change's effective complexity and risk, maps it through
  `rating_pairs`, and applies that pair's worker and reviewers to every phase. Phase cadence and the risk `final.*`
  overlay still apply.
- Added `FinalReviewersFromPair = "pair"`; the final gate marks pair-inherited reviewers, and a run-wide edit of the
  pair's reviewers moves the final gate. The start screen, dashboard, and `--print` say `from pair`.
- Moved this repo's config to `flash` and `deep` pairs with `rating_pairs`, and updated `docs/reference/config.md`, the
  styles section of `docs/concepts/orchestrated-runs.md`, `internal/config/defaults.toml`, and the **Pair** glossary
  term.
- Gate fix: `rumdl` now skips testdata, prompt sources, and scaffold templates so its fixing pass cannot rewrite
  byte-identical fixtures. Wrapped prose raised the architecture prose cap to 25 lines and the commands budget to 700,
  and the proposal lists `architecture` and `glossary` in `amends` because the guards cover the reflowed high-level
  docs.

### Task 2: ResolvePair and run state

- Added `orchestrate.ResolvePair` with `flag`, `profile`, and `config` sources. The flag wins, then `implement.pair`,
  then `implement.rating_pairs` for the change's pair rating. `PairRecord` keeps the name, worker, reviewers, rating,
  and source.
- `PlanStart` now uses the resolved pair for the run roles and roster. A config pair keeps the `by rating` choice; a
  flag or profile pair adds a `pair <name>` choice and opens on it. `StartChoice` exposes `Pair` so the start screen
  carries it into the selection.
- Added `implement --pair <name>`. It implies an orchestrated run, rejects `--style session`, resumes, and explicit
  `--worker` / `--reviewer` / `--no-reviewers` flags.
- Runs save `pair` in `state.json`. A run-wide edit on the start screen replaces it with the edited worker and
  reviewers, an empty name, and `source: edited`; a single-phase edit leaves it alone.
- `--print` and `status` print `pair <name> (from <source>)` or `pair edited`. Updated `docs/reference/run-state.md` and
  `docs/reference/commands.md`.

## Deviations

### Task 1

- The design only names a profile-level `pair`. Config also accepts `implement.pair`, because a profile overlays its
  keys onto `implement.*`; the profile sets `implement.pair` through that overlay. Validation covers both.
- The final gate still inherits reviewers only from change-cadence phases, as today. `ReviewersFrom = "pair"` records
  the source when the pair supplied that fallback.

### Task 2

- `implement.pair` is read from the merged config, matching Task 1's note. A project-level `implement.pair` therefore
  reports `from profile`, because the design treats that key as a profile setting. The rating source remains `config`.
- Flag and profile pairs get a `pair <name>` choice before the plain orchestrated choice. Phase 2 replaces these labels
  with the `Pair · …` choices and header source line.

## Open issues

### Task 1

- Phase 2 must read the profile pair from the merged config (`implement.pair`) and the pair on the start choice when it
  adds `ResolvePair`; nothing else in this task resolves a pair outside `rating_pairs`.
- The start choice still uses the `by rating` label until Phase 2 replaces it with pair choices.

### Task 2

- Phase 2 should read the same `PairRecord.Source` values, add `history` and `suggested`, and move the pair choice
  labels and header rendering to the designed form.
- A pair sourced from a profile currently adds a second choice beside that profile's own choice in the start screen.
  Phase 2 should collapse them when it lists resolved pairs.

## Next-phase notes

### Task 1

- `orchestrate.PairFromConfig` and the `Pair` type are in `internal/orchestrate/pair.go` and are ready for
  `ResolvePair`.
- The `pair` field on `StartChoice` is unexported and marks a choice whose final reviewers come from the pair. Draft
  edits treat `FinalReviewersFromPair` like `FinalReviewersFromRun` so the final gate follows a run-wide reviewer edit.
- Tests cover pair config loading and layer merges, profile pair overlay, removed-key messages, pair roster composition,
  pair final inheritance, and a run-wide edit moving the final reviewers.

### Task 2

- `PairInput` is the seam for history and suggestions; extend it with the store and candidates rather than changing
  `PlanStart`'s call shape again.
- `Draft.SetAll` marks a new run's pair as edited. Resume drafts deliberately leave `Pair` alone.
- `PairRecord.Clone` is the copy used by state, options, and drafts; keep it when adding fields.

## Files touched

- `.agents/skills/gv-docs/SKILL.md`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/change-record.md`
- `docs/decisions/close-step.md`
- `docs/decisions/deep-lens.md`
- `docs/decisions/doc-shape.md`
- `docs/decisions/github-host-port.md`
- `docs/decisions/implement-blockers.md`
- `docs/decisions/implement-prechecks.md`
- `docs/decisions/lane-recorder.md`
- `docs/decisions/pr-body-quality.md`
- `docs/decisions/publish-prs.md`
- `docs/decisions/repo-lenses.md`
- `docs/decisions/review-analysis.md`
- `docs/decisions/review-diff-files.md`
- `docs/decisions/run-branch-materialize.md`
- `docs/decisions/run-policy.md`
- `docs/decisions/ship-runs.md`
- `docs/decisions/stop-stalled-turns.md`
- `docs/guides/getting-started.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `docs/reference/run-state.md`
- `docs/runbooks/release.md`
- `good-vibes.toml`
- `internal/cli/change_cmds.go`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/draft.go`
- `internal/orchestrate/draft_test.go`
- `internal/orchestrate/pair.go`
- `internal/orchestrate/pair_test.go`
- `internal/orchestrate/roles.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/templates/files/rumdl.toml`
- `internal/tui/dashboard_render.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/preview.go`
- `internal/tui/tui_test.go`
- `rumdl.toml`

## Run log

- Mode:
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.2s, markdown 100ms, test 1m24.8s, tidy 0s, docs 1s; skipped: mod (no matching files),
  actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
