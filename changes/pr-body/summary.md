---
slug: pr-body
run: 20261119-214014-pr-body
outcome: done
generated: 2026-11-19T21:53:38Z
---

# Run summary: pr-body

## Outcome

- Status: done
- Branch: pr-body
- Close-out: written
- Final verdict: agy@gemini-4-hydrogen-high approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 3
- Duration: 10m23s
- Cost: $—
- Fresh input tokens: 0
- Cache read tokens: 0
- Cache write tokens: 0
- Output tokens: 0

## Phases

### Phase 1: Pure ADR-to-PR-body renderer

Tasks:

- [x] Add `PRBodyInput`, `PRBodyLinks`, and `RenderPRBody` in `internal/change/prbody.go` to draft `## Intent`, `## Changes` (up to 2 captioned Mermaid diagrams plus GitHub-safe `<details>` blocks with `<code>` in `<summary>`), optional `## Notes`, and the `Docs: [Proposal] · [Design] · [ADR]` footer from an ADR or active change fallback, with table tests in `internal/change/prbody_test.go`.

Phase totals: 1 checkpoints, 4m14s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `PRBodyInput`, `PRBodyLinks`, and `RenderPRBody` in `internal/change/prbody.go` to draft `## Intent`, `## Changes` (up to 2 captioned Mermaid diagrams plus GitHub-safe `<details>` blocks with `<code>` in `<summary>`), optional `## Notes`, and the `Docs: [Proposal] · [Design] · [ADR]` footer from an ADR or active change fallback, with table tests in `internal/change/prbody_test.go`.

- Added `PRBodyLinks`, `PRBodyInput`, and `RenderPRBody` in `internal/change/prbody.go` to render `## Intent`, `## Changes` (up to 2 captioned Mermaid diagrams plus GitHub-safe `<details>` blocks with `<code>` in `<summary>`), optional `## Notes` (up to 3 trade-off/risk bullets), and the `Docs: [Proposal] · [Design] · [ADR]` footer.
- Supported both closed ADRs (with `touched:` front matter) and active change fallbacks (`Proposal` + optional `Closeout` and `Summary` `## Phases`).
- Added table tests in `internal/change/prbody_test.go` covering closed ADRs, diagram/note caps, zero-diagram/no-note omission, active change fallbacks, partial/empty footer links, and empty-input errors.

### Phase 2: GitHub permalinks, `good-vibes pr-body` CLI command, and living docs

Tasks:

- [x] Add `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink.go` and wire `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and `internal/cli/cli.go` (resolving ADR first, falling back to active change files, and resolving Proposal/Design/ADR permalinks with offline fallback), with tests in `internal/gitx/permalink_test.go` and `internal/cli/prbody_test.go`.
- [x] Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes pr-body` in `docs/concepts/change-lifecycle.md`.

Phase totals: 2 checkpoints, 5m31s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink.go` and wire `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and `internal/cli/cli.go` (resolving ADR first, falling back to active change files, and resolving Proposal/Design/ADR permalinks with offline fallback), with tests in `internal/gitx/permalink_test.go` and `internal/cli/prbody_test.go`.

- Added `GitHubBaseURL` and `LastCommitWithPath` on `*gitx.Repo` in `internal/gitx/permalink.go` to parse GitHub SSH/HTTPS remotes and resolve the last commit SHA where a path existed (including deleted change files).
- Added unit tests for `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink_test.go`.
- Added `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and registered it in `internal/cli/cli.go`, resolving ADRs first, falling back to active change files (`proposal.md`, `closeout.md`, `summary.md`), and resolving Proposal/Design/ADR permalinks with offline relative-path fallback.
- Added CLI tests in `internal/cli/prbody_test.go` covering closed changes with GitHub permalinks, custom `--remote`, active changes offline, closed changes without remotes, and unknown/invalid slug errors.

### Task 3: Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes pr-body` in `docs/concepts/change-lifecycle.md`.

- Regenerated `docs/reference/commands.md` via `go run ./cmd/good-vibes docs generate` to add `good-vibes pr-body <slug> [--remote <name>]`.
- Documented `good-vibes pr-body` (ADR-first resolution with active change fallback, GitHub permalink resolution across deleted change files, and offline relative-path fallback) under `## Drafting a PR body` in `docs/concepts/change-lifecycle.md`.
- Verified with `go run ./cmd/good-vibes docs lint` (0 errors) and `go run ./cmd/good-vibes docs generate --check` (ok).

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: `internal/gitx/permalink.go` only adds read-only remote URL parsing and path-history lookup for `good-vibes pr-body`, leaving orchestrated runs, worktree management, checkpoints, and the statement that pushing and opening PRs are not automated intact. (agy@gemini-4-hydrogen-high)
