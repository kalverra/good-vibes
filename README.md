# good-vibes

Run AI coding agents on rails: you decide **what** and **why**, agents build **how** in isolated worktrees, and a single
Go binary enforces tests, reviews, and living docs.

> Single Go binary · Zero runtime dependencies · Works with Claude Code, Codex, OpenCode, and Antigravity · Any language

![good-vibes orchestrated run TUI dashboard](docs/assets/implement-tui.png)

*An orchestrated run: a fast worker writes a vertical slice, deterministic verify gates run fixers/linters/tests,
stronger reviewers inspect the diff, and checkpoints save every step.*

## Why good-vibes

AI agents are fast at writing code and terrible at keeping a repo coherent over time. They drift from intent, skip tests
and docs, burn tokens in sprawling agent loops, and leave commits nobody understands a month later.

`good-vibes` splits the work by what each participant does best:

- **Humans own direction; agents run overnight.** Answer a few plain terminal questions (`propose`, `design`), then let
  orchestrated runs build each phase in an isolated git worktree while your main checkout stays clean.
- **Code enforces the contract, not prompts.** After every worker turn, the binary reverts forbidden edits (like
  self-ticked checkboxes or stray commits), runs your linters and tests, and writes resumable checkpoints.
- **High quality on a budget.** Use cheap, fast models to write code and stronger models across harnesses to review it,
  with fresh context per task and cached verification checks — instead of multi-agent swarms where
  [they](https://arxiv.org/abs/2611.33893) mostly [burn](https://www.vals.ai/blogs/multi-agent-vibe-code-bench)
  [tokens](https://arxiv.org/abs/2601.13295).
- **Docs stay true automatically.** Every change checks impacted docs via `covers` paths, folds the finished change into
  one permanent ADR in `docs/decisions/`, and links commits back to decisions (`good-vibes docs for <path>`).

## Try it in 2 minutes

### 1. Install

```sh
brew install kalverra/tap/good-vibes
```

See [install](docs/guides/install.md) for `go install`, `mise`, or a pinned project tool.

### 2. Run a change (no `init` required)

`good-vibes` works in any git repo with embedded defaults — no config files or `AGENTS.md` required to try it:

```sh
good-vibes propose rate-limit-api                          # answer the proposal questions in your terminal
good-vibes design rate-limit-api                           # set key decisions, then let your agent fill the plan
good-vibes implement rate-limit-api --style orchestrated   # run worker, verify gates, and reviewers in a worktree
```

Pass `--print` on `implement` to preview the exact prompt or run plan before spending tokens. Omit
`--style orchestrated` for a single interactive agent session.

### 3. Adopt it in a repo (optional)

When you want project checks, repo skills, and guarded high-level docs:

```sh
good-vibes init --harness claude    # safe on existing repos; never overwrites existing files
```

Then ask your agent to run **`gv-configure`** (new repo) or **`gv-adopt`** (existing repo with docs). Run
`good-vibes skills install` once if you want user-level skill stubs in every repo. See
[getting started](docs/guides/getting-started.md) for the full walkthrough.

## How it works

Every change moves through four steps: **Propose → Design → Implement → Document & Close**.

| Step | Who leads | What happens | Details |
| --- | --- | --- | --- |
| **1. Propose** | Person | Answer plain questions (context, goals, non-goals, direction) in `changes/<slug>/proposal.md`. Use `good-vibes consult` when a question feels open, and `good-vibes accept` for team sign-off. | [Change lifecycle](docs/concepts/change-lifecycle.md) |
| **2. Design** | Person + Agent | Set **Key decisions** in `changes/<slug>/design.md`; an agent fills in module seams, risks, and a rated `## TODO` contract (1–3 vertical tasks per phase, optional parallel lanes). | [Change files](docs/reference/change-files.md) |
| **3. Implement** | Binary + Agents | Execute tasks in an isolated worktree (or parallel lane worktrees) with fresh context per task, deterministic verify gates, configurable diff review, checkpoints, and `--resume`. | [Orchestrated runs](docs/concepts/orchestrated-runs.md) |
| **4. Document & Close** | Binary + Agent | Verify impacted docs in `docs/`, fold the change into a permanent ADR in `docs/decisions/` linked via git commit trailers, delete `changes/<slug>/`, and ship (merge, checkout, or PR). | [Living docs](docs/concepts/living-docs.md) |

**Also included:** `good-vibes models` (cross-harness model catalog with live pricing), `good-vibes analyze` (spot
recurring review issues and speed levers across past runs), `init --site hugo|mkdocs` (publish `docs/` to GitHub Pages),
and `good-vibes herdr setup` (optional [Herdr](docs/guides/herdr.md) desktop app panel).

## Docs

- **Guides:** [Getting started](docs/guides/getting-started.md) · [Install](docs/guides/install.md) ·
  [Agent access](docs/guides/agent-access.md) · [Write a proposal](docs/guides/write-a-proposal.md) ·
  [Git hooks & CI](docs/guides/git-hooks.md) · [Publish the docs site](docs/guides/docs-site.md) ·
  [Ticket fetchers](docs/guides/tickets.md) · [Run inside Herdr](docs/guides/herdr.md) ·
  [Analyze review history](docs/guides/analyze-reviews.md)
- **Concepts:** [Change lifecycle](docs/concepts/change-lifecycle.md) · [Living docs](docs/concepts/living-docs.md) ·
  [Orchestrated runs](docs/concepts/orchestrated-runs.md) · [Implement sessions](docs/concepts/implement-sessions.md) ·
  [Configuration](docs/concepts/configuration.md)
- **Reference:** [Commands](docs/reference/commands.md) · [Configuration](docs/reference/config.md) ·
  [Change files](docs/reference/change-files.md) · [Doc front matter](docs/reference/doc-front-matter.md) ·
  [Run state](docs/reference/run-state.md)
- **High-level maps:** [Architecture](ARCHITECTURE.md) · [Glossary](GLOSSARY.md)
