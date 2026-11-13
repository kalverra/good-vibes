# Task 3 notes

## Done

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

## Deviations

- `check.Options` gained a `Store` field so the single-change `check` path and `check.All` share the allowed set without
  changing `check.Docs`'s signature. `Docs` builds a store from the config when the field is nil, so a direct call still
  guards its project.
- Corrected the design's final-gate paragraph: `gitx.Worktree.ChangedSince` and `gitx.Repo.FileAt` already do what the
  design described as new `DiffNamesSince` and `ShowAt` methods.

## Open issues

- The final gate does not enforce the guard yet. `check` catches working-tree edits, including the pre-commit `--fast`
  path; the run-diff rule is the next task.
- A file-guard violation fires on any byte change, including whitespace-only edits. That is intended for `architecture`.
- The repo's `GLOSSARY.md` still has no front matter, so `good-vibes docs lint` reports one warning. Phase 3 rewrites
  that file.

## Next-phase notes

- Reuse `docs.Guard` and `docs.Violation.Message` in `finalReviewStep`. Scope the allowed set to the run's own change,
  not every active change, and compare `gitx.Worktree.ChangedSince(r.run.Base)` names with `gitx.Repo.FileAt(base, path)`.
- Prepend guard issues before the no-reviewer shortcut so a verify-only run still blocks, and let the existing fix loop
  and round budget handle them.
- Keep the issue text in the same shape as the check finding: name the doc and, for a glossary, the changed terms.
