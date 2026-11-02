# Design: Lint Markdown with rumdl

## Context

Markdown is what this binary produces: proposals, designs, handoffs, close-outs, ADRs, doc templates, `AGENTS.md`, skill
files, and whole scaffolded projects. The only current gates are `typos` and the flow rules in `good-vibes check`;
neither looks at Markdown shape. A run with rumdl 0.3.1 and a 120-column config reports 361 findings in 55 of 65 files:
278 line-width (`MD013`), 42 missing blank line after front matter (`MD071`), 40 duplicate top-level headings (`MD025`),
and 1 fence without a language (`MD040`). The only rumdl config lives in one person's home directory, so a contributor
or CI lints with different rules or none.

Three constraints shape the work:

- Every doc and every change artifact repeats the title: `title:` in front matter and `# Title` in the body. `MD025`
  counts the front-matter title as a heading, so it must be told not to.
- rumdl writes a `.rumdl_cache/` directory next to the config. It must be ignored, here and in scaffolded projects.
- The embedded templates are themselves Markdown in the repo, and the templates test renders a golden tree. A template
  change needs its golden regenerated, or `go test ./internal/templates` fails.

The working tree currently carries the uncommitted close-out change (archive removal, new close skill). The corpus pass
runs on top of that work and touches Markdown only.

## Approach

One config, `rumdl.toml`, at the repo root, and an identical embedded copy that `init` writes into new projects:

```toml
[global]
line-length = 120

[MD013]
line-length = 120
reflow = true
reflow-mode = "normalize"

[MD025]
# Docs repeat the title in front matter and as the body H1.
front-matter-title = ""
```

Everything else keeps rumdl's defaults, including `MD071` (blank line after front matter) and `MD040` (fence language).
`reflow = true` rewrites paragraphs to fill 120 columns, which matches how the docs are hand-wrapped today and keeps
`rumdl fmt` as the one fixer.

Reflow splits a list item longer than 120 columns across lines, and `TODO` parsing reads one task per line. Design tasks
therefore stay on one line under 120 columns. The design skill says so, because the binary cannot tell a wrapped task
from prose.

**Generation.** `frontmatter.Join` gains a blank line between the closing delimiter and the body. That one seam covers
`RenderDecision`, and the templates (`proposal.md`, `docs/*.md`, `skills/*/SKILL.md`) get the same blank line by hand.
All generated artifacts then pass `MD071` without each writer knowing the rule.

**Enforcement.** Three places, one rule set:

- `mise.toml` pins `rumdl = "0.3.1"`, so local runs and CI use the same binary. Bumping the version is a deliberate
  commit.
- `lefthook.yml` runs `rumdl check --fix {staged_files}` on staged `*.md` and stages the fixes.
- `.github/workflows/lint.yml` runs `rumdl check .` on push to `main` and on pull requests.

**Scaffolding.** `init` writes `rumdl.toml` from the embedded copy and adds `.rumdl_cache/` to `.gitignore`. The printed
hook snippets for lefthook and pre-commit gain a rumdl command; the husky snippet gains a `rumdl check --fix` line. A
new test in `internal/templates` renders every template into a temp directory and runs `rumdl check` with the repo
config, so a template that stops passing fails the build. The test skips when `rumdl` is not on `PATH`; CI always has
it. A second assertion compares the embedded config with the root one so the two copies cannot drift.

Trade-offs: the reflow pass rewrites line breaks in prose, so it lands alone before behavior changes; `MD025` keeps the
duplicate title instead of changing the docs schema; the guard test can skip locally, which CI covers.

## Verification

Run rumdl linter checks across all docs and templates:

```sh
rumdl check
```

## Risks

- The corpus pass rewrites 55 files and hides `git blame` behind whitespace. Land it in Phase 1 alone, with no other
  edits in the commit.
- `rumdl check --fix` in a pre-commit hook can reflow prose someone wrapped by hand. The author sees the staged diff;
  document that `git commit --no-verify` still exists for emergencies.
- A new rumdl release can add rules. The pinned version and a failing CI job make that visible before `main` moves.
- Adding the blank line changes ADR bytes and every scaffolded doc. Both site starters (mkdocs, Starlight) read YAML
  front matter and render the rest, so the blank line is safe; `docs.Load` and `markdown.Title` already skip it.
- If the archive removal is ever reverted, those old artifacts will fail the new lint. The corpus pass covers the tree
  as it stands; restoring history means fixing it.

## TODO

### Phase 1: Add the config and repair the corpus

- [x] Add `rumdl.toml` with the agreed rules and `.rumdl_cache/` to `.gitignore`
- [x] Pin `rumdl = "0.3.1"` in `mise.toml`
- [x] Run `rumdl fmt .`, fix the bare fence in `README.md` by hand, and confirm `rumdl check .` exits 0
- [x] Docs: none (formatting only; the standard is documented in Phase 3)

### Phase 2: Leave a blank line after front matter

- [x] Make `frontmatter.Join` emit a blank line after the closing delimiter and update its tests
- [x] Add the blank line to the proposal, doc, and skill templates
- [x] Add the one-line task rule to the design skill and its embedded copy
- [x] Regenerate the template goldens with `go test ./internal/templates -update` and run `go test ./...`
- [x] Docs: update `docs/reference/doc-front-matter.md` with the blank line

### Phase 3: Run the linter on commit and in CI

- [x] Add the rumdl command to `lefthook.yml` and add `.github/workflows/lint.yml`
- [x] Add `docs/guides/markdown.md` and regenerate `docs/llms.txt`
- [x] Docs: update `docs/guides/git-hooks.md` to show the markdown step

### Phase 4: Make scaffolds and templates lint clean

- [x] Embed `files/rumdl.toml`, write it from `init`, and add `.rumdl_cache/` to the generated `.gitignore`
- [x] Add the rumdl command to the lefthook, pre-commit, and husky hook snippets
- [x] Add the templates lint test: render every template, lint the output, compare both configs
- [x] Regenerate goldens and run `go test ./...`
- [x] Docs: update `docs/guides/getting-started.md` and `docs/guides/markdown.md` for the generated config and hooks
