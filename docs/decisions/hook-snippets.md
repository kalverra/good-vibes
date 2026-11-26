---
id: adr-hook-snippets
title: Git hook snippets
type: decision
summary: Add `good-vibes hooks print [lefthook|pre-commit|husky]` that prints a ready-to-paste snippet for the selected manager.
area: release
closed: "2026-10-29"
---

# Git hook snippets

## Context

`good-vibes check` catches a broken proposal, a missing Docs task, or a docs front matter error before a branch is
reviewed. But the check only runs when someone remembers to run it. The failure then shows up in review or CI, after the
author has moved on.

Git hooks are the cheap place to catch this. Every hook manager has its own file format, and copying a snippet from the
docs gets the command and the staged-file handling wrong. The binary already knows which checks are fast enough for a
commit and which belong before a push.

There is no way to get a correct good-vibes hook configuration for the hook manager a project already uses. Writing one
by hand is easy to get subtly wrong, and a slow pre-commit hook teaches people to use `--no-verify`.

## Goals and non-goals

Provide copyable good-vibes hook snippets for lefthook, pre-commit, and husky. Non-goals: managing or installing hook
runner binaries.

## Decision

Add `good-vibes hooks print [lefthook|pre-commit|husky]` that prints a ready-to-paste snippet for the selected manager.
The fast check runs on commit; the full check runs before push. The command only prints: the binary never writes into
`.git/hooks` or edits a hook manager's config.
