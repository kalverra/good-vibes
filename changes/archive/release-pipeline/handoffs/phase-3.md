# Phase 3 handoff

## Done

- `go test ./...` passes, `golangci-lint run ./...` reports no issues, and `typos .` is clean.
- `actionlint` passes on the release workflow.
- `goreleaser check` validated the config with a temporary `origin` remote, which was removed afterward. `goreleaser build --snapshot --clean` built all four targets and the stamped binary printed `good-vibes version 0.0.0-SNAPSHOT-none`.
- `good-vibes docs index` and `good-vibes check` pass; `docs stale` is clean.

## Deviations

- The design's local verification step assumes `goreleaser check` can run without a remote. It cannot: the `scm` validation lists refs from the remote. The workaround is a temporary remote, documented here for the next release.
- The cask hook uses the `install` form that works on goreleaser 2.18. Version 2.19 deprecates it in favor of `install_steps`; the workflow's `~> v2` will warn until the config moves.

## Open issues

- Publishing is still unverified: no remote, no `HOMEBREW_TAP_GITHUB_TOKEN`. The first tagged release is the test.
- No code signing or notarization. Homebrew handles quarantine; direct downloads may not.

## Files touched

- `changes/release-pipeline/design.md`
- `changes/release-pipeline/handoffs/phase-1.md`
- `changes/release-pipeline/handoffs/phase-2.md`
- `changes/release-pipeline/handoffs/phase-3.md`

## Next-phase notes

- The change closes with this handoff. The ADR at `docs/decisions/release-pipeline.md` records the goreleaser and tap decision.
- Milestone 3 is complete after this change. Milestone 4 is the orchestrator and the remaining harness adapters.
