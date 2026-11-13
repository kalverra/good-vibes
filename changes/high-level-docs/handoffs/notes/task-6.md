# Task 6

## Done

- Wrote `ARCHITECTURE.md` as four diagram-led sections: overview, a layered code map, lifecycle and file-ownership
  invariants, and cross-cutting diagrams for config, harnesses, git and worktrees, and Herdr.
- Rewrote `GLOSSARY.md` with front matter and one `##` heading per term, keeping every existing term and adding the
  missing flow terms: turn, round, verify, gate, effort, tier, and the avoid lines.
- Regenerated `docs/llms.txt`; the high-level docs now lead the map under `## High-level`.
- `docs lint` and `good-vibes check` pass with no errors.

## Deviations

- The installed `good-vibes` binary predates this change and ignores `docs.high_level`, so `docs index` wrote the old
  map without the high-level group. I ran both `docs index` and `docs lint` through `go run ./cmd/good-vibes` to use
  the code in this worktree. The binary's own checks use the current build.

## Open issues

- None. The repo now has both high-level docs with front matter, so the lint warning from phase 2 is gone.

## Next-phase notes

- Every phase and task is done. The next step is the close-out, then `good-vibes done`, which folds it into an ADR.
- Keep the architecture diagrams module-level, as the doc does now, so renames inside a package do not invalidate it.
  The code map is the calibration for `max_prose_lines = 10`: each section stays well under it.
