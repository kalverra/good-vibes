# Phase 1: Phase 1: Pure ADR-to-PR-body renderer

## Done

### Task 1: Add `PRBodyInput`, `PRBodyLinks`, and `RenderPRBody` in `internal/change/prbody.go` to draft `## Intent`, `## Changes` (up to 2 captioned Mermaid diagrams plus GitHub-safe `<details>` blocks with `<code>` in `<summary>`), optional `## Notes`, and the `Docs: [Proposal] · [Design] · [ADR]` footer from an ADR or active change fallback, with table tests in `internal/change/prbody_test.go`.

- Added `PRBodyLinks`, `PRBodyInput`, and `RenderPRBody` in `internal/change/prbody.go` to render `## Intent`, `## Changes` (up to 2 captioned Mermaid diagrams plus GitHub-safe `<details>` blocks with `<code>` in `<summary>`), optional `## Notes` (up to 3 trade-off/risk bullets), and the `Docs: [Proposal] · [Design] · [ADR]` footer.
- Supported both closed ADRs (with `touched:` front matter) and active change fallbacks (`Proposal` + optional `Closeout` and `Summary` `## Phases`).
- Added table tests in `internal/change/prbody_test.go` covering closed ADRs, diagram/note caps, zero-diagram/no-note omission, active change fallbacks, partial/empty footer links, and empty-input errors.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- Phase 2 can call `change.RenderPRBody(change.PRBodyInput{...})` directly once `internal/gitx/permalink.go` and `internal/cli/prbody.go` resolve the ADR/change files and `PRBodyLinks`.

## Files touched

- `internal/change/prbody.go`
- `internal/change/prbody_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 6.6s, test 58.7s, docs 1.8s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
