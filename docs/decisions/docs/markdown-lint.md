---
id: adr-markdown-lint
title: Lint Markdown with rumdl
type: decision
summary: Adopt rumdl as the Markdown linter with one shared config, a pinned tool, and a fixed corpus.
area: docs
closed: "2026-11-01"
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

## Consequences

Markdown now has one standard everywhere: 120-column lines with reflowed paragraphs, a blank line after front matter,
one visible H1, and a language on every fence. A contributor, CI, and a project that `init` scaffolds all lint with the
same `rumdl.toml`.

Easier: fixing Markdown is one command (`rumdl fmt .`), a broken link or fence fails before commit, and a template
cannot rot without failing a test.

Harder: `rumdl fmt` rewrites prose line breaks, so a commit that touches Markdown carries a wider diff than the edit.
The root config and the embedded copy are two files, and editing one without the other fails the template test. Design
tasks now have to stay on one line, because reflow splits longer list items and the TODO parser reads one task per line.

## Alternatives considered

- **Relax the rules to match the current corpus.** Rejected: it would have kept 278 over-wrapped paragraphs and 82
  front-matter and heading findings as the accepted norm, and the standard would not have matched the docs' existing
  120-column shape.
- **Turn off `MD013` instead of reflowing.** Rejected: hand-wrapped prose drifts, and the repo already wrapped at 120.
  Reflow keeps the corpus uniform and makes `fmt` the fixer.
- **Run rumdl from `good-vibes check`.** Rejected: it would make the binary depend on a tool many users do not have, and
  the hook plus CI already gate the repo. **Superseded:** `check` now lints a change's `proposal.md` and `design.md`
  when rumdl is on `PATH` and the project has a `rumdl.toml`; a missing tool or config skips the lint, and `--fast`
  leaves it to the hook. See [Markdown](../../guides/markdown.md) for the current rule and exceptions.
- **Drop the body H1 or the front-matter `title`.** Rejected: both are part of the docs schema and what the generated
  sites and `docs get` expect. Telling `MD025` to ignore the front-matter title fixes the conflict with no schema
  change.

## Implementation notes

- `frontmatter.Split` drops the single separator line after the closing delimiter, and `Join` writes it back. Without
  that symmetry, load-then-save added a second blank line.
- The corpus pass was large and touched Markdown that already had uncommitted work. No Go code was reformatted.
- The template lint test skips when `rumdl` is not on `PATH`, so `go test ./...` still works on a machine without it. CI
  installs the pinned version, so the guard runs on every pull request.
- rumdl is pinned to `0.3.1` while every other tool uses `latest`. A linter whose rules can change deserves a deliberate
  bump.
- lefthook's default matcher treats `*.md` as any depth, so root files and nested docs both match the hook.
- `init` writes `rumdl.toml` and ignores `.rumdl_cache/`, but it does not install rumdl. The hook fails on a machine
  without it, which is the same contract as a missing `good-vibes` binary.

## Follow-ups

- Make `good-vibes check` warn when a TODO task has a continuation line, so a reflowed task cannot be shortened
  silently.
- Scaffold a tool install path for new projects, such as a `mise.toml` with rumdl, so the hook works after `init`
  without a separate install step.
- If `changes/archive/` is ever restored, lint its artifacts then. The corpus pass covered the tree as it stood.
