# Phase 3: Hook and CI

## Done

- `lefthook.yml` runs `rumdl check --fix` on staged Markdown files and stages the fixes. `lefthook validate` passes.
- `.github/workflows/lint.yml` runs `rumdl check .` on pushes to `main` and on pull requests. It installs only rumdl
  through `jdx/mise-action@v5` (`install_args: rumdl`) so the job does not wait for Go and the other tools.
- `docs/guides/markdown.md` is the new guide: the rules, how to run rumdl, and where it runs. `docs/llms.txt` has it.
- `docs/guides/git-hooks.md` says the lefthook snippet includes rumdl and shows replacing the CI check with a rumdl
  step.
- actionlint accepts the workflow. `rumdl check .`, `good-vibes docs lint`, `good-vibes check`, and `go test ./...`
  pass.

## Deviations

- The design named `README.md` in the Phase 3 docs task. The README has no contributor section and nothing in it became
  false, so the task now names only the git hooks guide. The design was updated before the task ran.
- rumdl's `MD057` caught a broken relative link in the new guide (`doc-front-matter.md` from `guides/`). Fixed to
  `../reference/doc-front-matter.md`. Link checking comes for free with the rule set.

## Open issues

- The hook uses lefthook's default `gobwas` matcher. Its `*.md` pattern covers paths at any depth, so `README.md` and
  `docs/**` both match.
- The guide already says `init` writes `rumdl.toml` and the hook snippets include rumdl. That becomes true in Phase 4,
  which follows immediately. Until then the statement is ahead of the code.

## Files touched

- `lefthook.yml`, `.github/workflows/lint.yml`
- `docs/guides/markdown.md`, `docs/guides/git-hooks.md`, `docs/llms.txt`
- `changes/markdown-lint/design.md`

## Next-phase notes

- Phase 4 copies `rumdl.toml` into `internal/templates/files/`. The copy has no template actions, so it renders
  unchanged.
- The guard test should pass `--config` with the repo config and lint a temp directory of rendered files. Copy the
  config too if the test instead lints a scaffolded project.
- Add `.rumdl_cache/` to the generated `.gitignore` through `initWriter`'s gitignore entries.
