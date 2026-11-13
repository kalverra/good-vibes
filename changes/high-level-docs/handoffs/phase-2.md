# Phase 2: Phase 2: Guard edits with amends

## Done

### Task 3: Add `amends` to proposal front matter and `--amends` to `propose`, add `Entries`, `AmendedEntries`, and `Guard`, and add the `high-level` rule to `check` in full and fast modes, reading `HEAD` for the before copy; set `amends: [architecture, glossary]` in this change's proposal; update `docs/concepts/change-lifecycle.md` and the commands reference

- Added `amends` to `change.Meta` and the proposal template, with `propose --amends architecture,glossary` writing
  `amends: [architecture, glossary]`. Blanks and duplicates collapse; `check` reports a name that is not a configured
  high-level doc.
- Added `docs.Entry`, `docs.Entries`, `docs.AmendedEntries`, `docs.Violation`, and `docs.Guard`. `Entries` now backs
  `lintEntries`, so lint and the guard share one parser. Entry bodies are trimmed and their internal whitespace
  collapsed, so a reflow is not an amendment; additions are ignored by `AmendedEntries`.
- Added `gitx.Repo.ShowHead(path)` and a `high-level` rule in `check`. It runs for changed configured docs in both full
  and fast modes, reads the before copy from `HEAD`, and allows the edit only when an active change with
  `NeedsAcceptance()` and no acceptance problems lists the doc in `amends`.
- Set `amends: [architecture, glossary]` on this change's proposal and updated `docs/concepts/change-lifecycle.md` and
  `docs/reference/commands.md`.
- Added tests for the entries diff, both guards, the architecture and glossary rules (full and fast), a new glossary at
  `HEAD`, unknown `amends`, `ShowHead`, and the `propose` flag.

### Task 4: Prepend guard issues in `finalReviewStep` for high-level docs the run diff touches without an accepted amending change, including runs with no final reviewers; update `docs/concepts/orchestrated-runs.md`

- `finalReviewStep` now applies the high-level doc guards to the run diff before the no-reviewer shortcut. It compares
  each configured doc in the diff with its copy at the run base and reports a `[Docs]` issue for a `file` edit or a
  changed or removed `entries` term.
- A doc is allowed only when the run's own change lists it in `amends` and is accepted with no acceptance problems, so
  another accepted change cannot unlock a run.
- Guard issues are prepended to the reviewer issues, so a verify-only run with no final reviewers still blocks. The
  existing fix loop and round budget handle them, and the issue text matches the `check` finding.
- Added `gitx.Repo.ShowAt`, the general form of `ShowHead`, so the gate can read a base copy that is missing at that
  revision.
- Added fake-harness tests for a reworded glossary term blocked with no final reviewers, an added term approved, an
  accepted `amends: [glossary]` change approved, and a guard issue joined with a reviewer's intent. Updated
  `docs/concepts/orchestrated-runs.md` and corrected the design's git-helper sentence.

## Deviations

### Task 3

- `check.Options` gained a `Store` field so the single-change `check` path and `check.All` share the allowed set without
  changing `check.Docs`'s signature. `Docs` builds a store from the config when the field is nil, so a direct call still
  guards its project.
- Corrected the design's final-gate paragraph: `gitx.Worktree.ChangedSince` and `gitx.Repo.FileAt` already do what the
  design described as new `DiffNamesSince` and `ShowAt` methods.

### Task 4

- The design said the gate needed no new git method. `gitx.Repo.FileAt` errors when the path is missing at the
  revision, so a doc new at the run base would fail the gate instead of comparing as all additions. Added
  `gitx.Repo.ShowAt`, which returns nil for a missing path, and left `FileAt` unchanged for callers that require the
  file.

## Open issues

### Task 3

- The final gate does not enforce the guard yet. `check` catches working-tree edits, including the pre-commit `--fast`
  path; the run-diff rule is the next task.
- A file-guard violation fires on any byte change, including whitespace-only edits. That is intended for `architecture`.
- The repo's `GLOSSARY.md` still has no front matter, so `good-vibes docs lint` reports one warning. Phase 3 rewrites
  that file.

### Task 4

- The gate computes the guard issues before the reviewers run, as the design's sequence shows. A blocked round
  therefore still pays for a reviewer turn. Skipping the reviewers when the guard already fails would be cheaper but
  would change the combined issue list the design describes.
- A worker that edits the accepted proposal to add `amends` mid-run can unlock a doc. `check` has the same rule, so the
  two paths agree; the proposal's own review is the place that catches it.

## Next-phase notes

### Task 3

- Reuse `docs.Guard` and `docs.Violation.Message` in `finalReviewStep`. Scope the allowed set to the run's own change,
  not every active change, and compare `gitx.Worktree.ChangedSince(r.run.Base)` names with `gitx.Repo.FileAt(base, path)`.
- Prepend guard issues before the no-reviewer shortcut so a verify-only run still blocks, and let the existing fix loop
  and round budget handle them.
- Keep the issue text in the same shape as the check finding: name the doc and, for a glossary, the changed terms.

### Task 4

- Phase 3 adds `ARCHITECTURE.md` and `GLOSSARY.md`. This change already lists both in `amends` and is accepted, so its
  own final gate allows those edits.
- `GLOSSARY.md` still needs front matter and real entries for `good-vibes check` and `docs lint` to pass on the repo.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/change/proposal.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/check.go`
- `internal/cli/cli_test.go`
- `internal/docs/highlevel.go`
- `internal/docs/highlevel_test.go`
- `internal/docs/lint.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/run_test.go`
- `internal/templates/files/proposal.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 3.9s, test 1m3.1s, docs 400ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
