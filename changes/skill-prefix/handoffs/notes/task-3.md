# Task 3 notes

## Done

- Ran `good-vibes init --harness claude` in this repo with the freshly built binary. All five repo skills printed
  `moved` once: `.agents/skills/<step>` became `.agents/skills/gv-<step>` and each front matter now reads
  `name: gv-<step>`.
- The run dropped the five old `.claude/skills/<step>` symlinks and wrote relative
  `.claude/skills/gv-<step> -> ../../.agents/skills/gv-<step>` links that resolve.
- A second `init --harness claude` prints only `skipped`/`unchanged` lines, so the migration is idempotent on this
  repo.
- `go test ./internal/...` and `go run ./cmd/good-vibes docs lint` pass after the move.

## Deviations

None.

## Open issues

- `.agents/skills/gv-implement/SKILL.md` still says "close the change with the `close` skill" in its last step. This is
  pre-existing stale prose, not something the move introduced, and the design's "moved folder with stale text" risk
  covers it. The Phase 2 `rg` for bare skill names should catch it and point it at `gv-close`.
- The repo's own `.agents/skills/gv-propose/SKILL.md` is older than the embedded template: it lacks the `depends_on`
  paragraph. That drift is already recorded in `docs/decisions/effort-criteria.md` and
  `docs/decisions/link-tickets.md`.
- `docs/guides/agent-access.md` still describes `good-vibes-<step>` stubs; the next task rewrites it.

## Next-phase notes

- The next task owns the docs rewrite and the final `rg` for bare skill names. Include `.agents/skills/gv-implement` in
  that sweep, and treat the `close` mention as a skill-text fix, not history.
- Do not re-run `init --force` to refresh the repo skills; it would overwrite the hand edits the migration deliberately
  preserved. Align the stale `propose` copy by hand if the docs task touches it.
