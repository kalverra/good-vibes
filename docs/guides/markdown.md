---
id: markdown
title: Markdown
type: guide
summary: The repo's Markdown standard, how to run rumdl, and where linting runs.
tags: [markdown, lint, rumdl, tooling]
related: [git-hooks, doc-front-matter]
sources: ["rumdl.toml", "internal/templates/files/rumdl.toml", "internal/change/todo.go", "lefthook.yml", ".github/workflows/lint.yml"]
last_verified: 2026-11-01
---

# Markdown

Markdown is the product of this project: proposals, designs, handoffs, ADRs, docs, `AGENTS.md`, and skill files. One
linter, [rumdl](https://github.com/rvben/rumdl), checks the repo and the templates that write those files.

## Rules

`rumdl.toml` holds only the rules that differ from rumdl's defaults:

- Lines run to 120 columns, and paragraphs are reflowed to fill them.
- Front matter is followed by one blank line before the title.
- The title appears twice: `title:` in front matter and `# Title` in the body. The duplicate-heading rule ignores the
  front-matter title.
- A fenced code block names its language.
- A design task may wrap. The linter reflows long lines, and the TODO parser reads indented continuation lines as part
  of the task.

## Run the linter

```sh
mise install    # installs the pinned rumdl
rumdl check .   # report
rumdl fmt .     # fix what it can
```

`check` exits `1` on findings, so a broken commit stops. `fmt` rewrites prose line breaks, so review the diff before
staging.

## Where it runs

- The pre-commit hook runs `rumdl check --fix` on staged Markdown files and stages the fixes.
- The `lint` workflow runs `rumdl check .` on every push to `main` and on every pull request.
- `good-vibes init` writes the same `rumdl.toml` into a new project, and the hook snippets it prints include the rumdl
  command.
- The templates test renders every template and lints the output, so a scaffolded project starts clean.

## Related

- [Git hooks](git-hooks.md) prints the hook snippets.
- [Doc front matter](../reference/doc-front-matter.md) describes the fields and the blank line.
