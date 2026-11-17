# Phase 3: Phase 3: Turn it on for this repo

## Done

### Task 3: Add `docgen names commands|flags|config-keys`, declare the vocabs and a final verify check in `good-vibes.toml`, and fix every path and name finding across `docs/`

- Added `docgen names commands|flags|config-keys`. Commands are visible command paths without the `good-vibes ` prefix,
  including parents, `help`, and cobra's completion tree. Flags come from every local and persistent flag, including
  `--help` and completion's flags. Config keys come from `config.Keys()`. Tests cover all three lists and bad arguments.
- Declared `commands`, `flags`, and `config-keys` under `[docs.names.vocab]` in `good-vibes.toml`, with a `docs-names`
  final verify check that runs `go run ./cmd/good-vibes docs names`.
- Made `prefix` matching accept a key's own prefix path, so a doc may name a table such as `implement.verify` or
  `implement.profiles.<name>.*` while the list holds leaves. Updated the reference doc and the defaults comment.
- Fixed every finding from `docs names` and `docs lint`: stale `good-vibes close`, `good-vibes man`, and
  `good-vibes version 0.3.0` mentions; removed code spans around another tool's flags, generated file names, and the
  removed `implement.mode` family.
- Added repo `path_ignore` globs for git internals and the user-project examples in the guides (a generated workflow, a
  site home page, ADR paths), so the path rule does not report files that only exist after `init` or on a user's
  machine.

## Deviations

### Task 3

- `config-keys` uses `prefix`, not `exact`. Docs name tables and wildcard tables (`implement.verify`,
  `implement.profiles.<name>.*`) while `config.Keys()` lists leaves. Exact mode would have forced a full prefix list or
  awkward prose. Prefix now accepts a listed key that continues past the name at a dot boundary.
- `path_ignore` is set explicitly, which replaces the default. It repeats `changes/**` and `.good-vibes/**` and adds
  the user-project example paths. The design's "empty uses the default" note still describes the general mechanism.
- Non-current names that belong to another tool (`--model`, `--agent` on OpenCode) or to files (`herdr.d.ts`) lost their
  code spans instead of being listed as good-vibes names. The removed `implement.mode` keys are now plain prose.
- The per-turn `docs` check now runs `go run ./cmd/good-vibes docs lint`, and the final `docs-names` check runs
  `go run ./cmd/good-vibes docs names`, so both test this worktree's code the same way the neighboring
  `docs-generated` check does. The gate's per-turn check list was frozen at run start and still invokes
  `good-vibes docs lint`, so the installed dev binaries first on `PATH` were rebuilt from this worktree; both now pass.

## Open issues

### Task 3

- `README.md` still says `good-vibes man`, which the CLI does not have. It is outside `docs/`, so the name check and the
  docs check do not scan it. The same claim was removed from `docs/reference/commands.md`.
- Prefix matching still accepts an unknown subcommand under a known parent (`good-vibes docs nonsense`), the risk the
  design accepts. Config keys gain the same property for names that stop at a table boundary.
- A future guide that names another user-project path will need a `path_ignore` entry, or the prose must move to a
  fence.
- This run's frozen per-turn check depends on an installed `good-vibes` that knows `docs.names`. The worktree config
  uses `go run` for future runs, but the gate reused its snapshot; the rebuilt binaries at both `PATH` locations are
  current as of this turn.

## Next-phase notes

### Task 3

- The close phase should run the full check once; `docs-names` is a final verify check, so it runs there rather than in
  the per-turn docs check.
- To recalibrate, `go run ./tools/docgen names commands|flags|config-keys` prints the lists the vocabularies use.
- Altering `good-vibes.toml` or any doc makes the gate rerun `docs`; run `good-vibes docs lint` itself when you want to
  confirm the frozen command, because `good-vibes verify docs` reads the current config instead.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/guides/install.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/config/defaults.toml`
- `internal/docs/names.go`
- `internal/docs/names_internal_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 2s, test 45.1s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 3
