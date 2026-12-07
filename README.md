# good-vibes

A structured change and documentation flow for repositories where AI agents write code:
**Propose → Design → Implement + Document**.

`good-vibes` is a single Go binary with no runtime dependencies. It runs the deterministic parts of the workflow —
scaffolding, TODO validation, worktrees, verification gates, checkpoints, and doc checks — while people write the
proposal and the design's Key decisions, and agents write the code and the rest of the prose. Humans decide *what* and
*why* to build, agents work out *how* it gets built.

## Core Philosophy

- **Humans decide and review *what* and *why*.** A person/team coordinates with agents to decide *what* to build and
  *why*, and writes the proposal and the design's Key decisions.
- **Agents reason through *how*.** Agents fill in the design's mechanics around those decisions, implement vertical
  slices of code and tests, review diffs, and update the docs their changes invalidate.
- **Code enforces the contract.** The binary parses the design's `## TODO`, orchestrates agent implementation, manages
  git worktrees, runs linters and tests, blocks agents from ticking their own checkboxes or committing, and verifies
  that documentation matches the codebase. It also handles best practices for context engineering to ensure high quality
  with low costs.

And it does all this on a budget. Orchestrators that have agents spawn armies of other agents look impressive, but
mostly [they](https://arxiv.org/abs/2611.33893) [burn](https://www.vals.ai/blogs/multi-agent-vibe-code-bench)
[tokens](https://arxiv.org/abs/2601.13295). `good-vibes` focuses on quality while keeping costs low.

## Quickstart

### 1. Install

```sh
brew install kalverra/tap/good-vibes
# or: go install github.com/kalverra/good-vibes/cmd/good-vibes@latest
```

Optionally install user-level skill stubs once so your agents can use `good-vibes` in any repo (even without `init`):

```sh
good-vibes skills install
```

See [install](docs/guides/install.md) (`go get -tool`, `mise`, `gv` alias) and
[agent access](docs/guides/agent-access.md).

### 2. Set up a repo

```sh
good-vibes init --harness claude
```

(`--harness claude` adds `.claude/skills/` symlinks; omit it if you only use Codex, OpenCode, or Antigravity.)

- **New repo:** Scaffolds `good-vibes.toml`, `rumdl.toml`, `REVIEW.md`, `ARCHITECTURE.md`, `GLOSSARY.md`, `AGENTS.md`,
  `.agents/skills/gv-*/`, `changes/`, and `docs/`. Ask your agent to run **`gv-configure`** once your toolchain is in
  place.
- **Existing repo:** Safe to run in place — existing files are never overwritten (without `--force`), and `AGENTS.md`
  keeps your content outside the managed block. Ask your agent to run **`gv-adopt`**: it fills the high-level docs, then
  runs `good-vibes docs adopt --dry-run` to show the front matter it will add before adopting the docs you already have.
- **After upgrading the binary:** Run `good-vibes update` to refresh the managed `AGENTS.md` block and repo skills
  without touching your config or docs.

### 3. Run a change

```sh
good-vibes propose rate-limit-api                  # answer the proposal's questions (or your agent can)
good-vibes accept rate-limit-api --by adam,sam     # record human sign-off
good-vibes design rate-limit-api                   # scaffold, then run again to validate design.md
good-vibes implement rate-limit-api --style orchestrated
```

An orchestrated run executes every phase in a worktree, runs your verify and final gates, auto-closes the change into
`docs/decisions/rate-limit-api.md`, and opens the landing screen. For a single interactive session, omit
`--style orchestrated`, then close manually with `good-vibes check` and `good-vibes done rate-limit-api`.

See [getting started](docs/guides/getting-started.md) for the full walkthrough.

## How It Works

```mermaid
flowchart LR
    subgraph P["1. Propose"]
        P1["Person: Answer the proposal's questions<br/>(context, goals, direction)"]
        P2["Person: Accept proposal<br/>(good-vibes accept)"]
        P1 --> P2
    end

    subgraph D["2. Design"]
        D1["Person: Set Key decisions<br/>(approach, touches, done when)"]
        D2["Agent: Fill in the design<br/>(mechanics, risks, ## TODO phases)"]
        D3["Binary: Validate TODO grammar,<br/>ratings, and lenses"]
        D1 --> D2
        D2 --> D3
    end

    subgraph I["3. Implement (isolated worktree)"]
        I1["Binary: Run pre-checks and dispatch<br/>next task (or parallel lanes)"]
        I2["Worker Agent: Implement vertical slice<br/>(code, tests, named docs) + task note"]
        I3["Binary: Turn guard and verify gate<br/>(fixers, linters, tests)"]
        I4["Reviewer Agent: Review diff packet<br/>(per task, phase, or final gate)"]
        I5["Binary: Tick box, checkpoint,<br/>phase handoff, and final gate"]
        I1 --> I2
        I2 --> I3
        I3 -->|checks fail| I2
        I3 -->|checks pass| I4
        I4 -->|changes requested| I2
        I4 -->|approved| I5
        I5 -->|next task or phase| I1
    end

    subgraph DOC["4. Document and Close"]
        DOC1["Docs Pass + Worker: Judge doc impact<br/>and update stale docs in docs/"]
        DOC2["Binary: Lint docs, refresh llms.txt,<br/>fold into ADR, and delete changes/slug/"]
        DOC3["Binary / Human: Ship branch<br/>(merge, checkout, or PR)"]
        DOC1 --> DOC2
        DOC2 --> DOC3
    end

    P2 --> D1
    D3 --> I1
    I5 --> DOC1
```

### Propose

Active work starts in `changes/<slug>/proposal.md`. A person writes it: `good-vibes propose <slug>` asks the questions
one at a time, and the `gv-propose` skill critiques a draft or writes one on request.

- **One question at a time.** Context, why now, goals, non-goals, and the chosen direction, each with a short example.
  Every answer lands in the file before the next question shows, so a quit loses nothing you finished and rerunning the
  command resumes the open ones. `good-vibes consult` brings a strong model in on one question that still feels open.
- **Separates intent from mechanics.** States the problem context, goals and non-goals, and the chosen direction (with
  Mermaid before/after diagrams and why it beats alternatives). File paths, schemas, and signatures stay out.
- **Declares relationships in front matter.** `depends_on` blocks implementation until prerequisite changes close,
  `amends` unlocks guarded high-level docs, `area` routes the future ADR, `tickets` links external tracker issues, and
  `replaces` marks superseded ADRs.
- **Human sign-off.** A person records agreement with `good-vibes accept <slug> --by <names>`. Agents leave their own
  proposals for a person to accept.

See [Change lifecycle](docs/concepts/change-lifecycle.md).

### Design

Once a proposal is accepted, `good-vibes design <slug>` asks a person for the change's **Key decisions**: the approach
and what it rules out, the parts of the system it touches and what must not change, and how we will know it works beyond
the tests. An agent then fills in the rest of `changes/<slug>/design.md` (the `gv-design` skill) for the person to
review. When Key decisions is empty, the agent writes it too and says so.

- **Key decisions come first.** The section opens the design and is the contract a planner works from. A person answers
  it on a terminal, and prose written by hand counts as an answer.
- **Maps the mechanics.** Covers module seams, data flow, verification scenarios, and risks. Repo-configured **lenses**
  can require extra sections (like security or migrations) that `good-vibes check` enforces.
- **Ends with a strict `## TODO` contract.** Phases run in order, each containing 1–3 vertical tasks that ship working
  behavior with its tests. Adjacent independent phases can share a `Parallel: <name>` group to run at the same time.
- **Rates complexity and risk.** Each phase is rated `low`, `medium`, or `high` on complexity (sets worker tier and
  round budget) and risk (sets reviewers, review cadence, and final gate). Running `good-vibes design <slug>` again
  validates the grammar and moves the change to `designed`, but refuses when the proposal or design still has an
  unfilled section.

See [Change files](docs/reference/change-files.md).

### Implement

`good-vibes implement <slug>` runs the design either as a single interactive session or as an **orchestrated run**
(`--style orchestrated`) built for hands-off execution — humans spend their day proposing and designing, and agents
spend the night implementing.

![good-vibes implement TUI dashboard](docs/assets/implement-tui.png)

- **Pick workers and reviewers.** Choose agents across harnesses to do the work and the reviews. Use your cheap, fast
  agents to do the work, and the slower, more expensive agents to review it.
- **Isolated worktrees and parallel lanes.** Runs execute in `.good-vibes/worktrees/<slug>`, leaving your main checkout
  clean. Parallel phase groups run in separate lane worktrees (`implement.teams`) and land back in design order with
  automatic conflict integration.
- **Fresh context per task.** Every task starts a fresh worker session with only what it needs: the design, forward
  notes from prior handoffs, earlier tasks in the phase, and the working set. Fix rounds continue that live session so
  context isn't re-read, then reset on the next task.
- **Deterministic gates and turn guards.** After every worker turn, the binary undoes forbidden edits (like self-ticked
  boxes or stray commits) and runs your verify gate — fixing checks first, then parallel reading checks scoped to
  changed files, reusing cached passes when inputs haven't moved.
- **Configurable review cadence.** Reviewers read a structured diff packet and verify summary (never re-running tests)
  and write a strict verdict (`approve` or `changes`). Review runs once at the final gate by default (`change`), or
  after every `phase` or `task`.
- **Checkpoints, resume, and shipping.** The binary ticks each approved box and writes a checkpoint. Stopped runs resume
  from the exact step (`--resume`). Once the final gate syncs with the base branch and approves, your ship recipe
  merges, checks out, pushes, or opens a PR.

See [Orchestrated runs](docs/concepts/orchestrated-runs.md) and
[Implement sessions](docs/concepts/implement-sessions.md).

### Document

`docs/` describes the system **as it is today**, not a changelog of how it got there.

- **Written for people and planners.** People read the README, guides, and runbooks; planners read the concepts,
  reference docs, high-level docs, and ADRs to write proposals and designs. Workers work from the design.
- **Strict [Diátaxis](https://diataxis.fr) separation.** Documentation is split into `concepts/`, `guides/`,
  `runbooks/`, `reference/`, and `decisions/`, and `good-vibes docs lint` enforces each type's shape and line/span
  budgets.
- **High-level maps first.** `ARCHITECTURE.md` maps the system in four diagram-led sections, and `GLOSSARY.md` defines
  domain terms and `_Avoid:_` words so code and docs share one vocabulary. Both (and `README.md`) are guarded and fail
  `good-vibes check` unless an accepted proposal lists them in `amends`.
- **Coverage, impact, and drift checks.** Every doc carries YAML front matter (`id`, `title`, `type`, one-sentence
  `summary`, and optional `covers` paths). In the final gate, the **docs pass** receives the **impact list** of
  untouched docs whose `covers` paths changed and writes a verdict (`still true` or `stale`) for each; stale docs
  trigger a fix round. Generated regions, backticked paths, and code fences are verified automatically.
- **Permanent ADRs in `docs/decisions/`.** When a change finishes, auto-close (or `good-vibes done <slug>`) folds
  `proposal.md`, `closeout.md` (an Overview diagram of what shipped, consequences, and alternatives), and the final doc
  verdicts into one permanent Architecture Decision Record filed under its declared `area`, refreshes the ADR map
  (`docs/decisions/llms.txt`), and **deletes `changes/<slug>/`**.
- **Code linked to ADRs via git commits.** Every run commit — and every `good-vibes pr` body so squash merges keep it —
  writes provenance trailers (`Change`, `ADR`, `Phase`, `Task`, `Ticket`) tying the code directly back to its decision
  record. Each ADR also records the directories it `touched`, so `good-vibes docs for <path>` resolves both the living
  docs covering a file and the ADRs behind it via `covers`, `touched`, and git history.

See [Living docs](docs/concepts/living-docs.md).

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
