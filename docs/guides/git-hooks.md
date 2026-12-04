---
id: git-hooks
title: Git hooks
type: guide
summary: Print a lefthook, pre-commit, or husky snippet that checks changes on commit and push, and run the full check in GitHub Actions.
tags: [hooks, git, checks, lefthook, pre-commit, husky, ci, github-actions]
related: [commands, getting-started, change-lifecycle]
covers:
  - internal/check
  - internal/templates/hooks.go
  - internal/templates/files/hooks
---

# Git hooks

`good-vibes check` catches a broken proposal, a malformed TODO, and bad doc front matter. A git hook runs it without
anyone remembering. `good-vibes hooks print` writes the snippet for the manager you already use; it never writes into
`.git/hooks` or edits a manager's config.

## Steps

1. Print the snippet for your manager:

   ```sh
   good-vibes hooks print lefthook
   good-vibes hooks print pre-commit
   good-vibes hooks print husky
   ```

   Run it with no manager to see all three. The output is comments and config in the manager's own format.

2. Paste it into the manager's file:

   | Manager | File |
   |---|---|
   | lefthook | `lefthook.yml` |
   | pre-commit | `.pre-commit-config.yaml` |
   | husky | `.husky/pre-commit` and `.husky/pre-push` |

   A manager that already has a `pre-commit` section needs the commands merged into it, not a second section. Commit the
   config the same way you commit the rest of the project.

3. Make sure `good-vibes` is on `PATH` for the shell that runs the hook. A hook that cannot find the binary fails the
   commit; that is intentional, because a silent skip would hide the check.

## What runs when

- **pre-commit** runs `good-vibes fix --fast --stage` and then `good-vibes check --fast`. The fix step reflows the
  staged Markdown, repairs summaries, dates, and ADR folders, and stages what it wrote, so the check reads the fixed
  tree. It scopes itself to the staged set and skips generated regions, whose commands may compile code. The check
  checks proposals, designs, the TODO grammar, the `Docs:` rule, and doc lint, including the fast `fence-marker` lint.
  It skips the `llms.txt` freshness warning, the generated doc regions, and the `fences-<lang>` checks.
- **pre-push** runs the full `good-vibes check`, including the generated index and nav, the generated doc regions, and
  the `fences-<lang>` checks. It also lints each change's `proposal.md` and `design.md` with rumdl when the tool and a
  `rumdl.toml` are present.

The split keeps a commit quick and still catches drift before the branch leaves the machine.

Both checks also warn when a repo skill or the `AGENTS.md` block came from another release. The `managed-<state>`
warning runs under `--fast` too, so a pre-commit hook prints one line per drift state. Run `good-vibes update` to
refresh older, missing, or edited copies, and upgrade good-vibes when the repo copies are newer.

The pre-commit fix step runs `rumdl check --fix` on the staged Markdown files and stages the rewrite, so the standard in
[the Markdown guide](markdown.md) holds before a commit lands. A path with an unstaged edit is left out and printed as
`left unstaged`, so a partial `git add -p` never enters the commit.

## Bypass and CI

Git hooks are local. `git commit --no-verify` skips them, and a teammate who never installed them has no check at all.
Keep the full check in CI as well; the hook is a fast reminder, not the gate.

`check` exits `1` on errors and `0` with warnings, so a warning never blocks a commit.

## Run the check in GitHub Actions

This job runs the same full check as the pre-push hook, so the generated index is covered. Add it to a workflow such as
`.github/workflows/check.yml`:

```yaml
name: check
on:
  pull_request:
  push:
    branches: [main]

jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod
      - run: go install github.com/kalverra/good-vibes/cmd/good-vibes@latest
      - run: go test ./...
      - run: good-vibes check
```

- Do not pass `--fast`. CI is the gate, so it runs everything.
- `@latest` can change under you. Pin the version the repo already uses, for example `good-vibes/cmd/good-vibes@v1.2.3`,
  or install with Go's `tool` directive or mise as described in the [install guide](install.md).

## Lint Markdown in CI

Add rumdl to the same workflow so Markdown is checked even when the hook is missing:

```yaml
      - uses: jdx/mise-action@v5
        with:
          install_args: rumdl
      - run: rumdl check .
```

`good-vibes init` writes the `rumdl.toml` the job reads. See [the Markdown guide](markdown.md) for the rules.
