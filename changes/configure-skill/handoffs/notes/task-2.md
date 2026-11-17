# Task 2: Refresh the configuration docs and generated indexes

## Done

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

- The design scoped task 2 to docs, but the generated commands reference and the manual prose would have disagreed if
  `guide` kept saying "one step". Updated the `guide` command help and regenerated `docs/reference/commands.md` so the
  table and prose name skills, including `configure`.

## Open issues

- None. The docs map drift noted in task 1 is resolved; `good-vibes check` passes.
- `.agents/skills/` in this repo still holds the five lifecycle skills only. `gv-configure` reaches fresh `init` and
  `skills install` runs through `templates.SkillNames()`, which is the distribution path the design chose.

## Next-phase notes

- This is the last task in the change. The docs indexes are generated and current, and the full check set passes.
