# Phase 1: Phase 1: Add focused configuration guidance

## Done

### Task 1: Add the `gv-configure` skill with repository inspection, focused TOML, gate selection, check ownership, and validation guidance; replace the Go-specific starter example with its pointer and update discovery, golden, init, guide, linking, migration, and user-stub tests.

- Added `internal/templates/files/skills/configure/SKILL.md` with repository inspection, config-layer preservation,
  minimal project overrides, per-turn versus final-gate selection, check naming, `quick`/`paths`/`fix` ownership, and
  validation through `config show` and `verify`. Added its golden copy.
- Replaced the starter config's Go tool examples with a short pointer to `gv-configure`, `good-vibes guide configure`,
  and the configuration reference. Kept the active starter settings and refreshed the config golden.
- Updated discovery, golden, init/linking, guide, migration, and user-stub tests for six skills, plus focused assertions
  for the configure procedure and the starter pointer.
- Updated the config reference, getting-started guide, agent-access guide, commands reference, and README so readers
  reach the skill and the reference instead of copied examples.
- Adjusted CLI help text to say every embedded skill rather than every step, since `gv-configure` is not a lifecycle
  step.

### Task 2: Docs: update `docs/reference/config.md`, `docs/guides/getting-started.md`, and any agent-access wording that lists distributed skills, refresh generated indexes, and run the full checks.

- Finished the configuration guidance: `docs/reference/config.md` now says the final gate takes the same kind of checks
  and points slow or broad commands there, and `docs/guides/getting-started.md` names `good-vibes guide configure`.
- Reworded `docs/guides/agent-access.md` around skills instead of steps: stubs cover the five lifecycle steps plus
  `gv-configure`, the naming example says "the skill is `gv-propose`", and the repo-override section uses `gv-<skill>`.
- Updated the `guide` command reference prose and CLI help (`guide [skill]`) so `configure` appears in the valid names
  and the generated commands table no longer says "one step"; regenerated that table with `docs generate`.
- Regenerated `docs/llms.txt` and `docs/decisions/llms.txt`; the map now matches the current docs and nested decision
  map, so `good-vibes check` is clean.
- Passed `golangci-lint run ./... --fix`, `go test ./...`, the Herdr mod check, `docs lint`, `docs generate --check`,
  `docs names`, `docs fences`, and `good-vibes check configure-skill`.

## Deviations

### Task 2

- The design scoped task 2 to docs, but the generated commands reference and the manual prose would have disagreed if
  `guide` kept saying "one step". Updated the `guide` command help and regenerated `docs/reference/commands.md` so the
  table and prose name skills, including `configure`.

## Open issues

### Task 1

- `good-vibes check configure-skill` still warns that `docs/llms.txt` and `docs/decisions/llms.txt` are out of date.
  That drift predates this task; regenerating the maps rewrites unrelated decision links, so they were left untouched.
- The starter pointer uses the repository URL for the config reference. If the default branch or repository moves, the
  URL needs the same update as the docs links.
- `gv-configure` now reaches every existing distribution surface through `templates.SkillNames()`. Existing repos get
  it from `init` or `skills install`, and the lifecycle instructions intentionally do not mention it.

### Task 2

- None. The docs map drift noted in task 1 is resolved; `good-vibes check` passes.
- `.agents/skills/` in this repo still holds the five lifecycle skills only. `gv-configure` reaches fresh `init` and
  `skills install` runs through `templates.SkillNames()`, which is the distribution path the design chose.

## Next-phase notes

### Task 1

- This is the only task in the change. `go test ./...`, the focused template/CLI tests, `golangci-lint run ./...`,
  `good-vibes docs lint`, and `good-vibes verify lint` passed locally.
- If the close flow expects a clean `good-vibes check`, refresh the docs maps separately from this change's diff.

### Task 2

- This is the last task in the change. The docs indexes are generated and current, and the full check set passes.

## Files touched

- `README.md`
- `docs/decisions/llms.txt`
- `docs/guides/agent-access.md`
- `docs/guides/getting-started.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/cli_test.go`
- `internal/cli/guide.go`
- `internal/cli/guide_test.go`
- `internal/cli/migrate_test.go`
- `internal/cli/skills.go`
- `internal/cli/skills_test.go`
- `internal/templates/files/config.toml`
- `internal/templates/files/skills/configure/SKILL.md`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/config.toml`
- `internal/templates/testdata/golden/skills/configure/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 3s, test 46.8s, docs 1.1s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
