# Phase 7: Phase 7: Trim the orchestrated-runs concept

## Done

### Task 12: Docs: rewrite `docs/concepts/orchestrated-runs.md` as a concept under the default budget, move mechanics into `orchestrate` package comments or the generated references, replace restated rules with links, drop its `budget` override, and fix `covers` and `related` on the docs that pointed into it.

- Rewrote `docs/concepts/orchestrated-runs.md` from 1,394 lines to 194, under the default 250-line concept budget. It
  now names the stages, the people and binary roles, review, parallel groups, landing, the final gate, close-out, and
  resume, and links to the references that own the fields and keys.
- Dropped the `budget` override, so the concept uses the default line, span, and Mermaid-only fence limits.
- Narrowed `covers` to `internal/gate`, `internal/gitx`, `internal/publish`, and `internal/ship`. Run state and the Herdr
  guide already own the orchestrate, runview, feed, watch, runner, herdr, and TUI paths. Added the references the page
  links to in `related`.
- Added a package comment in `internal/orchestrate/doc.go` for the loop, lane, final-gate, docs-pass, and resume
  mechanics, and removed the old package comment from `state.go` so the package has one.
- Corrected the config reference's pair-ranking paragraph, which pointed at the old concept section for details it no
  longer held, and regenerated `docs/reference/config.md` and `docs/llms.txt`.

## Deviations

### Task 12

- The design said mechanics move into `orchestrate` package comments. The package comment carries the loop shape; the
  per-file comments in `group.go`, `commit.go`, `final.go`, and `prompt.go` already carry the detailed mechanics, so I
  did not duplicate them into the package comment.
- I kept the section headings that other docs link to (`#picking-agents`, `#readiness-checks`, `#final-gate`,
  `#reviewer-prompts`, and the rest) and shortened their bodies instead of renaming them. That preserves every anchor in
  the config reference, commands reference, Herdr guide, and change lifecycle.

## Open issues

### Task 12

- `internal/tui/land.go`, `form.go`, `inline.go`, and the other run-specific TUI files now map to `herdr` only through
  its broad `internal/tui` cover. If a landing-screen or start-screen doc appears, give those files a narrower home.
- `docs for internal/orchestrate` now returns `run-state`, not this concept. That is deliberate: the concept describes
  the loop, and the reference owns the saved record.
- The two pre-existing `docs lint` warnings remain: `build-version` has a short summary and `change-files` has no
  generated region.

## Next-phase notes

### Task 12

- Phase 7 is the last task, so the change is ready to close. `docs generate --check`, `docs lint`, `docs names`, `docs
  fences`, `rumdl check docs/concepts/orchestrated-runs.md`, and `go test ./tools/docgen ./internal/config
  ./internal/orchestrate` pass.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/llms.txt`
- `docs/reference/config.md`
- `internal/config/defaults.toml`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-12
- Verify: verify passed: gv-fix 300ms, lint 7.9s, markdown 0s, test 17.4s, test-runs 1m58s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
