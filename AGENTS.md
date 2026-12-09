# Agents

`good-vibes` structures AI-assisted software development to raise the quality of what ships. It is in PoC status: break
compatibility freely whenever that improves quality.

A break still ships on purpose. Mark the proposal `breaking` with the sentence a user needs, and give
`good-vibes update` the migration or put the manual steps in that sentence. A breaking change bumps the next scheduled
or dispatched release to `minor` automatically and never ships in a `patch`.

## Core Philosophy

- **Mechanism over policy.** Keep the core lean. Put workflow logic, views, and orchestration in inspectable, hackable
  extensions.
- **Every participant has its role.** Give each tool the work it does best:
  - **Code** is cheap. It runs every deterministic process. If it can be codified, codify it.
  - **LLMs** reason well but cost more. Use them where the situation is too ambiguous for code, and to help humans craft
    plans and systems.
  - **Humans** reason best and cost most. They decide WHAT to build.

## Integrations

- **Agent and harness agnostic.** Support any agent and harness combination (Claude Code, Codex, Opencode, Pi,
  Antigravity, and others).
- **herdr-app.** Integrate with herdr-core (`hc --skill`) and herdr-app (`~/.config/herdr-app/AGENTS.md`). Read both
  before changing integration code.
- **Terminal.** Keep a light TUI that works in a plain terminal, without herdr-app.

<!-- good-vibes:begin -->
<!-- Managed by good-vibes dev. Edits inside this block are overwritten. -->

## good-vibes

This repo uses `good-vibes` for change management. Every significant change moves through five steps.

Each has a skill in `.agents/skills/gv-<step>/`.

The `gv-analyze` skill sits outside the five steps and reads finished run history for recurring review findings.

### The Flow

1. **Propose** (`gv-propose`). A change starts in `changes/<slug>/proposal.md`. It explains *why* the change is worth
   making, sets goals and non-goals, and gives the high-level direction and why it beat the alternatives. File paths,
   schemas, and signatures belong in the design. When another change must finish first, record it in the `depends_on`
   front matter with `good-vibes propose <slug> --depends-on a,b` or by editing the list, not in prose. `check` reports
   bad entries, `status` shows the wait, and `implement` refuses to start until they are done.
2. **Accept.** A person runs `good-vibes accept <slug> --by <names> [--in <review-url>]`. Agents leave their own
   proposals for a person to accept.
3. **Design** (`gv-design`). `changes/<slug>/design.md` says *how* the change works. Its `## TODO` section lists the
   phases and tasks in order. Keep order between changes in `depends_on`, not in phases or prose.
4. **Implement** (`gv-implement`, `gv-docs`). Work through the TODO phases. Update `docs/` in the same change, then
   write the phase handoff in `changes/<slug>/handoffs/`.
5. **Close** (`gv-close`). Write `changes/<slug>/closeout.md`, or read and fix the file a run left there. Then
   `good-vibes done <slug>` folds it into an ADR in `docs/decisions/` and deletes the change folder.

### Rules

- Read the change folder before writing code. The design is the contract.
- Living docs are for people and planners. A planner reads the high-level docs, the docs map,
  `good-vibes docs for <path>`, and ADRs, then distills what a worker needs into the design. Workers work from the
  design.
- Only the implement flow and the binary tick checkboxes in `design.md`.
- Leave `design.md` alone while a `good-vibes implement` run is active. The worktree's copy is the truth.
- `docs/` describes the system as it is now. A change rewrites the docs it invalidates and leaves history to the ADR.
- `README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md` are high-level docs: read them before a change. A change that alters
  a module's responsibility, an invariant, or a cross-cutting concern amends `architecture`; one that redefines or
  removes a term amends `glossary`; one that alters the project's top-level overview, positioning, or quickstart amends
  `readme`. Add a glossary term only when a reader will meet the word in docs, command output, or config; a name that
  lives only in code belongs in a code comment. Keep `README.md` a Diátaxis front door (orient and link into `docs/`)
  structured as an inverted pyramid (what it is, why it matters, and a bare-bones quickstart first).
- Every doc has YAML front matter. Run `good-vibes docs lint` after writing, and `good-vibes docs index` after adding or
  renaming a doc.
- Use `good-vibes` commands for status and ADR files. Run `good-vibes --help` for the command list.
<!-- good-vibes:end -->
