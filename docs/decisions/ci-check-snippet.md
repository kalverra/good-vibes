---
id: adr-ci-check-snippet
title: Show the CI check in the hooks guide
type: decision
summary: Add a short GitHub Actions example to the git hooks guide.
area: release
closed: "2026-10-29"
---

# Show the CI check in the hooks guide

## Context

The git hooks guide tells readers to keep the full check in CI as well as in a local hook, but it does not show the
workflow. Hooks are local and easy to skip; the CI run is the gate. A reader has to invent the workflow, and small
mistakes — no Go setup, the wrong check, or running lint on only changed files — make the gate weaker than it looks.

The guide explains why CI matters and then stops. There is no copyable workflow that runs `good-vibes check` with the
right setup.

## Goals and non-goals

Document a copyable GitHub Actions workflow running `good-vibes check`. Non-goals: auto-generating CI configuration via
CLI.

## Decision

Add a short GitHub Actions example to the git hooks guide. It sets up Go, installs the pinned good-vibes version, and
runs the full `check`, so the same rules apply on every push without relying on a local hook.
