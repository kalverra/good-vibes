# Design: Add guarded architecture and glossary docs

## Context

Docs live under `docs.root`, scanned by `docs.Tree.Scan` in `internal/docs/tree.go`. Every doc there must have a
configured `type` whose `dir` matches its folder; `lintDoc` in `internal/docs/lint.go` enforces that. `llms.txt` is
built by `Scan.LLMSTxt` in `internal/docs/index.go`, grouped by type. Headings are parsed by the line-based
`internal/markdown` package.

Proposal front matter is `change.Meta` in `internal/change/proposal.go`, decoded with `KnownFields(true)`, so a new key
needs a struct field. `Status.NeedsAcceptance` is true for accepted, designed, implementing, and done.

`check.All` runs change checks and `check.Docs`. The CLI fills `Options.Changed` from `gitx.Repo.ChangedFiles`, which is
the working tree's `git status`, so a pre-commit hook sees exactly the files about to land.

The final gate lives in `internal/orchestrate/final.go`. `finalReviewStep` collects reviewer issues and, when there are
any, moves the gate to `GateStageFix`, where `finalWorkerTurn` gets them as feedback. With no final reviewers it
approves directly.

`init` (`internal/cli/init.go`) writes files from `internal/templates/files` and never overwrites without `--force`.

```mermaid
flowchart LR
  subgraph docs pkg
    T[Tree.Scan] --> L[Scan.Lint]
    T --> I[Scan.LLMSTxt]
  end
  subgraph check pkg
    CA[check.All] --> CC[check.Change]
    CA --> CD[check.Docs]
  end
  CD --> T
  F[orchestrate finalReviewStep] --> FW[finalWorkerTurn]
```

## Approach

### Config

High-level docs are a named table, so a project can drop one, rename a path, or add its own:

```toml
[docs.high_level.architecture]
# Project-relative path. Empty turns this doc off.
path = "ARCHITECTURE.md"
template = "architecture.md"
required_sections = ["Overview", "Code map", "Invariants", "Cross-cutting concerns"]
# Sections that must contain at least one Mermaid diagram.
diagram_sections = ["Overview", "Code map", "Invariants", "Cross-cutting concerns"]
# Most non-blank prose lines a section may hold outside code fences. 0 means no cap.
max_prose_lines = 10
# file: any edit needs an accepted change that amends it.
# entries: adding an entry is free; changing or removing one needs it.
# off: no guard.
guard = "file"

[docs.high_level.glossary]
path = "GLOSSARY.md"
template = "glossary.md"
required_sections = []
diagram_sections = []
max_prose_lines = 0
guard = "entries"
```

Both sit at the repo root by default, where readers and agents look first, and outside `docs.root` so the type and
folder rule does not apply. `Config.Validate` rejects absolute or escaping paths, unknown guards, and two names sharing
a path.

### The docs

Each keeps YAML front matter like every doc, with `id`, `title`, `summary`, and `type` equal to its config name.
`Tree.Scan` loads each configured file that exists as one extra doc. Lint treats those types as built in: it checks the
required sections, diagram sections, and prose cap from `docs.high_level.<name>`, and skips the folder rule. A missing
file is not a finding; `init` creates it, and a project may delete it and clear the path.

`LLMSTxt` writes a `## High-level` group first, before the type groups, in config order.

**Architecture: show, don't tell.** The doc is a set of diagrams with captions, not an essay. Each section opens with a
diagram, and prose only adds what a diagram cannot carry: the reason behind a boundary, or a link down to a concept doc.

| Section | Diagram | What it shows |
|---|---|---|
| Overview | `flowchart LR` | The system's main flow end to end, as a person and an agent move through it |
| Code map | `flowchart` per layer | Packages as nodes labeled with what each owns; arrows for who calls whom; a dashed edge or note for what a package must never do |
| Invariants | `stateDiagram-v2` or `flowchart` | Lifecycles and ownership: which states exist, which actor may write which file, with each "never" or "always" as an edge label or note |
| Cross-cutting concerns | one small diagram each | Config layering, harness adapters, git and worktree safety, and the like |

Diagrams follow the repo's existing rule: high-level, one idea each, small enough to stay true. Node labels name
modules, not files or functions, so renames inside a package do not break the doc.

Lint enforces the shape with two cheap, deterministic rules. A section in `diagram_sections` must hold at least one
fenced `mermaid` block. A section may hold at most `max_prose_lines` non-blank lines outside code fences, so prose
cannot quietly take over. Lint does not parse Mermaid syntax; the docs site and editors already render it, and a broken
diagram is obvious to the reader who opens it.

The template gives each section a starter diagram and a one-line caption prompt.

**Glossary format.** One `##` heading per term. The body is the definition, then an optional avoid line:

```markdown
## Run

One orchestrated execution of a change's TODO in its own worktree, from start to the final gate.

_Avoid:_ job, session
```

Lint for `guard = "entries"` docs checks that terms are unique (case-insensitive) and that each has a definition. The
template explains the format and that agents add terms as they coin them.

### Entries

A small parser, shared by lint and the guard:

```go
// Entry is one term in an entries-guarded doc.
type Entry struct {
    Term string // heading text
    Body string // normalized: trimmed, internal whitespace collapsed
}

func Entries(body string) []Entry

// AmendedEntries returns terms whose body changed or that were removed,
// comparing before and after. Added terms are not returned.
func AmendedEntries(before, after []Entry) []string
```

Renaming a term shows up as a removal plus an addition, so it needs a declaration. Whitespace-only edits do not.

### The declaration and the guard

Add `Amends []string \`yaml:"amends,omitempty"\`` to `change.Meta` and `--amends architecture,glossary` to `good-vibes
propose`. `check.Change` reports an `amends` entry that names no configured high-level doc.

One function decides whether an edit is allowed, so `check` and the final gate cannot disagree:

```go
// Violation describes an edit to a high-level doc that no accepted change declared.
type Violation struct {
    Doc   string   // config name
    Path  string
    Terms []string // for entries guards; empty for file guards
}

// Guard compares a high-level doc before and after and reports a violation
// unless an allowed change amends it.
func Guard(name string, cfg config.HighLevelDoc, before, after []byte, allowed bool) (Violation, bool)
```

```mermaid
flowchart TD
  E{doc changed?} -->|no| OK[no finding]
  E -->|yes| G{guard}
  G -->|off| OK
  G -->|file| A{allowed?}
  G -->|entries| D{any term changed<br/>or removed?}
  D -->|no, only additions| OK
  D -->|yes| A
  A -->|yes| OK
  A -->|no| ERR[violation]
```

"Allowed" means a change that lists the doc in `amends`, passes `NeedsAcceptance()`, and has no `AcceptanceProblems()`,
regardless of `flow.require_accept`: this guard exists to require a person.

**In `check`.** A `high-level` rule runs for each configured doc in `Options.Changed`. It reads `before` from `HEAD` (a
new `gitx.Repo.ShowHead(path)`; a file new at `HEAD` has empty `before`) and `after` from the working tree. Allowed
means any active change in the store amends the doc. The rule runs in fast mode too, because the pre-commit hook is
where a session-style edit is caught.

**In the final gate.** Scoped to the run's own change:

```mermaid
sequenceDiagram
  participant R as finalReviewStep
  participant W as worktree
  participant P as run's proposal
  R->>W: DiffNamesSince(base)
  loop each configured high-level doc in the diff
    R->>W: show base:path, read path
    R->>P: amends doc? accepted?
    R->>R: Guard(...)
    opt violation
      R->>R: prepend issue "[Docs] revert edits to GLOSSARY.md terms Run, Lane; this change does not amend glossary"
    end
  end
  R->>R: reviewer issues (if any reviewers)
  alt any issues
    R->>R: GateStageFix → finalWorkerTurn
  else
    R->>R: approve
  end
```

`gitx.Worktree.ChangedSince(base)` already stages and returns the changed names, like `DiffSince`, and
`gitx.Repo.ShowAt(base, path)` reads the base copy, returning nil for a path that is new at base. `ShowAt` is the
general form of the `ShowHead` that `check` uses.

The guard issues join the reviewer issues before the "no reviewers" shortcut, so a verify-only run still enforces them.
They use the existing fix loop and round budget, so a worker that cannot revert stops the run the usual way.

### Skills and init

- `propose` skill: read the high-level docs first. Add `architecture` to `amends` only when the change alters a module's
  responsibility, an invariant, or a cross-cutting concern. Add `glossary` only when it redefines or removes a term. Say
  why in the Decision.
- `design` skill: read them first; a design for a change that amends one lists the edits in a task. Use glossary terms
  exactly.
- `implement` and `docs` skills: when the work coins a domain term, add it to the glossary. Never reword an existing
  term without an amending change.
- `init` writes each template whose configured path is missing. The managed `AGENTS.md` block names both files and the
  rules.

### This repo

Write `ARCHITECTURE.md` for good-vibes as diagrams: the propose-to-done flow; a code map of `internal/*` packages by
layer (CLI and TUI, flow and checks, orchestration and harnesses, storage and git) with what each owns and must not do;
the change lifecycle and file-ownership invariants from `AGENTS.md`; and cross-cutting diagrams for config layers,
harness adapters, git/worktree safety, and herdr integration.

Write `GLOSSARY.md` with the flow's terms as the code and docs use them today: change, proposal, design, handoff,
close-out, ADR, living doc, run, lane, phase, task, parallel group, turn, round, worker, reviewer, verify, gate, final
gate, checkpoint, profile, tier, harness, effort.

This change adds both docs, so its own final gate would block it. Phase 2 sets `amends: [architecture, glossary]` in
this change's proposal in the same task that adds the key; before then the key does not parse.

### Rejected

- **A doc type under `docs/`.** A type implies many docs and a folder; these are single files, and the root is where
  people and agents look first.
- **One guard level for both.** Guarding the whole glossary stops the habit that makes it useful, adding terms as they
  appear. Leaving it unguarded lets one change quietly redefine a word every doc uses.
- **A boolean per doc in the proposal** (`architecture: true`). A list scales to project-defined high-level docs without
  schema changes.
- **Code owners.** Host-specific and person-based; the accepted proposal is already the person's decision and works in
  any repo.
- **Warn instead of fail.** A warning is the policy-in-prose this change exists to replace.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass.
- Shape lint: an architecture section with no fenced `mermaid` block fails when changed; a section over
  `max_prose_lines` fails and names the count; lines inside any fence do not count; `0` turns the cap off; the glossary
  is exempt by its defaults.
- Entries: `AmendedEntries` ignores additions and whitespace-only edits; reports a changed definition, a changed avoid
  line, a removal, and a rename. Lint flags duplicate terms (case-insensitive) and empty definitions.
- `check`, architecture: an edit with no amending accepted change fails with a `high-level` finding, also under
  `--fast`. Accepting a change with `amends: [architecture]` clears it; a `proposed` one does not.
- `check`, glossary: adding a term passes with no amending change; rewording a term fails and names it; a new
  `GLOSSARY.md` not yet at `HEAD` passes as all additions.
- `check` rejects `amends: [nonsense]`.
- Final gate, with the fake harness: a worker that rewords a glossary term without `amends` gets one fix round naming
  the term, also with reviewers set to none; a worker that only adds a term approves; an amending accepted change
  approves.
- Config: escaping path, unknown guard, and duplicate paths fail at load. Setting a path to `""` turns that doc off
  everywhere.
- `docs index` lists the high-level docs first; `init` in an empty repo writes both, and a second `init` leaves edited
  copies alone.
- Manually: run `good-vibes check` in this repo after the last phase; read `ARCHITECTURE.md` against `internal/` and
  confirm every package is in the code map and every section leads with a diagram; spot-check glossary terms against
  their use in `docs/concepts`.

## Risks

- **The guards block honest small fixes**, like a typo in a definition. That is the intended cost; the workaround is a
  tiny accepted change or a direct human commit. If it bites often, revisit with real cases.
- **Session-style edits with an unrelated accepted change open.** `check` cannot tell which change a working-tree edit
  belongs to, so any accepted change that amends the doc unlocks it. Acceptable: a person accepted that amendment, and
  the final gate scopes runs correctly.
- **The prose cap is too tight or too loose.** Ten lines is a guess. Writing this repo's doc in phase 3 is the
  calibration; set the default from what that doc needs, and keep the cap configurable.
- **Diagrams grow until they are unreadable.** The cap pushes words into node labels. The skills repeat the rule: one
  idea per diagram, split the code map by layer.
- **Glossary format drift.** A term written as bold text instead of a heading is invisible to the guard. Lint requires
  definitions under headings, and the template shows the format.
- **The docs drift anyway.** Guards stop unapproved edits, not missing ones. `doc-impact-review` gives final reviewers
  the map, which lists these docs first.
- **Prompt overrides.** Projects that override the final worker prompt still get the issue as a normal issue line.

## TODO

Effort: medium (threads one concept through config, docs scan, check, change meta, and the final gate, and the entries
guard must compare the right before and after in both session and orchestrated flows)

### Phase 1: Add high-level docs to config, docs, and init

- [x] Add `docs.high_level.<name>` with path, template, required sections, and guard to config and defaults; scan and
      lint configured files as built-in types, with diagram sections, the prose cap, and the entries format check for
      `guard = "entries"`; list them first in `llms.txt`; update `docs/reference/config.md` and
      `docs/reference/doc-front-matter.md`
- [x] Add the architecture and glossary templates and have `init` write each when missing; name both in the managed
  `AGENTS.md` block; update `docs/reference/commands.md` and `docs/concepts/living-docs.md`

### Phase 2: Guard edits with amends

- [x] Add `amends` to proposal front matter and `--amends` to `propose`, add `Entries`, `AmendedEntries`, and `Guard`,
  and add the `high-level` rule to `check` in full and fast modes, reading `HEAD` for the before copy; set
  `amends: [architecture, glossary]` in this change's proposal; update `docs/concepts/change-lifecycle.md` and the
  commands reference
- [x] Prepend guard issues in `finalReviewStep` for high-level docs the run diff touches without an accepted amending
  change, including runs with no final reviewers; update `docs/concepts/orchestrated-runs.md`

### Phase 3: Teach the skills and write this repo's docs

Effort: easy (prose edits that follow the design, plus two docs written from reading the packages and existing docs)

- [x] Update the `propose`, `design`, `implement`, and `docs` skills in `internal/templates/files/skills` and
      `.agents/skills` to read the high-level docs first, set `amends` only when needed, and add glossary terms as they
      are coined
- [ ] Write this repo's `ARCHITECTURE.md` and `GLOSSARY.md`, run `good-vibes docs index` and `good-vibes docs lint`
