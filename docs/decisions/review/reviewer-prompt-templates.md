---
id: adr-reviewer-prompt-templates
title: Make reviewer prompts templated and add review context
type: decision
summary: Move the two reviewer prompts out of Go strings and into embedded `text/template` files, following the pattern in `internal/templates`.
area: review
closed: "2026-11-03"
---

# Make reviewer prompts templated and add review context

## Context

Reviewer prompts are hardcoded Go string builders in `internal/orchestrate/prompt.go`: `renderReviewer` for task reviews
and `renderHandoffReview` for phase handoffs. A person cannot change their wording without editing and rebuilding
good-vibes.

That blocks a simple need. Many people keep one set of coding standards for every project, for example a
`CODING_STANDARDS.md` in a shared skills repo. They want every reviewer to apply it, not just the reviewers in one
project. Today the only options are harness-level instruction files (`CLAUDE.md`, `AGENTS.md`, skills), which each
harness loads differently, may be invisible inside a sandbox, and may be skipped when the model does not choose to use
them.

## Goals and non-goals

Let a person add their own review standards once, at the user level, and have every task and handoff review carry them.
Let a project or user replace the reviewer prompt text without recompiling. Keep the verdict contract enforced by the
binary.

Non-goals: templating the worker or handoff prompts, changing the verdict file format or the review loop, and
per-harness prompt dialects.

## Decision

Move the two reviewer prompts out of Go strings and into embedded `text/template` files, following the pattern in
`internal/templates`. The template receives the fields the builders receive today, plus a rendered `Context` block for
the person's own review standards.

Add two config keys:

- `implement.review_context` names files whose contents every reviewer prompt includes, such as a universal
  `CODING_STANDARDS.md`. Set it in `~/.config/good-vibes/config.toml` to apply it to every project.
- `implement.prompts.reviewer` and `implement.prompts.handoff_reviewer` name replacement templates. Empty uses the
  embedded default.

Reading context files happens once before reviewers start, so a missing or unreadable file stops the run with a clear
error instead of quietly reviewing without the standards. Context is passed to the template as data, never parsed as
template text, so a standards file cannot change the prompt structure.

This beats the alternatives. Pointing harness instruction files at the standards is unreliable across harnesses and
sandboxes. Injecting only a path asks reviewers to go read a file they may not be able to reach. A full prompt override
without context support would force every person to copy the standards into every project.

## Consequences

Reviewer instructions are now data. A person can add a universal standards file once in the user config and every task
and handoff review carries it, across harnesses and inside harness sandboxes. The prompt text is replaceable per project
or per user, so changing review emphasis no longer needs a binary rebuild.

The binary still owns the verdict contract. Reviews still write the same front matter and `blocker:` / `nit:` findings,
and only the binary ticks tasks, checkpoints, and decides what is next. A template that drops the verdict instructions
does not weaken that: the missing verdict becomes a blocker and the task goes back.

The costs are prompt size and new failure modes. Every review pays for the context tokens. A missing context file stops
the run before any agent starts, and because loading happens in setup it stops even a mode with no reviewers.

## Alternatives considered

- **Append the context block in Go after rendering.** Simpler to guarantee, but the block's position and wording could
  not be templated, and `prompts.reviewer` would no longer be the whole prompt.
- **Pass only the standards path and tell reviewers to read it.** A reviewer sandbox may not reach the user's home
  directory, and a model may skip the read.
- **Rely on harness instruction files such as `CLAUDE.md` and `AGENTS.md`.** Each harness loads them differently, they
  may be invisible in a sandbox, and a model may not use a skill it was told about.
- **Auto-discover `.good-vibes/prompts/`.** Convenient per project, but the universal case needs the user config layer,
  and an explicit key shows its origin in `config show`.
- **Template the worker and handoff prompts too.** Useful later, but it does not serve the reviewer-standards problem
  and would enlarge this change.

## Implementation notes

- Reviewer prompts live in `internal/orchestrate/prompts/` and render through `text/template`. The data is the existing
  prompt fields plus `Context`, so a standards file cannot alter the prompt structure.
- Context is read once in `runner.setup` from the project root. `~/` expands to the home directory, YAML front matter is
  dropped, and multiple files join in order. The read happens from the main checkout, not the run worktree.
- An override must mention `.Context` when `review_context` is set. The check is a substring match on the template
  source, so `.Context` inside a template comment would pass without rendering anything.
- A project-level `review_context` replaces the user-level list, matching every other config list. Repeat the universal
  file in the project list when both are needed.
- Editing context or templates and then resuming re-reads them. Reviews after the resume use the new text; earlier ones
  keep their archived transcripts.
- `config show` and `config show --origin` cover the new keys. `implement --print` still shows only the run plan, not
  reviewer prompts.

## Follow-ups

- Template the worker and handoff prompts with the same mechanism if custom worker instructions become a need.
- Replace the `.Context` substring check with a parse-tree walk or a sentinel render, so a comment cannot satisfy it.
- Load review prompts only when the mode has reviewers, or defer validation to the first reviewer turn, so a broken
  global context file does not stop a reviewer-free run.
- Consider making `implement --print` show the rendered reviewer prompt for a would-be task, so a person can inspect a
  custom template without starting a run.
