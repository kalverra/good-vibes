# Close-out

## Consequences

- Finding the living docs and past decisions behind any file or package now takes one read-only command (`good-vibes docs for`) instead of scanning `llms.txt` maps by hand.
- Closing a change automatically stamps `touched` package directories and `related` living doc IDs onto the ADR without manual editing, while keeping ADRs out of `docs impact` and exempt from `os.Stat` lint failures when code moves.
- `good-vibes done` now scans `docs/` and inspects git diff or handoff files once per close, and agent instructions carry one more pre-edit lookup step.
- We would revisit collapsing `touched` to parent directories if large packages accumulate many unrelated ADRs, or if `--git` needs a configurable commit window beyond 200 commits.

## Alternatives considered

- **Inline doc or ADR comments in source files.** Rejected because they scatter maintenance across every source file and rot silently when docs or files move.
- **Separate lookup database or full-text/vector search.** Rejected because it duplicates git and YAML front matter when deterministic path matching over front matter suffices.
- **Allowing `covers` on ADRs instead of adding `touched`.** Rejected because `covers` is a live contract checked with `os.Stat` and `docs impact`. Mixing immutable history into `covers` would break lint on refactors or put ADRs on the impact list.
- **Running `git log` by default in `docs for`.** Rejected to keep normal lookups fast, subprocess-free, and usable outside git checkouts; `--git` makes history lookup opt-in for legacy ADRs.
- **Retroactively rewriting existing ADRs.** Rejected because older ADRs can still surface via transitive `related` links or `--git` without churning historical files.

## Implementation notes

- Implementation followed the design without deviations.
- Existing ADRs without `touched` front matter only surface in `docs for` through transitive `related` links or `--git`, and `--git` only inspects the most recent 200 commits touching the queried paths.
- Collapsing `touched` paths to parent directories keeps ADR front matter small, at the cost of matching all ADRs that touched any file in the same package directory.
- Provenance capture is best-effort: if neither a run diff nor handoff `Files touched` entries exist, `good-vibes done` succeeds with empty provenance.

## Follow-ups

None.
