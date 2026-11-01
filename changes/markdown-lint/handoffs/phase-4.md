# Phase 4: Scaffolds and templates

## Done

- `internal/templates/files/rumdl.toml` holds the embedded copy of the root config. `init` writes it to new projects and
  the output lists `created  rumdl.toml`.
- The generated `.gitignore` has three headed blocks: good-vibes runtime state, the rumdl cache, and site build output.
  Repeated `init` runs still report `unchanged`.
- The lefthook, pre-commit, and husky snippets all run rumdl. lefthook lints and stages fixes; pre-commit uses
  `types: [markdown]`; husky lints the whole tree because it gets no file list.
- `internal/templates/lint_test.go` renders every Markdown template with realistic data, runs
  `rumdl check --config <repo>/rumdl.toml` on the output, and compares the embedded config with the root one. The lint
  test skips when rumdl is not on `PATH`.
- A fresh `good-vibes init --site mkdocs` project passes `rumdl check .` with 6 files.
- `docs/guides/getting-started.md` lists `rumdl.toml`, and `docs/guides/markdown.md` covers generated projects and the
  template test.

## Deviations

- `.gitignore` generation used one block for all entries. With the rumdl cache and site output, that block mixed
  unrelated tools. `ensureGitignore` now takes a list of headed sections, which also put site output under its own
  header.
- The first build of the `.gitignore` had no blank line between sections. That was fixed before the handoff.

## Open issues

- The root `rumdl.toml` and the embedded copy are two files that a test keeps equal. Editing either means editing both,
  or the test fails with a diff.
- `init` writes `rumdl.toml` but does not install rumdl. A user without mise gets a failing hook until they install it.
  The Markdown guide says to run `mise install`.

## Files touched

- `rumdl.toml`, `internal/templates/files/rumdl.toml`, `internal/templates/templates.go`
- `internal/cli/init.go`, `internal/cli/cli_test.go`
- `internal/templates/files/hooks/{lefthook.yml,pre-commit.yaml,husky.sh}`
- `internal/templates/lint_test.go`, `internal/templates/testdata/golden/rumdl.toml`
- `docs/guides/getting-started.md`, `docs/guides/markdown.md`, `docs/llms.txt`
- `changes/markdown-lint/design.md`

## Next-phase notes

- All four phases are done. Close the change with the close skill after a person reviews the work.
- The corpus diff is large. Review it by path group: config and tooling, templates, then docs.
