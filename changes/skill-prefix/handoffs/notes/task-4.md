# Task 4 notes

## Done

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

- `GLOSSARY.md` was not on the task's list, but it said the `close` skill. Fixing it needs the high-level guard to
  allow the edit, so the proposal gained `amends: [glossary]`. The edit renames the skill and changes nothing else.
- `docs/reference/config.md`, `docs/reference/change-files.md`, and `docs/concepts/orchestrated-runs.md` were also off
  the list. The sweep found bare skill names there, and the task asks for none left outside history, so they are fixed.
- `internal/templates/templates_test.go` asserted the old `in .agents/skills/` sentence. Updated to the new path so the
  docs contract and the template agree.

## Open issues

- `docs/llms.txt` and `docs/decisions/llms.txt` were already stale at `HEAD`; `good-vibes check skill-prefix` warns once
  per map. Regenerating them rewrites the decision section of the main map and is unrelated to this change, so the
  checked-in copies are untouched.
- The design's manual check (install the stub beside a repo skill and confirm Claude Code and OpenCode list one
  `gv-propose` and load the repo copy) has not been run.
- The repo's `.agents/skills/gv-propose/SKILL.md` is still older than the embedded template: it lacks the `depends_on`
  paragraph. Pre-existing drift, left alone on purpose.

## Next-phase notes

- The close-out should mention the `docs/llms.txt` staleness if it wants a clean `good-vibes check`, or regenerate both
  maps in a separate change.
- Before closing, run the design's manual harness check. If a harness double-lists the stub and repo skill, the design's
  fallback is a stub description that defers to the repo's `gv-<step>`, plus a note naming the harness in
  `docs/guides/agent-access.md`.
