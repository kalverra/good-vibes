# Task 12

## Done

- Set the design's budgets in `internal/config/defaults.toml`: `concept` 250 lines, 60 spans per 100, Mermaid fences
  only, and a diagram in Overview; `guide` 300 lines and 60 spans; `runbook` 200 lines and 60 spans; `reference` 600
  lines; `decision` none.
- Added an `## Overview` with a high-level Mermaid diagram to `change-lifecycle`, `implement-sessions`, `living-docs`,
  and `orchestrated-runs`. `living-docs` lost its hand-written `markdown` snippet, which now links to the config
  reference instead, so every concept doc uses Mermaid alone.
- Added reasoned overrides: `orchestrated-runs` at 1200 lines, 70 spans per 100, and `toml`, `sh`, and `markdown`
  fences; `herdr` at 500 lines; `config` at 760 lines. Trimmed `change-lifecycle` under the span cap with no override.
- Documented the built-in budgets in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`, including a
  per-type defaults table and the `concept` Overview rule; the generated key table now reads `per type`.
- Updated the tests that assumed concept docs have no diagram and built-in types have no budget. `docs lint --all`,
  `docs generate --check`, `check`, and `go test ./...` pass.

## Deviations

- The design measured `living-docs` with a `markdown` fence and still planned `mermaid` as the only concept fence. The
  generated-region snippet moved out of the concept to `docs/reference/config.md#generated-doc-regions` rather than
  adding a second override, so the concept rule stays as designed.
- Task 11 cut `change-lifecycle` from 222 to 131 lines by removing mostly fence lines, so its span density rose from
  the design's 65 to 82 even though the span count fell. The doc now trims repeated command and status names in prose
  and stays under 60 with no override, which the design's verification requires.
- Override caps carry headroom above today's measurement: 1200 lines for 1160, 500 for 478, and 760 for 736. The stale
  check only compares against the type budget, so this does not hide growth.
- The config key table's four type-budget rows say `per type` instead of `0` / `[]`, because the built-in tables now
  set values while a new type still starts off. The meaning column still explains that `0` and an empty list mean no
  cap.

## Open issues

- The concept template at `internal/templates/files/docs/concept.md` tells the writer to add a Mermaid diagram but
  contains no fence. A concept doc generated from it and linted before it is filled in gets a `diagram` finding. Left
  alone because the template is a comment-filled starter and this task did not name it.

## Next-phase notes

- None; this is the last task. The final gate should still run `docs lint --all`, `docs generate --check`,
  `good-vibes check`, and `go test ./...` on the merged tree.
- Every override now names a reason a reviewer can check, and `change-lifecycle` has no override and no fence but
  Mermaid, matching the design's verification.
