# Phase 2: Phase 2: Dogfood and docs

## Done

### Task 3: Run `good-vibes init --harness claude` in this repo to move its own skills to `gv-<step>`

- Ran `good-vibes init --harness claude` in this repo with the freshly built binary. All five repo skills printed
  `moved` once: `.agents/skills/<step>` became `.agents/skills/gv-<step>` and each front matter now reads
  `name: gv-<step>`.
- The run dropped the five old `.claude/skills/<step>` symlinks and wrote relative
  `.claude/skills/gv-<step> -> ../../.agents/skills/gv-<step>` links that resolve.
- A second `init --harness claude` prints only `skipped`/`unchanged` lines, so the migration is idempotent on this
  repo.
- `go test ./internal/...` and `go run ./cmd/good-vibes docs lint` pass after the move.

### Task 4: Docs: rewrite skill names in `README.md`, `AGENTS.md`, the embedded `agents.md`, `docs/guides/getting-started.md`, `docs/guides/agent-access.md` (including the stub-prefix explanation), `docs/guides/tickets.md`, `docs/concepts/change-lifecycle.md`, and `docs/reference/commands.md`; then `rg` for bare skill names to confirm none remain outside `changes/` and `docs/decisions/`

- Rewrote every skill name in the task's docs: `README.md`, `AGENTS.md`, the embedded `agents.md`, `getting-started.md`,
  `agent-access.md`, `tickets.md`, `change-lifecycle.md`, and `commands.md` now name `gv-<step>` skills, the
  `.agents/skills/gv-<step>/` path, and the `gv-<step>` stub. `agent-access.md` explains why a stub and a repo skill
  share one name and how install/remove clean up marked `good-vibes-<step>` stubs.
- `commands.md` now describes the `init` migration (`moved`, `left`, the both-exist warning), the accepted
  `guide <step|gv-step>` spellings, and the prefixed stub lifecycle.
- Fixed the names the sweep also found outside the task's file list: `docs/reference/config.md`,
  `docs/reference/change-files.md`, `docs/concepts/orchestrated-runs.md`, `GLOSSARY.md`, and the repo's own
  `.agents/skills/gv-implement/SKILL.md`, which still said the `close` skill.
- Refreshed the `agents.md` golden and the `TestAgentsGuideParagraph` expectation for the new folder path.
- `go test ./...`, `golangci-lint run ./internal/templates/... ./internal/cli/...`,
  `GOOD_VIBES_HERDR_CHECK=1 go test -run '^TestCheckEmbeddedMod$' ./internal/herdr/`, and `good-vibes docs lint` pass.
  The repo-wide sweep for backticked bare names leaves only command, config, and `guide` step arguments.

## Deviations

### Task 4

- `GLOSSARY.md` was not on the task's list, but it said the `close` skill. Fixing it needs the high-level guard to
  allow the edit, so the proposal gained `amends: [glossary]`. The edit renames the skill and changes nothing else.
- `docs/reference/config.md`, `docs/reference/change-files.md`, and `docs/concepts/orchestrated-runs.md` were also off
  the list. The sweep found bare skill names there, and the task asks for none left outside history, so they are fixed.
- `internal/templates/templates_test.go` asserted the old `in .agents/skills/` sentence. Updated to the new path so the
  docs contract and the template agree.

## Open issues

### Task 3

- `.agents/skills/gv-implement/SKILL.md` still says "close the change with the `close` skill" in its last step. This is
  pre-existing stale prose, not something the move introduced, and the design's "moved folder with stale text" risk
  covers it. The Phase 2 `rg` for bare skill names should catch it and point it at `gv-close`.
- The repo's own `.agents/skills/gv-propose/SKILL.md` is older than the embedded template: it lacks the `depends_on`
  paragraph. That drift is already recorded in `docs/decisions/effort-criteria.md` and
  `docs/decisions/link-tickets.md`.
- `docs/guides/agent-access.md` still describes `good-vibes-<step>` stubs; the next task rewrites it.

### Task 4

- `docs/llms.txt` and `docs/decisions/llms.txt` were already stale at `HEAD`; `good-vibes check skill-prefix` warns once
  per map. Regenerating them rewrites the decision section of the main map and is unrelated to this change, so the
  checked-in copies are untouched.
- The design's manual check (install the stub beside a repo skill and confirm Claude Code and OpenCode list one
  `gv-propose` and load the repo copy) has not been run.
- The repo's `.agents/skills/gv-propose/SKILL.md` is still older than the embedded template: it lacks the `depends_on`
  paragraph. Pre-existing drift, left alone on purpose.

## Next-phase notes

### Task 3

- The next task owns the docs rewrite and the final `rg` for bare skill names. Include `.agents/skills/gv-implement` in
  that sweep, and treat the `close` mention as a skill-text fix, not history.
- Do not re-run `init --force` to refresh the repo skills; it would overwrite the hand edits the migration deliberately
  preserved. Align the stale `propose` copy by hand if the docs task touches it.

### Task 4

- The close-out should mention the `docs/llms.txt` staleness if it wants a clean `good-vibes check`, or regenerate both
  maps in a separate change.
- Before closing, run the design's manual harness check. If a harness double-lists the stub and repo skill, the design's
  fallback is a stub description that defers to the repo's `gv-<step>`, plus a note naming the harness in
  `docs/guides/agent-access.md`.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `.agents/skills/gv-implement/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `.claude/skills/close`
- `.claude/skills/design`
- `.claude/skills/docs`
- `.claude/skills/gv-close`
- `.claude/skills/gv-design`
- `.claude/skills/gv-docs`
- `.claude/skills/gv-implement`
- `.claude/skills/gv-propose`
- `.claude/skills/implement`
- `.claude/skills/propose`
- `AGENTS.md`
- `GLOSSARY.md`
- `README.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/agent-access.md`
- `docs/guides/getting-started.md`
- `docs/guides/tickets.md`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/templates/files/agents.md`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/agents.md`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 2s, test 50.9s, docs 1.2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
