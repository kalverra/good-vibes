# good-vibes

A structured change and documentation flow for repositories where AI agents write code:
**Propose → Design → Implement + Document → ADR**.

`good-vibes` is one Go binary with no runtime dependencies. It runs the deterministic parts of the workflow —
scaffolding, TODO validation, worktrees, verification gates, checkpoints, and doc checks — while agents write the prose
and code, and humans decide what to build.

## Core Philosophy

Every participant does the work it is best at.

- **Humans decide *what* and *why*.** A person/team coordinates with agents to decide *what* to build and *why*.
- **Agents reason through *how*.** Agents draft designs, implement vertical slices of code and tests, review diffs, and
  update the docs their changes invalidate.
- **Code enforces the contract.** The binary parses the design's `## TODO`, orchestrates agent implementation, manages
  git worktrees, runs linters and tests, blocks agents from ticking their own checkboxes or committing, and verifies
  that documentation matches the codebase.

And it does all this on a budget. Orchestrators that have agents spawn armies of other agents look impressive, but
mostly [they](https://arxiv.org/abs/2611.33893) [burn](https://www.vals.ai/blogs/multi-agent-vibe-code-bench)
[tokens](https://arxiv.org/abs/2601.13295). `good-vibes` focuses on quality and efficiency.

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

### Implementation

Once a design is written, you can use `good-vibes implement` for an orchestrated implementation flow. This is setup to
use best principles of context management and hands-off agent development. So humans can spend their days proposing and
designing, and agents spend the night implementing.

1. **Choose the worker and reviewer agents**: Pick an agent to do the work, pick another to review the work.
2. **Choose the gates**: If a worker wants to declare a task done, it needs to pass through automated checks that you
   define, like linting and tests.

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
