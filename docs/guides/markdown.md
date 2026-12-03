---
id: markdown
title: Markdown
type: guide
summary: The repo's Markdown standard, how to run rumdl, and where linting runs.
tags: [markdown, lint, rumdl, tooling]
related: [git-hooks, doc-front-matter]
covers:
  - internal/markdown
  - internal/templates/files/rumdl.toml
---

# Markdown

Markdown is the product of this project: proposals, designs, handoffs, ADRs, docs, `AGENTS.md`, and skill files. One
linter, [rumdl](https://github.com/rvben/rumdl), checks the repo and the templates that write those files.

## Rules

`rumdl.toml` holds only the rules that differ from rumdl's defaults:

- Lines run to 120 columns, and paragraphs are reflowed to fill them.
- A Mermaid diagram or a fenced code block may run past 120 columns. The content cannot wrap without changing it, so
  MD013 does not measure fenced or indented code lines.
- A long inline code span is not counted as line-length overflow. A list item or a formatted paragraph may run past 120
  columns, and `rumdl fmt` moves an unbreakable span onto its own line.
- Front matter is followed by one blank line before the title.
- The title appears twice: `title:` in front matter and `# Title` in the body. The duplicate-heading rule ignores the
  front-matter title.
- A fenced code block names its language.
- A design task may wrap. The linter reflows long lines, and the TODO parser reads indented continuation lines as part
  of the task.
- A phase's `Complexity:` and `Risk:` lines need a blank line between them. Without it, reflow joins the two lines into
  one paragraph and the TODO parser no longer sees two ratings.
- `changes/**/handoffs/**` is excluded, because a handoff note's headings quote design tasks and cannot wrap.

## Run the linter

```sh
mise install    # installs the pinned rumdl
rumdl check .   # report
rumdl fmt .     # fix what it can
```

`check` exits `1` on findings, so a broken commit stops. `fmt` rewrites prose line breaks, so review the diff before
staging.

`.markdownlintignore` keeps the scan off two kinds of file that are not prose:

- The fixture projects under `internal/*/testdata` carry their own `rumdl.toml`, and their run artifacts are inputs to
  tests, not docs. Some review transcripts have no H1 and some lines run long on purpose.
- The Go templates under `internal/templates/files` and `internal/orchestrate/prompts` are rewritten by rendering, not
  by a formatter. The scaffold test lints the rendered output, and reflowing a template moves its actions and breaks the
  goldens.

## Where it runs

- `good-vibes check` lints a change's `proposal.md` and `design.md` with rumdl when rumdl is on `PATH` and the project
  has a `rumdl.toml`. A project without either skips the lint, so the binary does not require rumdl.
- `good-vibes fix` reflows the changed Markdown files and every change document with `rumdl check --fix`, under the same
  optional-tool gate. A project without rumdl or its config gets a note, not a failure.
- `check --fast` leaves the lint to `good-vibes fix` in the pre-commit hook, which runs rumdl on the staged Markdown
  files.
- The pre-commit hook runs `good-vibes fix --fast --stage`, which reflows the staged Markdown with `rumdl check --fix`
  and stages the rewrite.
- The implement verify gate runs `rumdl check --fix .` as its Markdown fixer, so a worker turn leaves the tree clean.
- The `lint` workflow runs `rumdl check .` on every push to `main` and on every pull request.
- `good-vibes init` writes the same `rumdl.toml` into a new project, and the hook snippets it prints run
  `good-vibes fix`, which runs rumdl.
- The templates test renders every template and lints the output, so a scaffolded project starts clean.

## Related

- [Git hooks](git-hooks.md) prints the hook snippets.
- [Doc front matter](../reference/doc-front-matter.md) describes the fields and the blank line.
