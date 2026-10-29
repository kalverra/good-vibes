# Design: Git hook snippets

## Context

`check` loads config, validates every active change, and checks the docs tree. The slow part is `docs stale`,
which asks git for the last change date of every source file. `docs index` also compares generated files. Those
checks matter before a push, not on every commit.

`init` never writes `.git/hooks`; this change keeps that rule. The repo's own `lefthook.yml` shows the manager
shape the snippets must fit.

## Approach

### Fast check

Add `check --fast`. `check.Options` gains `Fast bool`; `Docs` skips the stale scan and the `llms.txt`/nav
freshness warning when it is set. Front matter, type folders, sections, sources, related ids, and every change
rule still run. So a commit catches broken docs metadata, and the push still catches stale sources and an
out-of-date index.

`docs lint` is unchanged; it keeps its own `--all` for CI.

### Snippets

Add `internal/templates/files/hooks/{lefthook.yml,pre-commit.yaml,husky.sh}`. They are plain static templates,
so the existing render and golden tests cover them. `hooks.sh` holds the two husky files separated by their
destination headers.

`good-vibes hooks print [manager]` in `internal/cli/hooks.go`:

- with a manager, print that snippet;
- with none, print each manager under a `# <manager>` heading;
- with an unknown name, fail and list `lefthook, pre-commit, husky`.

The command only writes to stdout. It does not read the project, look for a hook manager, or modify files. That
keeps it usable before `init` and safe in a repo that uses several managers.

## Risks

- `check --fast` could hide a stale-source warning until push. That is the point, and the push hook still runs
  the full check.
- `pre-commit` stage selection changed across versions. The snippet sets `stages: [pre-push]` only on the full
  hook, which is supported by current versions.
- A user can paste two snippets into one manager's config. The headings and the manager argument make that
  visible; the command does not detect it.

## TODO

### Phase 1: Fast check

- [x] Add `check.Options.Fast`, skip stale and index checks, and test the difference
- [x] Add the `check --fast` flag and help text
- [x] Docs: update docs/reference/commands.md

### Phase 2: Hook snippets

- [x] Add the three snippet templates and their golden files
- [x] Add `hooks print`, its manager validation, and CLI tests
- [x] Docs: update docs/reference/commands.md and README.md

### Phase 3: Hooks guide

- [x] Add docs/guides/git-hooks.md with install and bypass notes
- [x] Regenerate docs/llms.txt
- [x] Docs: add the guide and link it from docs/guides/getting-started.md
