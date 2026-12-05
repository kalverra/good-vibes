# Task 3

## Done

- `GateChecksProblem` now takes `adopted`. An un-adopted repo gets a remedy that leads with `good-vibes.local.toml`; an adopted repo keeps the old `gv-configure` remedy. `StartChoice` carries the flag, and the built-in `project checks` check derives it from `Options.ProjectDir`.
- Added `config.HasProjectFile` and `Loaded.ChecksFrom`, which reports the distinct origins of the non-empty verify and final lists.
- `implement --print` writes `checks from <layer>: <files>` after the final plan, or `checks none`, using the default choice's effective final config so a risk overlay reports its source file. The start screen shows the same line beside the gate warning.
- Updated the `--print` reference text, the `project checks` row in the orchestrated-runs concept, and the refusal paragraph in the getting-started guide.
- Tests cover both remedies, the source line for local-only, project-only, and both files, and the screen header line. A new CLI test runs `--print` in a repo with no `good-vibes.toml`, checks the local-file remedy, then adds a local check and checks the source line.

## Deviations

- A resumed `--print` does not emit the `checks from` line. A resume runs the checks saved at start, while the loaded config describes the current tree, so the line could contradict `final verify`. The design's source line is emitted for a new run.
- `Loaded.ChecksFrom` falls back to scanning `implement.risk.*.final.verify.checks` origins when the effective final list has checks but no `implement.final.verify.checks` origin, because the default start choice can apply a risk overlay after load.
- The getting-started guide was over its code-span budget after naming the local file, so the `created`/`updated`/`unchanged` status words there are now plain text.

## Open issues

- The start screen shows one source line for the default choice. Selecting a different profile choice leaves that line from the initial config. `--print` with `--profile` names the profile correctly.
- The design's sentence about a choice's final-gate origin being its profile holds for a loaded `--profile`, but a rating overlay reports the file the overlay came from.

## Next-phase notes

- Task 4 still has to make the configure skill choose `good-vibes.local.toml` when `good-vibes.toml` is absent, and refresh the managed skill copy.
- `config.HasProjectFile` is available for the skill's later checks and any CLI path that needs the adoption fact.

## Commit

feat(orchestrate): show where gate checks come from

New runs now print the config files that supplied their gate checks and point
an un-adopted repo at its private local file, so a person can add checks
without adopting the repo.
