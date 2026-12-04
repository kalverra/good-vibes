# Task 12: Trim the orchestrated-runs concept

## Done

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

- The design said mechanics move into `orchestrate` package comments. The package comment carries the loop shape; the
  per-file comments in `group.go`, `commit.go`, `final.go`, and `prompt.go` already carry the detailed mechanics, so I
  did not duplicate them into the package comment.
- I kept the section headings that other docs link to (`#picking-agents`, `#readiness-checks`, `#final-gate`,
  `#reviewer-prompts`, and the rest) and shortened their bodies instead of renaming them. That preserves every anchor in
  the config reference, commands reference, Herdr guide, and change lifecycle.

## Open issues

- `internal/tui/land.go`, `form.go`, `inline.go`, and the other run-specific TUI files now map to `herdr` only through
  its broad `internal/tui` cover. If a landing-screen or start-screen doc appears, give those files a narrower home.
- `docs for internal/orchestrate` now returns `run-state`, not this concept. That is deliberate: the concept describes
  the loop, and the reference owns the saved record.
- The two pre-existing `docs lint` warnings remain: `build-version` has a short summary and `change-files` has no
  generated region.

## Next-phase notes

- Phase 7 is the last task, so the change is ready to close. `docs generate --check`, `docs lint`, `docs names`, `docs
  fences`, `rumdl check docs/concepts/orchestrated-runs.md`, and `go test ./tools/docgen ./internal/config
  ./internal/orchestrate` pass.

## Commit

docs(concepts): trim orchestrated runs concept

The concept had grown into a second reference for every run mechanic. The run state and config references already own
those fields and keys, so the concept now names the stages, roles, and resume path and links out, while the package
comment keeps the loop mechanics beside the code.
