---
id: git-hooks
title: Git hooks
type: guide
summary: Print a lefthook, pre-commit, or husky snippet that checks changes on commit and push.
tags: [hooks, git, checks, lefthook, pre-commit, husky]
related: [commands, getting-started]
sources: ["internal/cli/hooks.go", "internal/templates/files/hooks/**"]
last_verified: 2026-10-28
---
# Git hooks

`good-vibes check` catches a broken proposal, a missing `Docs:` task, and bad doc front matter. A git hook
runs it without anyone remembering. `good-vibes hooks print` writes the snippet for the manager you already
use; it never writes into `.git/hooks` or edits a manager's config.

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

   A manager that already has a `pre-commit` section needs the commands merged into it, not a second
   section. Commit the config the same way you commit the rest of the project.

3. Make sure `good-vibes` is on `PATH` for the shell that runs the hook. A hook that cannot find the binary
   fails the commit; that is intentional, because a silent skip would hide the check.

## What runs when

- **pre-commit** runs `good-vibes check --fast`. That checks proposals, designs, the TODO grammar, the
  `Docs:` rule, and doc lint. It skips the git-based stale scan and the `llms.txt` freshness warning.
- **pre-push** runs the full `good-vibes check`, including stale sources, the generated index, and nav.

The split keeps a commit quick and still catches drift before the branch leaves the machine.

## Bypass and CI

Git hooks are local. `git commit --no-verify` skips them, and a teammate who never installed them has no
check at all. Keep the full check in CI as well; the hook is a fast reminder, not the gate.

`check` exits `1` on errors and `0` with warnings, so a warning never blocks a commit.
