# Design: Let people write the proposal and the design's key decisions

## Key decisions

**Approach:** A guided interview writes each answer straight into the change file, and a new `consult` command runs a
strong model in an interactive session on one bounded question, writing notes under `changes/<slug>/consults/`. The
alternative, keeping the template-plus-skill flow, leaves the person to write inside an agent session and never returns
control cleanly.

**Touches:** New `interview` and `consult` packages, `docshape`'s design sections, `tui`, `cli`'s `propose` and
`design`, the skills, and a `[plan]` config table. The binary's ownership of ticks and records, the proposal section
names, and the rule that a person alone accepts must not change.

**Done when:** A person writes one real proposal end to end in a plain terminal with one consult and one critique in
under 15 minutes, and the filled proposal passes `check` and `accept`.

## Context

Today `propose` and `design` only scaffold a file. All the writing happens elsewhere, almost always in an agent session.

```mermaid
flowchart LR
  CLI["cli: proposeCmd / designCmd"] -->|templates.Render| TPL["templates: proposal.md, design.md<br/>(agent-facing HTML hints)"]
  CLI -->|Store.Create| FILE[changes/slug/proposal.md]
  DS["docshape: ProposalSections, DesignSections, Empty"] --> UNF["change: UnfilledSections"]
  UNF --> GATES["check, accept, design, implement refuse unfilled"]
  SKILL["skills: gv-propose, gv-design"] -->|agent writes everything| FILE
```

The parts this change leans on:

- **`docshape`** is a leaf. It names the flow's headings, and `Empty` treats a section that holds only its hint comment
  as unfilled. Hints can change freely because they never count as prose.
- **`change`**: `Store.Create` refuses an existing change folder. `Proposal.UnfilledSections` and
  `Design.UnfilledSections` drive `UnfilledError`, which `accept`, `design`, and `implement` share.
- **`templates`** renders `proposal.md` and `design.md` from `templates.Data`. Golden tests pin the output
  (`internal/templates/testdata/proposal.golden.md` and the lens variant).
- **`lens`** adds a proposal or design section, with its guidance as the hint.
- **`tui`** already runs Bubble Tea v2 with `bubbles` for the implement start screen. It renders and edits state that
  other packages compute. It never decides flow rules.
- **`cli/implement.go`** owns the terminal test (`isTerminalReader(stdin) && isTerminal(stdout)`) and `runSingle`. That
  is the pattern for starting one interactive harness session: `c.app.Harnesses`, then `adapter.Run` with
  `harness.Interactive`.
- **Roles** are written `harness`, `harness:tier`, or `harness@model`, and `[harness.<name>.tiers]` maps tiers to
  models. `harness.Request` carries `Model`, `Effort`, and `Permissions` (`Edit`, `ReadOnly`).
- **Skills.** The sources live in `internal/templates/files/skills/<name>/SKILL.md`. `.agents/skills/gv-*` are managed
  copies that `good-vibes fix` refreshes.
- **Invariants that must hold:** the binary alone ticks boxes and writes run records, people alone accept, and the
  section names that `check`, `accept`, and the ADR fold read do not change. Only the design gains a section.

## Approach

### Parts and seams

```mermaid
flowchart TD
  INT["interview (new): questions, Pending, Fill"] --> DS[docshape]
  TPL[templates] -->|hint text| INT
  TUIQ["tui: question form (new)"] -->|renders questions| INT
  CLI[cli: propose, design] -->|terminal + not --no-prompt| TUIQ
  CLI -->|writes answers| INT
  CONS["consult (new): brief, notes path, file guard"] --> INT
  CONS --> DOCS["docs: docs for, ADR resolver"]
  CLIC["cli: consult (new)"] --> CONS
  CLIC -->|adapter.Run interactive| HARN[harness]
  TUIQ -.->|"consult action"| CLI
  CLI -.->|runs| CLIC
```

- **`interview`** is new. It holds the questions and the pure text operations, and imports only `docshape` and `lens`.
  It is the single source of question text for both the template hints and the terminal form, so the editor and the
  guided flow can never drift.
- **`tui`** gets a question form. It shows one question, takes an answer, and returns an outcome: answered, skipped,
  consult, or quit. It writes nothing itself.
- **`consult`** is new. It builds a brief, picks the notes path, and checks which files a session changed. `cli` runs
  the harness.

### Questions

```go
// interview
type Question struct {
    ID      string // stable key, e.g. "context", "why-now"
    Section string // docshape heading the answer lands under
    Label   string // bold lead-in inside a shared section, "" when the answer is the whole section
    Ask     string // the plain question
    Example string // one short example answer
    Pick    PickKind // PickNone, PickArea, PickAmends, PickDependsOn, PickTickets
}

func ProposalQuestions(lenses lens.Set) []Question
func KeyDecisionQuestions(lenses lens.Set) []Question
func Pending(body string, qs []Question) []Question // unanswered, in order
func Fill(body string, q Question, answer string) (string, error)
```

| ID | Section | Label | Ask |
|---|---|---|---|
| `context` | Context | | What happens today, and why does it hurt? Who hits it, and how often? |
| `why-now` | Goals and non-goals | Why now | Why is this worth doing now? |
| `goals` | Goals and non-goals | Goals | What does done look like? Name what you could check. |
| `non-goals` | Goals and non-goals | Non-goals | What is out of scope, even if it seems related? |
| `direction` | Decision | | Which way will you go, and why not the obvious alternative? |
| `area`, `amends`, `depends-on`, `tickets` | front matter | | Picked from a list, never typed as YAML |
| one per proposal lens | lens title | | The lens guidance |

The design's new **Key decisions** section asks:

| ID | Label | Ask |
|---|---|---|
| `approach` | Approach | What approach did you choose, and what did you rule out? |
| `touches` | Touches | Which parts of the system does it change, and what must not change? |
| `done-when` | Done when | How will we know it works, beyond the tests passing? |

Rules for `Fill` and `Pending`:

- **A whole-section answer** (`Label == ""`) replaces the section's body. It keeps nothing of the hint comment.
- **A labeled answer** writes `**<Label>:** <answer>` as its own paragraph inside the shared section. The section's hint
  comment is dropped once the first labeled answer lands.
- **Pending** reports a whole-section question when `docshape.Empty` says its section is empty. A labeled question is
  pending in two cases: its section is empty, or the section holds other labeled answers but not this one. So a person,
  or an agent, who writes the section by hand without labels is never asked again: any prose counts.
- **Front matter picks** use the existing normalizers (`normalizeAmends`, `normalizeDependsOn`,
  `change.NormalizeTickets`, `config.ValidAreaName`) and rewrite only their own key.
- **Ratings** are not asked in the proposal. The template keeps them as commented keys, and the design rates each phase.

### Guided flow

```mermaid
stateDiagram-v2
  [*] --> Scaffold: propose slug (folder missing)
  [*] --> Resume: propose slug (folder exists, status proposed)
  Scaffold --> Ask: terminal and no --no-prompt
  Scaffold --> Done: not a terminal, or --no-prompt
  Resume --> Ask: Pending is not empty
  Resume --> Done: nothing pending
  Ask --> Ask: answer saved, next question
  Ask --> Ask: skipped
  Ask --> Consult: consult key
  Consult --> Ask: session ends, notes path shown on the same question
  Ask --> Done: quit, or all answered
  Done --> [*]: print next step (check, critique, accept)
```

- **Resume.** `propose` on an existing change folder no longer fails while the change is `proposed`. On a terminal it
  resumes the questions. Off a terminal, or past `proposed`, it keeps today's "already exists" error. `--title` and the
  list flags still apply only when the command creates the change.
- **Every answer is written before the next question shows.** A crash or a quit loses at most the answer being typed.
- **`design <slug>` gets the same treatment for Key decisions.** The first run scaffolds and asks, and the second run
  validates, as today. When the design exists and Key decisions is pending on a terminal, it asks before validating.
- **`--no-prompt`** on both commands keeps today's behavior. Agents and the skills pass it.
- **Keys.** The form uses a multi-line text area: `ctrl+s` saves, `esc` skips, `ctrl+o` consults, and `ctrl+e` opens
  `$EDITOR` on the answer. The footer lists the keys, following the TUI redesign's footer hints.

### Consult and critique

```mermaid
sequenceDiagram
  participant P as person
  participant C as cli consult
  participant B as consult.Brief
  participant H as harness (interactive)
  participant G as consult.Guard
  P->>C: consult slug "question" [--role] [--effort] [--path]
  C->>B: build from proposal, design Key decisions, area ADRs, docs for paths
  B-->>C: prompt + notes path changes/slug/consults/NN-topic.md
  alt --print
    C-->>P: brief on stdout (paste into any harness)
  else
    C->>G: snapshot git status
    C->>H: adapter.Run(Interactive, Edit, role model, effort)
    H-->>P: person and model talk; model writes notes file
    C->>G: compare git status
    G-->>P: warn for any changed file other than the notes file
  end
```

- **Command.** `good-vibes consult <slug> [question]`, with `--critique`, `--role`, `--effort`, repeatable `--path`, and
  `--print`. A missing question opens a one-line prompt on a terminal and is an error otherwise.
- **The brief puts stable content first, for cache reuse.** Its order is:
  1. the advisor role rules
  2. the high-level doc list
  3. the ADRs in the change's `area`, each by title and path, not body
  4. `good-vibes docs for` results for each `--path`
  5. the proposal and Key decisions with hints stripped
  6. the question
  7. the notes path
- **The role rules.** Explore read-only. Answer with Findings, Options (each with trade-offs and a cost estimate),
  Recommendation, and Evidence (paths). Write only the notes file. Never edit `proposal.md` or `design.md`.
- **Notes.** The file is `changes/<slug>/consults/NN-<topic>.md`. `NN` counts up, and `topic` is the question shortened
  to a slug. It is a change file like a handoff, carries no doc front matter, and is deleted at close with the folder.
  `gv-close` reads it for Alternatives considered.
- **Critique** (`--critique`) uses the critic role and a fixed brief: list gaps as questions, and do not rewrite. On a
  person's request it may add Mermaid diagrams to the proposal. That is the one consult allowed to edit the proposal,
  and the guard allows it.
- **Permissions.** The session runs with `harness.Edit`, because `ReadOnly` cannot write the notes file. The guard is
  the backstop: it warns and never reverts. It snapshots `git status --porcelain` before and after, so the person sees
  any stray edit.
- **Config.** A new `[plan]` table holds `advisor = "claude:top"`, `critic = "claude:fast"`, and
  `advisor_effort = "high"`. They use the same role syntax and the same resolution as implement roles. `--role` and
  `--effort` override them.

```mermaid
flowchart LR
  FORM["question form"] -->|ctrl+o| ACT["outcome: consult(question ID)"]
  ACT --> CLI["cli: save draft, run consult with question = the asked question"]
  CLI --> NOTES[notes file]
  CLI -->|reopen form on same question| FORM2["form shows: notes at changes/slug/consults/..."]
```

### Skills

- **`gv-propose`** gets three paths. The first runs when the proposal holds a person's prose: critique it and do not
  rewrite. The second runs on a person's request: draft it, as today, with `--no-prompt`. The third answers a consult
  brief: follow the brief's role rules. Agent-facing guidance moves here from the template, including the Mermaid Before
  and After pair and the ratings rubric.
- **`gv-design`** treats Key decisions as settled when a person wrote them, and fills them itself only when they are
  empty, saying so in its reply. It reads `consults/` before exploring, and it limits exploration to
  `good-vibes docs for` on the parts Key decisions names.
- **`gv-close`** reads `consults/` when it writes Alternatives considered.

### Rejected options

- **Questions in a config file:** that adds a schema and a doc to keep in step for copy that rarely changes. Lens
  guidance already covers repo-specific questions.
- **A `ReadOnly` consult that prints its answer** for the binary to capture: hosted and interactive sessions give the
  binary no reliable way to capture the answer. A notes file works in every harness and in `--print` mode.
- **Making Key decisions optional:** an optional section is skipped, and the design would keep making the person's
  choices. A required section with an agent fallback keeps both paths working.

## Verification

- `go test ./...`, `golangci-lint`, and `good-vibes docs lint` pass. Golden tests cover both templates.
- **`interview` table tests:**
  - `Fill` and `Pending` over fresh scaffolds, sections a person wrote in their own shape, partly labeled Goals, lens
    sections, and repeated fills.
  - A filled proposal passes `check` and `accept` with no unfilled findings.
- **Proposal round trip:** answer every proposal question through `Fill`, run `check <slug>`, and expect zero errors.
  The ADR fold of that proposal keeps the labeled paragraphs and drops every hint.
- **TUI model tests:** send key messages and assert the outcome. Cover save, skip, consult, quit mid-answer, and the
  picker selections for area, amends, and depends-on.
- **CLI tests:**
  - `propose` with a non-terminal stdin scaffolds exactly as today.
  - `--no-prompt` skips the questions on a terminal.
  - `propose` on an existing `proposed` change off a terminal still errors.
  - On an `accepted` change it errors in every mode.
  - `design` adds Key decisions, and validation refuses it when unfilled.
- **Consult:**
  - `--print` output starts with the stable blocks in order, which is the cache-friendly ordering.
  - It names the notes path and includes the stripped proposal.
  - The guard reports a file edited outside the notes path.
  - A fake adapter run writes the notes file, and the next `consult` numbers its file `02-`.
- **Manual:**
  - Write one real proposal end to end in a plain terminal with no Herdr, with a consult on Decision and a critique.
  - Time it against the proposal's 15-minute goal.
  - Note the session cost from the harness for comparison with the proposal's baseline.

## Risks

- **Existing designs fail `check`.** The new required Key decisions section breaks them. Phase 1 adds the section to
  this repo's active designs. Other repos see one clear "missing section" finding, which is acceptable for a PoC.
- **A person writes the Goals section by hand without the labels** and gets asked again. `Pending` treats any prose in a
  labeled section as answering all of its labels once none of the labels is present. Tests cover this.
- **A consult agent edits the proposal anyway.** The guard warns but cannot stop it in `Edit` mode. We notice from the
  warning and the git diff.
- **Interactive sessions may not return cleanly to the form.** Some harnesses leave the terminal in a raw state. The CLI
  restores the terminal and starts a fresh Bubble Tea program after each consult, rather than suspending the old one.
- **Terminal detection misfires in CI or herdr panes** and could block on input. The flow runs only when both stdin and
  stdout are terminals, as the implement start screen does, and `--no-prompt` is always available.

## TODO

### Phase 1: Human-first templates and the Key decisions section

Complexity: medium (adds a leaf package, a required design section, and a template seam that check, accept, and the ADR
fold all read)

Risk: medium (a new required section changes check results for every design; golden and check tests cover it, but other
repos see new findings)

- [x] Add the `interview` package with the proposal and Key decisions question tables, `Pending`, and `Fill` (whole and
      labeled answers, hint removal, front matter picks through the existing normalizers). Render each proposal and
      design hint from it so the template shows the plain question and example. Move agent-only guidance (Mermaid pair,
      ratings rubric) out of the template and into `gv-propose` and `gv-design`. Update the golden files. Fix the stale
      "Why, Problem, and Decision" text in `propose --help`. Update the change-lifecycle concept and
      `docs/reference/change-files.md` for the new hint wording.
- [x] Add `docshape.KeyDecisions` as the first entry in `DesignSections`, and scaffold it in `design.md`. Add a filled
      Key decisions section to each active design under `changes/`. Add the `Key decisions` term to `GLOSSARY.md`,
      document the section in the change-lifecycle concept and the change-files reference, and add `interview` to the
      code map in `ARCHITECTURE.md`.

### Phase 2: Guided propose and design in the terminal

Complexity: medium (a resumable ask-and-write loop across cli, tui, and change, with terminal-detection and status
rules)

Risk: medium (writes only change files a person is creating, but the interactive form is checked through model message
tests, not a real terminal)

- [x] Add the tui question form: multi-line text area, skip, quit, `$EDITOR` handoff, the area, amends, and depends-on
      pickers, and the footer hints. It returns an outcome and never writes. Wire `propose` to run it after scaffolding
      on a terminal, write each answer through `interview.Fill` before the next question, resume on an existing
      `proposed` change, and honor `--no-prompt`. End with a next-step line naming `check`, `consult --critique`, and
      `accept`. Add `docs/guides/write-a-proposal.md` as the person's how-to (`good-vibes docs index` after) and point
      the getting-started guide at it.
- [x] Wire `design` to ask the Key decisions questions on first scaffold and before validation when they are pending,
      with the same `--no-prompt` rule. Update the change-lifecycle steps for both commands.

### Phase 3: Consult and critique

Complexity: medium (a new command that composes the docs resolver, a harness launch, a git-status guard, and a return
path into the form)

Risk: medium (starts real harness sessions with edit permission; the guard and brief are unit-tested, the harness launch
only through a fake adapter)

- [x] Add the `consult` package: brief builder in the stable-first order, notes path numbering under
      `changes/<slug>/consults/`, and the git-status guard. Add `good-vibes consult <slug> [question]` with
      `--critique`, `--role`, `--effort`, `--path`, and `--print`, running the session like `runSingle`. Add the
      `[plan]` config table (`advisor`, `critic`, `advisor_effort`) to `defaults.toml` with its comments. Add the
      `Consult` term to `GLOSSARY.md` and `consult` to the code map in `ARCHITECTURE.md`. Add the consult and critique
      steps to the write-a-proposal guide.
- [x] Connect the form's consult outcome: save the draft, run the consult with the asked question, restore the terminal,
      and reopen the form on the same question with the notes path shown. Teach `gv-close` to read `consults/` for
      Alternatives considered.

### Phase 4: Skills and the person-or-agent split

Complexity: medium (skill rules shape agent behavior across three flows and must agree with the commands and the high-
level docs)

Risk: low (prose and managed copies, checked by the skill drift check and docs lint; a wrong rule shows up in the next
planning session)

- [x] Rewrite `gv-propose` with the critique, draft (`--no-prompt`), and consult-brief paths. Rewrite `gv-design` to
      treat a person's Key decisions as settled, read `consults/` first, and scope exploration to `good-vibes docs for`
      on the named parts. Refresh the managed copies with `good-vibes fix`.
- [x] Amend `ARCHITECTURE.md`: the Invariants paragraph and ownership diagram say people write the proposal and Key
      decisions and agents write the design's mechanics, handoffs, close-outs, and living docs. Amend `GLOSSARY.md`:
      redefine Planner as the person or agent that writes a proposal or design. Amend `README.md`: the flow diagram's
      Propose and Design steps, the Propose and Design sections, and the quickstart line for `propose`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
