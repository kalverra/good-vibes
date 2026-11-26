---
id: adr-docs-index-worktree
title: Name llms.txt after the main project
type: decision
summary: Derive the project name from the main git worktree, not from the current directory.
area: docs
closed: "2026-10-29"
---

# Name llms.txt after the main project

## Context

`good-vibes docs index` titles `docs/llms.txt` with the base name of the directory it runs in. That is fine at the
project root. Inside an orchestrated run, the project directory is a worktree at `.good-vibes/worktrees/<slug>`, so the
index title becomes the change slug. The dogfood run for the Herdr runner hit this: the worker regenerated `llms.txt`,
saw `# herdr-agent-list` instead of `# good-vibes`, and reverted the line by hand.

`good-vibes check` compares the index against the same base name, so inside a worktree it also reports the index as out
of date even when it matches the main tree's copy.

A run's worktree cannot regenerate the docs index without changing a line that should not change. The workaround is
manual editing or skipping the index task, and the warning in `check` is a false alarm.

## Goals and non-goals

Ensure generated llms.txt in worktrees uses the main project directory name. Non-goals: altering the index format or
schema.

## Decision

Derive the project name from the main git worktree, not from the current directory. Both `docs index` and the index
freshness check use the same source, so a worktree writes the same title as the main tree and `check` agrees.
