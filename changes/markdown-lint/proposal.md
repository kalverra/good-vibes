---
slug: markdown-lint
status: designed
created: "2026-10-29"
---

# Lint Markdown with rumdl

## Context

Markdown is the product of this repo. The binary writes proposals, designs, handoffs, close-outs, ADRs, docs,
`AGENTS.md`, and skill files, and it scaffolds a whole project for someone else. Today nothing checks that text beyond
spelling and the flow rules in `good-vibes check`. A run against [rumdl](https://github.com/rvben/rumdl) on the current
tree reports 361 issues in 55 of 64 files: 278 line-width, 42 blank-line-after-front-matter, 40 duplicate top-level
headings, and 1 code fence without a language.

The rule set that produced those numbers lives in one person's home directory. Another machine, a contributor, and CI
all lint with different settings or none at all. The templates we ship carry the same drift, so every artifact and every
scaffolded project starts out failing a lint nobody runs.

The repo has no checked-in definition of good Markdown, no tool pin, and no gate. Generated Markdown inherits the drift,
and we cannot tell a clean template from a broken one.

## Goals and non-goals

Adopt a consistent Markdown linter (`rumdl`) with checked-in configuration for repo docs, templates, and CI. Non-goals:
building a custom Markdown parser or lint engine.

## Decision

Adopt rumdl as the Markdown linter. Commit one configuration that the repo, its templates, and scaffolded projects
share; pin the tool; run it before commit and in CI; and repair the existing corpus to pass it once. Generated projects
get the same config and hook, and a test fails when an embedded template or its rendered output breaks the rules.
