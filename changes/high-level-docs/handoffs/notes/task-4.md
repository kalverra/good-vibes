# Task 4

## Done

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

- The design said the gate needed no new git method. `gitx.Repo.FileAt` errors when the path is missing at the
  revision, so a doc new at the run base would fail the gate instead of comparing as all additions. Added
  `gitx.Repo.ShowAt`, which returns nil for a missing path, and left `FileAt` unchanged for callers that require the
  file.

## Open issues

- The gate computes the guard issues before the reviewers run, as the design's sequence shows. A blocked round
  therefore still pays for a reviewer turn. Skipping the reviewers when the guard already fails would be cheaper but
  would change the combined issue list the design describes.
- A worker that edits the accepted proposal to add `amends` mid-run can unlock a doc. `check` has the same rule, so the
  two paths agree; the proposal's own review is the place that catches it.

## Next-phase notes

- Phase 3 adds `ARCHITECTURE.md` and `GLOSSARY.md`. This change already lists both in `amends` and is accepted, so its
  own final gate allows those edits.
- `GLOSSARY.md` still needs front matter and real entries for `good-vibes check` and `docs lint` to pass on the repo.
