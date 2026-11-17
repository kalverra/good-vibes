# Task 1: Add the gv-configure skill

## Done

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

## Deviations

None.

## Open issues

- `good-vibes check configure-skill` still warns that `docs/llms.txt` and `docs/decisions/llms.txt` are out of date.
  That drift predates this task; regenerating the maps rewrites unrelated decision links, so they were left untouched.
- The starter pointer uses the repository URL for the config reference. If the default branch or repository moves, the
  URL needs the same update as the docs links.
- `gv-configure` now reaches every existing distribution surface through `templates.SkillNames()`. Existing repos get
  it from `init` or `skills install`, and the lifecycle instructions intentionally do not mention it.

## Next-phase notes

- This is the only task in the change. `go test ./...`, the focused template/CLI tests, `golangci-lint run ./...`,
  `good-vibes docs lint`, and `good-vibes verify lint` passed locally.
- If the close flow expects a clean `good-vibes check`, refresh the docs maps separately from this change's diff.
