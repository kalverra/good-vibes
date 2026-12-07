# Design: A ten-minute first change

## Key decisions

**Approach:** Add `tutorial` as a default doc type and write one tutorial in `docs/tutorials/`, then reorder the README
into an inverted pyramid that leads to it. Filing the walk as a guide would leave the Diátaxis claim false, and a
repo-only type would deny every adopting repo the fourth kind.

**Touches:** `internal/config/defaults.toml`, a new doc template, init, lint, index, the Hugo order lists, the prose
type lists, `docs/tutorials/first-change.md`, `docs/guides/getting-started.md`, and `README.md`. Existing doc types and
commands must not change.

**Done when:** A person in a scratch repo follows the tutorial verbatim in trial mode and ends with a written ADR and
only their own edits in `git status`, in about ten minutes.

## Context

The reader-facing entry points today are `README.md`, `docs/guides/install.md`, and `docs/guides/getting-started.md`.
`README.md` is a high-level doc with `guard = "file"`, so editing it needs this change's `amends: [readme]`. It carries
no front matter, so lint runs only its body checks (`names-path`, `names-<vocab>`, `hand-table`, fence checks).

Doc types come from `[docs.types.<name>]` in `internal/config/defaults.toml`. The defaults are `concept`, `guide`,
`runbook`, `reference`, and `decision`. There is no `tutorial` type, folder, or template, even though the README and the
`gv-docs` skill call the split Diátaxis. Lint (`internal/docs/lint.go`) enforces "a doc lives in its type's folder", so
a tutorial cannot sit in `docs/guides/` with `type: tutorial`, and a `type: guide` doc in `guides/` would blur the two
Diátaxis kinds the proposal separates.

Every consumer of the type list reads the config generically:

```mermaid
flowchart LR
  DEF[internal/config/defaults.toml<br/>docs.types.*] --> CFG[config.Docs.Types]
  CFG --> INIT[init: keepDir per type dir]
  CFG --> LINT[docs lint: folder, budgets, fences]
  CFG --> IDX[docs index: one map group per type]
  CFG --> TPL[docs template: embedded files/docs/*.md]
  HUGO[sites/hugo layouts: hard-coded section order] -.->|not config-driven| SITE[docs site nav]
  SKILL[gv-docs skill text, living-docs concept,<br/>doc-front-matter and config reference] -.->|hand-written type lists| READER[reader]
```

The hard-coded places are the Hugo sidebar and index order lists, and the prose type lists in the `gv-docs` skill
(embedded at `internal/templates/files/skills/docs/SKILL.md` and copied to `.agents/skills/gv-docs/SKILL.md` by
`good-vibes update`), `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, `docs/reference/config.md`,
and `docs/guides/docs-site.md`.

The tutorial depends on commands its four dependencies build:

- `trial-mode`: the switch that turns trial mode on, where trial changes and ADRs live, how `status` reports it, and the
  promote command.
- `adopt-existing-repo`: `init` in a repo with existing docs and a `CLAUDE.md` gives a clean first `check`.
- `build-version`: `good-vibes --version` prints a real version after `go install`.
- `uninstall`: removes what `init` wrote, for the "drop it" step and its end-to-end walk.

`sh` fences in docs are checked by `go run ./tools/docgen sample sh`, which parses each `good-vibes` command line
against the CLI tree. That check is the automated proof that every command the tutorial shows exists with those flags.

## Approach

Three slices, in order: add the `tutorial` doc type, write the tutorial, then reshape the README around it.

### The `tutorial` doc type

Add a default type, not a repo-only table. The product claims Diátaxis, and Diátaxis has four kinds; the missing one
should ship to every repo, not only this one.

<!-- good-vibes:unchecked a sketch of the new default table -->

```toml
[docs.types.tutorial]
dir = "tutorials"
required_sections = []
template = "tutorial.md"
max_lines = 300
max_spans_per_100_lines = 60
allowed_fences = ["sh", "text", "mermaid"]
```

The budget matches `guide` but drops `toml`, `yaml`, and `json`: a tutorial walks one path and links to the config
reference instead of teaching config. No required sections, as with `guide`, so the template carries the shape without
lint forcing headings. The template (`internal/templates/files/docs/tutorial.md`) has: what you will build, Before you
start, numbered Steps with an expected result after each, What you have now, and Next steps.

```mermaid
flowchart LR
  T[tutorial type in defaults.toml]:::new --> INIT[init writes docs/tutorials/.gitkeep]
  T --> LINT[lint: folder and budgets]
  T --> IDX[llms.txt: Tutorial group]
  T --> TPL[docs template tutorial]:::new
  T --> HUGO[hugo order lists: tutorials first]:::new
  T --> PROSE[type lists in skill, concept, references]:::new
  classDef new stroke-width:3px
```

Rejected: putting the tutorial in `docs/guides/` as `type: guide`. It works with no code, but it leaves the Diátaxis
claim false and gives the next tutorial no home. Rejected: a `[docs.types.tutorial]` table only in this repo's
`good-vibes.toml`. It keeps the change config-only, but every adopting repo would lack the type the product names.

### The tutorial

One doc, `docs/tutorials/first-change.md`. It walks one person through one small change in their own repo, in trial
mode, with one interactive agent session. It never mentions orchestrated runs, profiles, teams, or Herdr.

```mermaid
sequenceDiagram
  actor P as Person
  participant GV as good-vibes
  participant A as Agent session
  P->>GV: install, --version
  P->>GV: skills install (user-level stubs)
  P->>GV: turn on trial mode (trial-mode's switch)
  GV-->>P: status says trial mode
  P->>A: "use gv-propose for <small change>"
  A->>GV: propose, writes trial proposal
  P->>GV: accept <slug> --by <name>
  P->>A: "use gv-design"
  A->>GV: design, check <slug>
  P->>GV: implement <slug> (interactive)
  GV->>A: phase prompt
  A-->>P: code and doc edits in the repo
  P->>A: "use gv-close"
  A->>GV: done <slug>
  GV-->>P: ADR in the trial folder
  P->>P: read the ADR, commit the code as a normal PR
```

The tutorial ends with a fork:

```mermaid
flowchart LR
  END[ADR read, code committed] --> KEEP[Keep it]
  END --> DROP[Drop it]
  KEEP --> PROMOTE[promote trial into changes/ and docs/decisions/]
  PROMOTE --> INIT[init --harness ...]
  INIT --> CONF[gv-configure, then the onboarding skill from adopt-existing-repo]
  DROP --> OFF[turn trial off and remove its private folder,<br/>as trial-mode documents]
  DROP --> STUBS[skills remove]
  DROP -.->|only if init was run| UN[uninstall]
```

Exact command names, flags, and the trial folder path come from the merged trial-mode, adopt-existing-repo,
build-version, and uninstall changes. The tutorial names nothing those changes did not ship; where a dependency's
reference doc already explains a command, the tutorial links to it instead of restating it (one home per fact).

The tutorial says up front what the reader needs (a git repo, an agent harness the skills support, about ten minutes)
and links to the README's "Is this for you?" section rather than repeating it. The example slug is `first-change`, and
the tutorial tells the reader to pick a change that fits in one phase: a small bug fix, a missing flag, a doc fix.

`docs/guides/getting-started.md` gains one line at the top pointing new readers at the tutorial. Nothing else in it
changes; trial-mode owns any trial-mode text there.

### The README

The README's sections reorder into an inverted pyramid:

```mermaid
flowchart TB
  subgraph Before
    B1[What it is] --> B2[Core philosophy] --> B3[How it works] --> B4[Why good-vibes? table]
    B4 --> B5[Key features x8] --> B6[Quickstart] --> B7[Docs]
  end
  subgraph After
    A1[What it is, one paragraph]:::new --> A2[Is this for you?]:::new --> A3[Install]
    A3 --> A4[Try it: link to the tutorial]:::new --> A5[Set up for a team: init, flow commands]
    A5 --> A6[Core philosophy and how it works, trimmed]
    A6 --> A7[Why good-vibes? table] --> A8[Key features] --> A9[Docs, with Tutorials]
  end
  classDef new stroke-width:3px
```

"Is this for you?" is the single home for: what the flow costs per change (a proposal and a design before code), which
agents it supports (the harnesses `skills install` and `init --harness` support, read from the code, not guessed), who
gains (teams where agents write much of the code and want a "why" record), and when to skip it (one-line fixes, repos
with no agent use, teams that will not read proposals). The tutorial and getting-started link to it.

The comparison table and the feature list stay, below the quickstart. Trimming feature prose that duplicates
`docs/concepts/` is allowed; moving whole sections into docs is not needed.

## Verification

- **Type wiring.** Config tests assert the `tutorial` default (dir, template, budgets). The templates test that every
  default type's template exists covers `tutorial.md`. The init test that lists created paths includes
  `docs/tutorials/.gitkeep`. `good-vibes docs template tutorial --id x --title X` prints the new template.
- **Lint.** `good-vibes docs lint` passes with the tutorial in `docs/tutorials/`. A copy moved to `docs/guides/` fails
  the folder rule (checked by hand once, not committed).
- **Commands exist.** The full `good-vibes check` runs the `sh` fence check on the tutorial and README, so every
  `good-vibes` command and flag they show parses against the CLI tree. `docs names` checks backticked command spans.
- **End-to-end walk.** In a scratch repo under `$TMPDIR` (`git init`, one source file, a `docs/` folder and a
  `CLAUDE.md` to look like a real repo), follow the tutorial verbatim with the binary built from the worktree. Play the
  agent's part by hand where a step asks the agent to write a file. Confirm after each step that the stated result
  matches. Confirm:
  - `git status` after `done` shows only the code and doc edits of the change, nothing from the flow.
  - `good-vibes status` reports trial mode.
  - The ADR is where the tutorial says it is.
  - "Keep it": promote moves the change history into `docs/decisions/`, and `init` then `good-vibes check` pass.
  - "Drop it": after the trial-off steps, `git status` is clean and the trial folder is gone. In a second scratch repo
    where `init` ran, `uninstall` removes what it wrote. Record the walk, any step that took longer than stated, and the
    total time in the phase handoff.
- **README.** Read it top to bottom on GitHub's renderer width: what it is, who it is for, install, and the tutorial
  link all appear before the first table.
- Standard: `go test ./...`, `golangci-lint run`, `rumdl check .`, `good-vibes docs lint`, `good-vibes docs index`,
  `good-vibes check`.

## Risks

- **Dependency drift.** A dependency renames a command or moves the trial folder after this design. The `sh` fence check
  catches renamed commands and flags; the end-to-end walk catches a wrong path. Implement does not start until all three
  dependencies are done, so their names are fixed.
- **Ten minutes is false.** Agent sessions vary. The walk records real time; if it runs long, the tutorial says what the
  slow part is rather than promising a number it cannot keep.
- **New default type surprises adopters.** `init` writes one more empty folder in every repo, and `uninstall` must treat
  it like the other type folders. Uninstall reads the type list from config, so it should follow; the init path test and
  an uninstall run in the second scratch repo show it.
- **README loses a reader who wanted features.** The feature list and comparison stay on the page, lower down, and the
  docs links keep every guide reachable.
- **Restated facts drift.** The tutorial links to the reference for flags and config instead of restating them, so a
  later change has one place to fix.

## TODO

### Phase 1: Add the tutorial doc type

Complexity: low (one config table and one template following the existing type pattern, plus prose lists in known files)

Risk: low (config and template tests, the init path test, and docs lint fail loudly on a mistake, and it is easy to
revert)

- [ ] Add `[docs.types.tutorial]` to `internal/config/defaults.toml` with `dir = "tutorials"`,
      `template = "tutorial.md"`, and the guide budget minus `toml`, `yaml`, and `json` fences. Add the embedded
      template `internal/templates/files/docs/tutorial.md` with front matter and the sections from the Approach. Add
      `"tutorials"` first in both Hugo order lists. Update tests that pin the default types, the template set, and the
      paths `init` writes.
- [ ] Docs: add `tutorial` to the type and budget tables in `docs/reference/doc-front-matter.md`, the built-in budget
      sentence in `docs/reference/config.md`, the type list and Overview diagram in `docs/concepts/living-docs.md`, and
      the sidebar order in `docs/guides/docs-site.md`. Add a `tutorials/` line to the type list in the embedded
      `gv-docs` skill (`internal/templates/files/skills/docs/SKILL.md`) and refresh the repo copy with
      `good-vibes update`. Run `good-vibes docs lint`, `good-vibes docs generate`, and `good-vibes docs index`.

### Phase 2: Write the first-change tutorial

Complexity: medium (stitches together the commands and paths of three dependency changes, each documented elsewhere,
without restating them)

Risk: low (docs only; the `sh` fence check parses every command against the CLI tree, and the scratch-repo walk checks
the paths and results)

- [ ] Write `docs/tutorials/first-change.md` from `good-vibes docs template tutorial`: install and check the version,
      `skills install`, turn on trial mode with the switch as built by trial-mode, then propose, accept, design,
      implement interactively, close, and read the ADR, ending with "Keep it" (the promote command as built by
      trial-mode, then `init` and the onboarding order as built by adopt-existing-repo) and "Drop it" (trial-off steps
      as built by trial-mode, `skills remove`, and `uninstall` as built by uninstall for a repo that ran `init`). Use
      only one interactive session; do not mention orchestrated runs or Herdr. Link to reference docs for flags and
      paths instead of restating them. Add one line at the top of `docs/guides/getting-started.md` pointing new readers
      at the tutorial.
- [ ] Walk the tutorial end to end in a scratch repo under `$TMPDIR` with the worktree's binary, as Verification
      describes, including the "Keep it" and "Drop it" paths. Fix every step whose stated result does not match, and
      record the walk and the real time in the phase handoff. Run `good-vibes docs lint` and `good-vibes docs index`.

### Phase 3: Lead the README to the tutorial

Complexity: low (reordering and trimming one file to a stated section order)

Risk: low (one doc file; body lint and the `sh` fence check cover it, and a bad edit is a plain revert)

- [ ] Restructure `README.md` (amends `readme`) to the After order in the Approach: a one-paragraph what-it-is, a new
      "Is this for you?" section (cost per change, supported agents read from the harness code, who gains, when to
      skip), install, a "Try it" link to `docs/tutorials/first-change.md`, team setup with the flow commands, then
      philosophy and how it works, the comparison table, key features, and a Docs list with a Tutorials entry. Point the
      tutorial's "Before you start" at the new section. Run `good-vibes docs lint` and `good-vibes check`.
