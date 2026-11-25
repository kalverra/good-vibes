# Phase 3: Phase 3: Pair warnings

## Done

### Task 5: Add `PairWarnings` with the IQ, tier, same model, same family, high risk without reviewer, missing harness, and missing model rules; draw them under the Review line, list them in `--print`, and print them as `warning:` lines on a run without a terminal. Document the rules in `docs/concepts/orchestrated-runs.md`.

- Added `orchestrate.PairWarnings` with the reviewer IQ, reviewer tier, same model, same family, high-risk without a
  reviewer, harness not installed, and model missing from a harness's model list rules. Warnings dedupe by text and
  never block.
- `tui.Catalog.PairWarnings` builds the input from the catalog's candidates and the harnesses discovery probed, so a
  catalog with no quality or discovery data leaves out the rules it cannot judge.
- The start screen draws the warnings in the warning tone beneath the `Review:` line, re-derived on every render.
- `--print` lists them after the pair line, including on a resume, and a run without a terminal prints them before
  starting; both use the same `warning: <text>` lines.
- Documented the rules in `docs/concepts/orchestrated-runs.md` and corrected the design's `PairWarnings` signature.

## Deviations

### Task 5

- `PairWarnings` takes a `PairWarningInput` struct (pair, candidates, probed harnesses, risk) instead of the positional
  `(p, cands, rating, risk)` the design named. The harness install and model-list rules need data that candidates do
  not carry, and no rule reads the rating. The design's Warnings section now names the struct.
- `PairHarness.Models` is the harness's known model list, which also holds configured tier models, not only discovered
  ones. Treating a configured favorite as a known model is correct; the check still skips an empty list.
- `--print` uses `warning:` lines too, so the two output paths share one format.

## Open issues

### Task 5

- Warnings print only when the start screen is skipped for a run without a terminal. `--no-pick` on a terminal stays
  quiet because the task names the no-terminal case.
- The model-list rule skips a tier role whose resolved model only the catalog knows; the config-side tier role has no
  model id.
- Warnings exist only for a resolved pair. A plain orchestrated lineup whose reviewer list a person emptied shows no
  `high-risk change with no reviewer` line until it becomes a pair.

## Next-phase notes

### Task 5

- `tierOrder` in `warnings.go` is the cheap-to-strong tier table the tier rule reads; keep it beside the suggestion tier
  constants.
- `candidateFor` matches an exact role or a tier role by harness and tier name, so a configured favorite resolves its
  score and family.
- `roleModel` resolves a tier role's model through its candidate; `knownTier` prefers the candidate's tier.
- Tests cover one case per rule, the clean pair, an unprobed harness, and deduplication. The TUI test checks the warning
  sits under `Review:` and disappears after an edit; the CLI tests cover `--print` and a run without a terminal.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/orchestrate/warnings.go`
- `internal/orchestrate/warnings_test.go`
- `internal/tui/catalog.go`
- `internal/tui/form.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: lint 8.4s, markdown 200ms, test 1m14s, tidy 0s, docs 1.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
