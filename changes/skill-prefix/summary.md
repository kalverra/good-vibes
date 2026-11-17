---
slug: skill-prefix
run: 20261117-200810-skill-prefix
outcome: done
generated: 2026-11-17T20:27:25Z
---

# Run summary: skill-prefix

## Outcome

- Status: done
- Branch: skill-prefix
- Close-out: drafted
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 4
- Duration: 17m4s
- Cost: $0.31
- Fresh input tokens: 362361
- Cache read tokens: 14476036
- Cache write tokens: 0
- Output tokens: 97208

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 14935605 | $0.31 |

## Phases

### Phase 1: Name skills gv-<step> and migrate old installs

Tasks:

- [x] Add `SkillPrefix`, `SkillName`, and `LegacyStubName` in `internal/templates`, rename the five embedded skills' `name:` to `gv-<step>`, and use `SkillName` in `init` (repo folder and harness link), the stub name, the repo-skill hints, the guide's override path, `guide <step|gv-step>`, and the `implement` prompt and skill text; refresh the `agents.md` and stub goldens
- [x] Migrate old installs: move `.agents/skills/<step>` to `gv-<step>` with the `name:` rewrite, drop the matching old harness links, and have `skills install` and `skills remove` clean up marked `good-vibes-<step>` stubs, with fixture tests for each rule in Approach

Phase totals: 2 checkpoints, 9m18s, $0.14, 5488722 input / 52256 output / 5321580 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `SkillPrefix`, `SkillName`, and `LegacyStubName` in `internal/templates`, rename the five embedded skills' `name:` to `gv-<step>`, and use `SkillName` in `init` (repo folder and harness link), the stub name, the repo-skill hints, the guide's override path, `guide <step|gv-step>`, and the `implement` prompt and skill text; refresh the `agents.md` and stub goldens

- Added `templates.SkillPrefix` (`"gv-"`), `templates.SkillName(step)`, and `templates.LegacyStubName(step)`; removed
  `templates.StubName`.
- Renamed the five embedded skills' front matter to `name: gv-<step>` and refreshed the skill and `agents.md` goldens.
- `init` writes and links `.agents/skills/gv-<step>` and `.claude/skills/gv-<step>`.
- `skills install` and `skills remove` use `gv-<step>` stubs; the stub body names `gv-<step>` and its help text says
  `gv-<step>`.
- `guide` accepts `gv-<step>` as well as `<step>`, names `.agents/skills/gv-<step>/SKILL.md` in the repo override, and
  the repo-skill hints stat the prefixed path. The implement prompt and skill name `gv-implement` and `gv-close`.

### Task 2: Migrate old installs: move `.agents/skills/<step>` to `gv-<step>` with the `name:` rewrite, drop the matching old harness links, and have `skills install` and `skills remove` clean up marked `good-vibes-<step>` stubs, with fixture tests for each rule in Approach

- Added `internal/cli/migrate.go`. `init` now moves a `.agents/skills/<step>` folder whose front matter `name:` is
  that step to `.agents/skills/gv-<step>`, rewrites only the `name:` line, and keeps the rest of the file and any
  extra files in the folder. A folder with a different `name:` is left and printed as `left`; when both names exist it
  prints a `warning` and deletes nothing.
- The migration drops the old `.claude/skills/<step>` entry when it is a symlink to the moved folder or a copied
  folder whose `SKILL.md` matches the pre-rewrite skill bytes, then writes the matching `gv-<step>` link. Any other
  entry is left and printed as `left`.
- `skills install` and `skills remove` remove a marked `good-vibes-<step>/SKILL.md` and prune its folder before
  touching the `gv-<step>` stub. An unmarked old stub stays and prints `skipped`. Both help texts mention the cleanup.
- Added `internal/cli/migrate_test.go` with fixture tests for the move with a hand edit, identical vs. differing
  copies, a foreign repo skill, both names present, a second run, and install/remove stub cleanup.
- Corrected the design's harness-link rule: the symlink is compared by path because the move leaves it dangling, and
  copies are compared to the pre-rewrite bytes.

### Phase 2: Dogfood and docs

Tasks:

- [x] Run `good-vibes init --harness claude` in this repo to move its own skills to `gv-<step>`
- [x] Docs: rewrite skill names in `README.md`, `AGENTS.md`, the embedded `agents.md`, `docs/guides/getting-started.md`, `docs/guides/agent-access.md` (including the stub-prefix explanation), `docs/guides/tickets.md`, `docs/concepts/change-lifecycle.md`, and `docs/reference/commands.md`; then `rg` for bare skill names to confirm none remain outside `changes/` and `docs/decisions/`

Phase totals: 2 checkpoints, 6m39s, $0.14, 8666079 input / 36367 output / 8524470 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/implement-sessions.md — still true: it describes what the prompt carries (phase, rules, proposal, design, handoff) and never names a skill path; the prompt change only renames the skill it points at. (claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: it covers `init --site`, which this change did not alter; the new migration step runs before skill writing and does not touch site files. (claude@claude-sonnet-5-5)
