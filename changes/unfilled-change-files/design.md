# Design: Stop an unfilled proposal or design from moving forward

## Context

Four places read a change today, and none asks whether its core sections hold prose:

- `check.Change` (`internal/check/check.go`) checks that the proposal's three sections and the design's five sections
  exist (`docshape.ProposalSections`, `docshape.DesignSections`). It asks whether a **lens** section is filled through
  `lens.Set.Unfilled`, which treats a section as empty when `docshape.StripHints` leaves nothing.
- `acceptCmd` (`internal/cli/change_cmds.go`) loads the proposal and calls `proposal.Accept`. It never checks the body.
- `writeOrConfirmDesign` (same file) checks the TODO grammar with `todo.Validate()` and moves the status to `designed`.
  The starter TODO from `internal/templates/files/design.md` ("Name the first phase" / "Describe the first task") is
  valid grammar, so it passes.
- `implement.Validate` (`internal/implement/implement.go`) is the one gate behind `Inspect`, `InspectResume`, and
  `Prepare`, so a session, an orchestrated start, `--print`, and the start screen all pass through it. It checks status,
  acceptance, and TODO grammar.

Layers: `cli` and `check` and `implement` all import `change`; `change` imports `docshape` and `markdown`. `templates`
imports only `frontmatter`, and tests in `templates_test` already import `change`.

```mermaid
flowchart TD
  CLI_ACCEPT[cli accept] --> PROP[change.Proposal]
  CLI_DESIGN[cli design] --> TODO[todo.Validate]
  CHECK[check.Change] --> LENS[lens.Unfilled: lens sections only]
  IMPL[implement.Validate] --> TODO
  LENS --> STRIP[docshape.StripHints]
```

The `Next:` line after `propose` (`change_cmds.go`) prints a literal `<slug>`.

## Approach

### One rule in `change`

Add the rule next to the types it reads, so every caller gets the same answer:

```go
// UnfilledSections names each core section present in body whose text, with
// guidance comments stripped, is empty. A missing section is not reported here;
// check already reports it.
func (p *Proposal) UnfilledSections() []string
func (d *Design) UnfilledSections() []string

// StarterTodo reports whether the TODO still holds the scaffold's starter
// phase name or starter task text.
func (t *Todo) StarterTodo() bool
```

`UnfilledSections` walks `docshape.ProposalSections()` or `docshape.DesignSections()`, resolves each through
`docshape.Headings` (so `## Goals` counts for Goals and non-goals), reads the body with `markdown.SectionBody`, and
calls `docshape.StripHints`. The design's `TODO` section is skipped there; its phases are never comment-only, so
`StarterTodo` covers it instead.

Move the comment-stripping helper that `lens` uses into `docshape` as `docshape.Empty(section string) bool`, and have
both `lens.Set.Unfilled` and the new methods call it. One definition of "holds only comments".

The starter strings live in `docshape` as `StarterPhase = "Name the first phase"` and
`StarterTask = "Describe the first task"`. A test in `templates_test` renders the design template, parses its TODO, and
asserts it holds exactly those two strings, so a template edit cannot drift from the rule.

```mermaid
flowchart TD
  DS[docshape: Empty, StarterPhase, StarterTask]:::new
  CH[change: UnfilledSections, StarterTodo]:::new --> DS
  LENS[lens.Unfilled] --> DS
  CHECK[check.Change] --> CH
  CHECK --> LENS
  ACCEPT[cli accept] --> CH
  ACCEPT --> LENS
  DESIGN[cli design confirm] --> CH
  DESIGN --> LENS
  IMPL[implement.Validate] --> CH
  TT[templates_test: template matches starters]:::new -.-> DS
  classDef new stroke-width:3px
```

### Callers

| Caller | Reads | On unfilled |
|---|---|---|
| `check.Change` | proposal core sections always; design core sections and starter TODO when `design.md` exists | one `Error` finding per section, rule `unfilled`, message `"## Context" holds only its guidance comment`; one finding `TODO still holds the starter phase` |
| `accept` | proposal core sections and proposal-stage lens gaps | refuse; list the sections; nothing is written |
| `design` (confirm path) | proposal core sections, design core sections, design-stage lens gaps, starter TODO | refuse before the status change; list what to fill |
| `implement.Validate` | proposal and design core sections, starter TODO | refuse with the same list |

`implement.Validate` leaves lens gaps to `check` and `design`: it has no project directory to load lenses from, and a
change only reaches `designed` through `design`, which now checks them.

The refusal message is shared: `change.UnfilledError(path string, sections []string, starter bool) error` renders
`changes/x/design.md is not filled in: Context, Approach; TODO still holds the starter phase`. Lens gaps join the
section list by title.

```mermaid
sequenceDiagram
  participant P as person
  participant CLI as cli design
  participant CH as change
  P->>CLI: good-vibes design x
  CLI->>CH: proposal.UnfilledSections, design.UnfilledSections, todo.StarterTodo
  alt anything unfilled
    CH-->>CLI: sections
    CLI-->>P: error naming sections, status unchanged
  else filled
    CLI->>CH: status = designed
    CLI-->>P: x is designed
  end
```

### The `Next:` line

`propose` prints `then good-vibes check <the slug>` with the real slug. The test asserts the slug.

### Rejected

- **Compare the whole file to a fresh render.** Misses a half-filled file, and the render depends on lenses and front
  matter that change after scaffolding.
- **Minimum word count.** Rejects a short real section and passes filler.
- **A marker the author deletes.** A forgotten marker blocks a filled change, and a deleted one passes an empty change.

## Verification

- `change` unit tests: a rendered proposal and design report every core section; one filled section drops out; a section
  holding only a comment plus whitespace counts as unfilled; an unclosed comment runs to the section end; the `## Goals`
  alias works; a TODO with the starter phase name, or only the starter task text, is a starter; a renamed phase with
  real tasks is not.
- `lens` tests still pass unchanged after the move to `docshape.Empty`.
- `templates_test`: the rendered design template's TODO holds exactly `StarterPhase` and `StarterTask`.
- `check` tests: a scaffolded change reports `unfilled` errors for the proposal; adding a scaffolded design adds its
  sections and the starter finding; a filled change reports none.
- CLI tests on a temp repo: `propose` then `accept` fails and leaves `status: proposed`; fill the proposal, `accept`
  passes; `design` scaffolds, the confirm run fails naming Context, Approach, Verification, Risks, and the starter TODO,
  and leaves the status; fill them, the confirm run marks `designed`. `implement --print` on a change whose design was
  emptied after `designed` fails with the same list. The `Next:` line names the slug.
- End to end: repeat the scratch-repo walk from the proposal with the built binary; every step that passed on templates
  now stops with a message naming what to fill.
- `good-vibes check` in this repo passes, proving every active change is filled.
- `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.

## Risks

- **Test fixtures built from templates.** CLI and implement tests that scaffold a change and confirm it at once will
  fail. The phase fills those fixtures with a shared helper rather than weakening the rule. A large diff in test files
  is the signal; a skipped test is not acceptable.
- **A false positive on real prose.** Only text inside `<!-- -->` is stripped, so any visible sentence counts. A section
  whose author kept only a comment on purpose is the intended catch.
- **Closed or late-stage changes.** An `implementing` change with an empty section now fails `check`. Every active
  change here is filled; another repo sees the finding with the section named and fills it.
- **Starter text reused on purpose.** A phase really named "Name the first phase" is refused. Unlikely, and the message
  says why.

## TODO

### Phase 1: Name and enforce unfilled change files

Complexity: low (one rule in `change` beside an existing lens rule, then four call sites that already load the files)

Risk: low (unit and CLI tests on scaffolded and filled fixtures catch both false passes and false refusals, and the
repo's own `check` proves no active change regresses)

- [x] Move the comment-only test from `lens` into `docshape.Empty` and add `docshape.StarterPhase` and
      `docshape.StarterTask`, with a `templates_test` case that the design template's TODO holds exactly those strings.
      Add `Proposal.UnfilledSections`, `Design.UnfilledSections`, `Todo.StarterTodo`, and `change.UnfilledError` with
      unit tests, and report them from `check.Change` as `unfilled` errors with tests. Update the check rules in
      `docs/reference/change-files.md` and add an "Unfilled section" term to `GLOSSARY.md`.
- [x] Refuse in `accept`, the `design` confirm path, and `implement.Validate` through `change.UnfilledError`, with lens
      gaps joined in `accept` and `design`. Fill the template-built fixtures in CLI and implement tests through one
      helper. Fix the `propose` `Next:` line to print the real slug and assert it. Update `accept` and `design` in
      `docs/reference/commands.md` and the step text in `docs/concepts/change-lifecycle.md` and
      `docs/guides/getting-started.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
