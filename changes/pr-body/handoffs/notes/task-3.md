# Task 3

## Done

- Regenerated `docs/reference/commands.md` via `go run ./cmd/good-vibes docs generate` to add `good-vibes pr-body <slug> [--remote <name>]`.
- Documented `good-vibes pr-body` (ADR-first resolution with active change fallback, GitHub permalink resolution across deleted change files, and offline relative-path fallback) under `## Drafting a PR body` in `docs/concepts/change-lifecycle.md`.
- Verified with `go run ./cmd/good-vibes docs lint` (0 errors) and `go run ./cmd/good-vibes docs generate --check` (ok).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- All Phase 2 tasks are complete; ready for final checks and close-out.
