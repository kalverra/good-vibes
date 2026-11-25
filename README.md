# good-vibes

A structured change and documentation flow for repositories where AI agents write code:
**Propose → Accept → Design → Implement + Document → Done (ADR)**.

`good-vibes` is one Go binary with no runtime dependencies. It runs the deterministic parts of the workflow —
scaffolding, TODO validation, worktrees, verification gates, checkpoints, and doc checks — while agents write the prose
and code, and humans decide what to build.

## Core Philosophy

Every participant does the work it is best at.

- **Humans decide *what* and *why*.** A person writes or accepts a proposal before an agent plans or writes code.
- **Agents reason through *how*.** Agents draft designs, implement vertical slices of code and tests, review diffs, and
  update the docs their changes invalidate.
- **Code enforces the contract.** The binary parses the design's `## TODO`, orchestrates agent implementation, manages
  git worktrees, runs linters and tests, blocks agents from ticking their own checkboxes or committing, and verifies
  that documentation matches the codebase.

## How It Works

### Proposals and Designs

Active work lives in `changes/<slug>/`. It separates intent from mechanics:

1. **`proposal.md` explains *why*.** It states the problem context, goals and non-goals, and the chosen direction
   (leading with Mermaid before/after diagrams and why it beats alternatives). File paths, schemas, and signatures stay
   out.
2. **`design.md` explains *how*.** It maps module seams, data flow, verification scenarios, and risks, and ends with a
   strict `## TODO` grammar of sequential (or parallel) phases. Each phase contains 1–3 vertical tasks that ship working
   behavior with its tests.
3. **Working papers are temporary.** At the end of each phase, a handoff note (`handoffs/phase-<n>.md`) records what
   landed, deviations, and notes for the next phase. When the change finishes, `good-vibes done <slug>` folds the
   proposal, the close-out lessons (`closeout.md`), and the doc verdicts into one permanent Architecture Decision Record
   (`docs/decisions/<slug>.md`), then **deletes `changes/<slug>/`**.

### Docs

`docs/` describes the system **as it is today**, not a changelog of how it got there:

- **Strict [Diátaxis](https://diataxis.fr) separation, enforced by the binary.** Documentation is split by reader need
  so explanations, task steps, operations, and reference tables never blur together — and `good-vibes docs lint`
  enforces each type's shape.
- **High-level maps first.** `ARCHITECTURE.md` maps the system in four diagram-led sections (Overview, Code map,
  Invariants, Cross-cutting concerns). `GLOSSARY.md` defines domain terms and `_Avoid:_` words so code and docs share
  one vocabulary. Both are guarded: edits fail `good-vibes check` unless an accepted proposal declares them in `amends`.
- **Updated in the same commit.** Every doc carries strict YAML front matter (`id`, `title`, `type`, one-sentence
  `summary`, and optional `covers` paths). `good-vibes docs index` builds `docs/llms.txt`, which agents read first so
  they can rewrite any doc their change invalidates.

### Implementation

Once a design is written, you can use `good-vibes implement` for an orchestrated implementation flow. This is setup to
use best principles of context management and hands-off agent development. So humans can spend their days proposing and
designing, and agents spend the night implementing.

1. **Choose the worker and reviewer agents**: Pick an agent to do the work, pick another to review the work.
2. **Choose the gates**: If a worker wants to declare a task done, it needs to pass through automated checks that you
   define, like linting and tests.

## Why good-vibes?

`good-vibes` was mainly inspired after working with Spec-Driven-Development (SDD) tools like
[OpenSpec](https://openspec.dev). I found them helpful for planning and design, but very heavy handed. Specs end up
being so close to code they practically duplicate it, and docs are nowhere to be found.

| Area | OpenSpec & prompt-only spec flows | good-vibes |
|---|---|---|
| **Change artifacts** | Writes `ADDED / MODIFIED / REMOVED` delta specs per change and archives old change folders forever. | `changes/<slug>/` is temporary scaffolding. `good-vibes done` folds the proposal and close-out into one ADR in `docs/decisions/` that has a compact history what we did and why. |
| **Documentation** | Maintains a parallel spec tree that mirrors what the code does and drifts silently. | Keeps concise Diátaxis living docs plus diagram-first `ARCHITECTURE.md` and `GLOSSARY.md` that explain what code *cannot*. |
| **Doc verification** | Relies on the agent remembering to update specs. | Enforces doc truth in code with linters and standards |
| **Execution loop** | Hands a `tasks.md` checklist to one chat session and trusts the agent to follow instructions. | Supports single interactive sessions *or* binary-orchestrated multi-agent runs in isolated git worktrees where only the binary ticks checkboxes, runs verify gates, dispatches reviewer agents, and writes checkpoints. |
| **Repo footprint** | Requires initializing and committing framework files into the repository. | `init` is optional. Run `good-vibes skills install` once to use the full flow in any repo via `good-vibes guide`, or run `good-vibes init` to share config and checks with your team. |

## Key features

- **Orchestrated multi-agent runs (`--style orchestrated`).** Runs a worker and one or more reviewers through the design
  in `.good-vibes/worktrees/<slug>`. Any agent edit to checkboxes or git history is reset by the binary. Review cadence
  is configurable per phase (`change` reviews once at the final gate by default; `phase` reviews after each phase;
  `task` reviews after every task).
- **Rating-based model & review routing & live model catalog.** Rate a proposal or each design phase on two axes —
  `complexity` (`low`, `medium`, `high`) for agent failure modes and `risk` (`low`, `medium`, `high`) for blast radius
  and verification coverage. `implement.complexity` selects the worker and round budget, while `implement.risk` selects
  reviewers, review cadence, and final-gate overrides. The interactive start screen discovers installed harnesses
  (`claude`, `opencode`, `agy`, or custom `generic`) and displays per-provider token prices from `models.dev` plus
  optional Artificial Analysis intelligence and speed scores.
- **Parallel phase groups.** Mark independent adjacent phases with `Parallel: <group>` and set `implement.teams = 2` (or
  `--teams <n>`). Each phase runs in its own lane worktree at the same time, lands in design order via 3-way merge, and
  automatically runs an integration fix round if the combined tree conflicts or fails verify.
- **Fast per-turn verify + thorough final gate.** `[implement.verify]` runs after every worker turn: fixing checks
  (`fix = true`, such as formatters or autofix linters) run first in order, then reading checks run in parallel,
  filtered by `paths` globs. Passing check results are content-addressed and reused when covered files have not moved.
  `[implement.final.verify]` runs slow suites (like `go test -race` or full doc checks) once before the final whole-diff
  review.
- **Doc-impact verdicts at the final gate.** Final reviewers receive the list of docs whose `covers:` paths were touched
  by the diff without the doc being edited. Every listed doc requires an explicit `still true: <why>` or `stale: <fix>`
  verdict; a stale verdict triggers a fix round, and the final verdicts are recorded in the ADR.
- **Review history analysis.** `good-vibes analyze` reads finished run folders into one digest: recurring findings
  clustered across runs, where verify and task time went, speed levers with their evidence, and the guards the repo
  already has. The `gv-analyze` skill turns the digest into a report of guards and lens suggestions at
  `.good-vibes/analysis/`, so a repeated review catch can become a rule that prevents the next one.
- **Live TUI dashboard & guided landing.** Watch active lanes, verify check timings, token cache hit rates, and spend by
  model and role in a master-detail terminal UI (or attach to a live agent session with `a`). When a run finishes, an
  interactive landing screen replays checkpoints into commits (`--per task|phase|squash`), signs them on request, checks
  for dirty files, and merges or checks out the branch.
- **Native Herdr integration.** Inside the Herdr desktop app, `good-vibes` reports live progress, installs a dedicated
  side panel, and runs the worker and reviewers as interactive agents in a steady grid of panes beside the dashboard.

## Quickstart

### 1. Install

```sh
brew install kalverra/tap/good-vibes
# or: go install github.com/kalverra/good-vibes/cmd/good-vibes@latest
```

See [the install guide](docs/guides/install.md) for `go get -tool`, `mise`, the `gv` alias, and checksums.

### 2. Set up

Use `good-vibes` anywhere without adding files to a repo by installing user-level skill stubs once:

```sh
good-vibes skills install
```

Or initialize a repository to share `good-vibes.toml`, `ARCHITECTURE.md`, `GLOSSARY.md`, `AGENTS.md`, and
`.agents/skills/gv-*/` with your team:

```sh
good-vibes init --harness claude
```

Then ask your agent to run the **`gv-configure`** skill (or run `good-vibes guide configure`) to set up your project's
verify and final-gate checks. After a few runs, ask for the **`gv-analyze`** skill to read the review history and
suggest guards. See [getting started](docs/guides/getting-started.md) and
[agent access](docs/guides/agent-access.md).

### 3. Run a change

```sh
good-vibes propose rate-limit-api                  # scaffold changes/rate-limit-api/proposal.md
good-vibes accept rate-limit-api --by adam,sam     # record acceptance
good-vibes design rate-limit-api                   # scaffold (and on second run validate) design.md
good-vibes implement rate-limit-api                # interactive session, or add --style orchestrated
good-vibes check                                   # validate changes, high-level guards, and docs
good-vibes done rate-limit-api                     # fold into docs/decisions/rate-limit-api.md & delete change

good-vibes --help # Help menu
```

## Docs

- **Guides:** [Getting started](docs/guides/getting-started.md) · [Install](docs/guides/install.md) ·
  [Agent access](docs/guides/agent-access.md) · [Git hooks & CI](docs/guides/git-hooks.md) ·
  [Publish the docs site](docs/guides/docs-site.md) · [Ticket fetchers](docs/guides/tickets.md) ·
  [Run inside Herdr](docs/guides/herdr.md) · [Analyze review history](docs/guides/analyze-reviews.md)
- **Concepts:** [Change lifecycle](docs/concepts/change-lifecycle.md) · [Living docs](docs/concepts/living-docs.md) ·
  [Orchestrated runs](docs/concepts/orchestrated-runs.md) · [Implement sessions](docs/concepts/implement-sessions.md)
- **Reference:** [Commands](docs/reference/commands.md) · [Configuration](docs/reference/config.md) ·
  [Change files](docs/reference/change-files.md) · [Doc front matter](docs/reference/doc-front-matter.md)
- **High-level maps:** [Architecture](ARCHITECTURE.md) · [Glossary](GLOSSARY.md)
