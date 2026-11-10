# Phase 2 handoff

## Done

- Extracted `hasRepoSkill(dir, step)` in `internal/cli/guide.go` and used it in both the guide and the hints.
- Added one `Next:` line after `propose` scaffolds, after `design` scaffolds, and after `design` confirms or finds the
  design already done. A repo with `.agents/skills/<step>/SKILL.md` gets the old output, so `init`'d repos and
  orchestrated runs see no extra line.
- Added `good-vibes skills install` and `good-vibes skills remove` with `--harness`, `--dir`, and `--force`. Install
  writes `good-vibes-<step>/SKILL.md` into each selected user folder; remove deletes only files with the managed marker
  and prunes an empty stub folder.
- Added `App.Home` as the injectable home seam, plus `StubSkill`, `StubName`, `SkillDescription`, and `StubMarker` in
  `internal/templates`. Stub front matter copies the embedded skill's description unchanged, and its body points at
  `good-vibes guide <step>`.
- Confirmed every harness path in `userSkillDirs` against the harness docs and recorded the source URL in the table
  comment: `claude` (`~/.claude/skills`), `codex` (`~/.agents/skills`), `opencode`
  (`~/.config/opencode/skills`), and `agy` (`~/.gemini/config/skills`).
- Tests cover the file state machine (created, unchanged, updated, skipped, replaced, removed), the managed marker, the
  description match against the embedded skill, `--dir`, unknown harnesses, both-target rejection, and that nothing
  lands in the project dir.
- Updated `docs/reference/commands.md`, `docs/guides/getting-started.md`, and `docs/llms.txt`, and added
  `docs/guides/agent-access.md`.
- Ran the by-hand harness check from the design. Built the phase binary, installed the Claude stubs, and asked Claude
  Code in an empty `git init` repo to "use good-vibes to write a proposal for rate-limit-api". It loaded
  `good-vibes-propose`, ran `good-vibes guide propose`, wrote `changes/rate-limit-api/proposal.md`, ran
  `good-vibes check rate-limit-api`, and stopped at `proposed`. The repo gained only `changes/` plus Claude Code's own
  `.claude/.cc-writes`; no `AGENTS.md`, `.agents/`, or `good-vibes.toml`. The stubs were removed afterwards.

## Deviations

- The design's table named only `claude` and `codex`. `opencode` and `agy` joined it because their docs name a
  user-level folder. `--dir` remains the escape hatch for every other harness.
- `--harness` and `--dir` are mutually exclusive and fail with a clear error. The design did not say which wins; an
  error avoids silently ignoring one selector.
- With no `--harness`, install picks only harness folders that already exist. When none exist it fails and points at
  `--harness` and `--dir` instead of writing nowhere. The design implied the default but not the empty case.
- The state diagram says a managed file is rewritten and reported unchanged when equal. The code reports `unchanged`
  without a write when the bytes match, and `updated` when they differ. The outcome is the same; the extra write is
  skipped.
- The stub body wraps differently from the sketch in the design, but carries the same marker, guide command, and repo
  override sentence.
- The by-hand check needed a freshly built binary: the `good-vibes` on `PATH` predates `guide` and `skills`. That is a
  stale local install, not a code problem.

## Open issues

- Only Claude went through the by-hand loop. The Codex, OpenCode, and Antigravity paths are confirmed from their docs
  but no agent loaded a stub from those folders.
- Hints run `hasRepoSkill` against the project dir without checking whether it is a git repo. That matches `guide`'s
  in-repo rule and is harmless outside a repo.
- `guide` outside a git repo still skips both notes, and only the in-repo override path is tested.
- `guide/bare.md` stays empty because Phase 1 found no bare-repo gap. A future non-empty note still has no test that
  proves it is appended.
- The installed `good-vibes` on this machine is older than the change. Stubs only appear once a binary with `skills`
  is on `PATH`, so this corrects itself on reinstall, but a stale binary earlier on `PATH` would make a stub's
  `guide` call fail.

## Next-phase notes

- The design has only two phases, so this is the last implementation phase. The change is ready for a close-out, not
  another phase.
- Keep `TestInitAgentsBlockUnchanged` passing: it locks the `AGENTS.md` block to the `Guide: false` render. Hints and
  install code must not change that block.
- Keep `guide/bare.md` and its empty golden. The golden test renders every embedded template, so deleting the file
  breaks it.
- The stub's trigger text comes from the embedded skill. If a skill description changes, `skills install` refreshes it
  on the next run; do not copy descriptions into the command or docs.
- Reuse the `guide <step>` phrasing in any later hint or prompt so agents see one consistent instruction.

## Files touched

- `docs/guides/agent-access.md`
- `docs/guides/getting-started.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/guide.go`
- `internal/cli/hints_test.go`
- `internal/cli/skills.go`
- `internal/cli/skills_test.go`
- `internal/templates/templates.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
