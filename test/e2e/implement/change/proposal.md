---
slug: e2e-smoke
status: designed
created: 2026-11-02
---

# E2E smoke change

## Context

The `implement` command needs a change it can run end to end without touching real product code. Running `implement`
against a real change edits real code, so a test session is hard to repeat and easy to leave half done.

## Goals and non-goals

Provide a small, throwaway change that exercises phase selection, the prompt, task ticking, the handoff, and
`good-vibes check`. Non-goal: test product code.

## Decision

Keep a two-phase fixture under `testdata/e2e/implement`. `reset.sh` installs it as `changes/e2e-smoke`, and a session
only creates and removes files under `tmp/e2e`. Reset removes everything the session wrote.
