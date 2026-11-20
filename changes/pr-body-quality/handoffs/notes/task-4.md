# Task 4

## Done

- Updated `parsePRBodySource` and `RenderPRBody` in `internal/change/prbody.go` to read `## Overview` (from ADRs or active-change `closeout.md`) and prefer its Mermaid diagrams over `## Decision` (falling back to `## Decision` when `## Overview` has no `mermaid` fence).
- Removed `touched` front-matter parsing, `"Touched areas"` `<details>` block generation, `hasDetailsSummary`, and the unused `gopkg.in/yaml.v3` import from `internal/change/prbody.go` while leaving ADR `touched` front matter untouched.
- Added unit tests in `internal/change/prbody_test.go` covering `## Overview` diagram priority, `## Decision` fallback (absent or prose-only `## Overview`), active-change close-out `## Overview` priority, and `"Touched areas"` omission, and updated `internal/cli/prbody_test.go` to assert `"Touched areas"` is absent.

## Deviations

- Also updated `internal/cli/prbody_test.go` (`assert.NotContains(t, out, "Touched areas")`) because its existing assertion expected the removed `"Touched areas"` block.

## Open issues

None.

## Next-phase notes

Task 5 can now update `parseConsequences` and `splitBulletSummary` in `internal/change/prbody.go` for plain-text standalone category headers and zero-duplication `<details>`/plain-bullet rendering.

## Commit

Prefer Overview diagrams and drop Touched areas in PR body

PR bodies should highlight the post-implementation architecture diagram from close-out rather than pre-implementation proposal diagrams, falling back to Decision only for older ADRs. Dropping the redundant Touched areas block removes noise that duplicates GitHub's Files Changed tab while keeping ADR front-matter metadata intact for docs lookup.
