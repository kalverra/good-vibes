# Design: Write docs for the readers who use them

## Context

Doc work lives in four places today.

- **Skills** (`internal/templates/files/skills/`, copied into `.agents/skills/` by `good-vibes update`):
  - `design` tells the planner to put a doc update in every task that changes behavior.
  - `implement` tells a session worker to read `ARCHITECTURE.md`, `GLOSSARY.md`, and `docs for` output. It then sweeps
    `docs impact` at each phase end and lists every doc it checked in the handoff.
  - `close` folds the run's doc verdicts into the ADR.
  - `docs` holds the six principles.
  - The `agents.md` template and this repo's `AGENTS.md` tell every agent to run `docs for` before editing unfamiliar
    code.

- **The orchestrated worker prompt** (`orchestrate/prompt.go`, `renderWorker`) is already lean. It says only "Write docs
  the task names under docs/." The doc edits orchestrated workers make come from TODO tasks and `[Docs]` fix rounds.

- **The final gate** (`orchestrate/final.go`) puts the docs map, the touched docs, the impact list, and four doc rules
  into the code reviewer's prompt (`prompts/final-reviewer.md`).
  - `finalDocsAsked` is true when the template renders `.ImpactDocs`.
  - `applyDocVerdicts` keeps the verdicts for listed docs.
  - `reaskDocVerdicts` asks a reviewer again once, with `prompts/final-reviewer-docs.md`.
  - `missingDocIssues` raises a `[Docs]` issue for any doc still missing.
  - `docChecks` records the outcome per doc at approval.

- **Doc tooling** (`internal/docs`, `internal/docs/generated`, `tools/docgen`):
  - Generated regions are marked spans that `docs generate` rewrites and `check` fails on drift.
  - `hand-table` flags a table of three or more names from one vocabulary.
  - `Scan.Impact` lists every doc whose `covers` holds a changed path, generated or not.
  - `tools/docgen` prints the command tables, config keys, name lists, and example regions.
  - In this repo, 160 of the 1,902 lines in the commands and config references are generated. The run-state and
    front-matter references are entirely hand-written.

- **Other repos.** Six other repos on this machine use good-vibes. None uses a generated region. parlay-club has 8
  hand-written reference docs and pr-triage has 10. Five of the six carry the `docs for` rule in their `AGENTS.md`. They
  get rules from three places:
  - the binary: prompts, config defaults, lint, and `guide`;
  - their `.agents/skills/` copies and `AGENTS.md` managed block, which only `good-vibes update` refreshes;
  - the `docs/` starters `init` wrote from `internal/templates/files/docs/`.

  Nothing in this repo's `docs/` reaches them. `skill-drift-check` makes a stale skill copy visible, and this change
  waits on it.

```mermaid
flowchart TD
  DS[design skill: doc edit in every behavior task] --> TODO[design TODO]
  TODO --> W[worker: edits named docs]
  IS[implement skill: read high-level docs, docs for, impact sweep] --> SW[session worker]
  FR[final reviewer prompt: code + docs map + impact list + doc rules] --> V[verdicts: code issues + doc verdicts]
  V --> RA[re-ask missing doc verdicts]
  V --> FW[final worker fixes code and docs]
  SCAN[Scan.Impact: every covering doc] --> FR
```

## Approach

### Who reads docs

The living-docs concept gets a **Readers** section. Docs serve two readers:

- **People** read the README, guides, and runbooks to use and operate the system.
- **Planners** read the high-level docs, concepts, reference docs, and ADRs to write proposals and designs.

Workers rarely read docs. The planner distills what a worker needs into the design, and the binary puts the design,
handoffs, and checks into the worker's prompt. A doc that neither reader needs is a pruning candidate. The section cites
the transcript counts from the proposal as of 2026-12.

**Planner** joins the glossary: the agent that writes a proposal or design. It reads living docs and ADRs and distills
them into the design. The README's Document section gets one line on the rule.

This repo's concept doc is not enough, because no other repo reads it. The rule goes into every text the binary ships:

| Shipped text | What it says |
|---|---|
| `agents.md` template (the `AGENTS.md` managed block and the `guide` overview) | One Rules line: docs are for people and planners; workers work from the design. It replaces the `docs for` line with a planner-scoped one. |
| `docs` skill | The Readers rule, each doc type's readers, and generate-first |
| `propose` and `design` skills | Planners read the high-level docs, the docs map, `docs for`, and ADRs, and distill them into the design |
| `implement` skill | Work from the design and the code; edit only the docs a task names |
| `close` skill | The session's one docs pass |
| `docs-prune` skill | The reader test and the generate-first audit |
| `reference.md` starter | A generated-region placeholder and a comment naming the generate-first rule |

### Planners schedule only the doc edits readers need

The `design` skill changes its doc rule. A task names a doc edit only when the change alters something a person or
planner reads: a command, a config key, a flow step, a concept, or a high-level doc. Three kinds of edit are never
scheduled:

- an edit to a generated doc or region, because the generator owns it;
- a local *why*, which belongs in a code comment next to the code;
- an edit that only keeps a list in sync.

The `implement` skill drops three things: the high-level doc and `docs for` reads (the design already holds what the
worker needs), the phase-end impact sweep, and the doc lines in the handoff's **Done** section.

The session flow still needs its one docs pass. It moves to the `close` skill: before the close-out, run
`good-vibes docs impact --base <change base>`, judge each doc, fix the stale ones, and list the verdicts in the
close-out's `Docs checked`. `done` falls back to that section when the change has no run summary, so a session's
verdicts reach the ADR. The `docs for` line in `AGENTS.md` and the `agents.md` template becomes a planner rule.

```mermaid
flowchart LR
  P[planner] -->|reads docs, ADRs; runs docs for| D[design: TODO names only reader-facing doc edits]
  D --> W[worker: code, tests, named docs]
  W --> C{flow}
  C -->|orchestrated| DP[final gate docs pass]
  C -->|session| CL[close skill: one docs impact pass]
```

### The docs pass at the final gate

Each final review round gets one extra turn, the **docs pass**, after the code reviewers. It owns every doc judgment the
code reviewer holds today.

```mermaid
sequenceDiagram
  participant G as final gate round k
  participant CR as code reviewers 1..n
  participant DP as docs pass
  participant FW as final worker
  G->>CR: final-reviewer prompt: diff, proposal, design, standards; no docs
  CR-->>G: final-review-r<k>-<n>.md
  alt impact list or touched docs non-empty
    G->>DP: final-docs prompt: impact list, touched docs, docs map, doc rules
    DP-->>G: final-docs-r<k>.md: Docs checked + Docs issues
    opt a listed doc has no verdict
      G->>DP: re-ask once (final-reviewer-docs prompt)
    end
  end
  G->>G: applyDocVerdicts, missingDocIssues, union issues
  alt any issue
    G->>FW: fix round
  end
```

- **Who runs it.** The first final reviewer's spec runs the docs pass in its own session, keyed `docs-final`, so its
  context never mixes with the code review. With no final reviewers, there is no docs pass, as today.
- **What it reads.** The new `prompts/final-docs.md` holds what the code reviewer's prompt holds today:
  `## Docs to check`, the docs map, the touched docs, and the four doc rules (budget overrides, cross-doc duplication,
  code-retelling, glossary scope). It writes a verdict file with `## Docs checked` and, when something is wrong, a
  `## Bad` section of `[Docs]` issues. `ParseVerdict` already reads both.
- **File name.** `final-docs-r<k>.md` and `final-docs-r<k>.log`. `k` is the run's `FinalReviews` number from
  `keep-review-rounds`. The re-ask writes `final-docs-r<k>-docs.md`.
- **Merging.** The docs pass verdict joins the round's verdicts with the reviewer label `docs:<spec>`. It counts as
  asked, so `applyDocVerdicts`, `missingDocIssues`, `docChecks`, and the ADR's `Docs checked` read it unchanged.
- **The code reviewer.** The default `final-reviewer.md` drops `.DocsMap`, `.TouchedDocs`, `.ImpactDocs`, and the doc
  rules, and its ranking drops `Docs`. `finalDocsAsked` then reads false for the default template, so the gate ignores
  stray doc verdicts from code reviewers. A custom template that still renders `.ImpactDocs` keeps working, and its
  verdicts merge beside the docs pass.
- **Config.** `implement.final.docs_pass` defaults to `true`. With `false`, doc verdicts come only from a reviewer
  template that asks for them; the embedded default asks for none.
- **analyze.** `parseReviewName` reads `final-docs-r<k>.md` as final scope with reviewer 0 and round `k`, so doc
  findings stay countable on their own.

```mermaid
flowchart LR
  subgraph Round k
    CR[code reviewers] --> VS[verdicts]
    DP[docs pass]:::new --> VS
  end
  VS --> ADV[applyDocVerdicts: docs pass is asked]
  ADV --> MDI[missingDocIssues]
  MDI --> GATE{issues?}
  GATE -->|yes| FIX[final worker]
  GATE -->|no| DC[docChecks -> run summary -> ADR]
  classDef new stroke-width:3px
```

### Whole generated docs

A doc can declare that its whole body is generated:

```yaml
generated: true
```

- **Lint.** A new rule, `generated-prose`, fails a `generated: true` doc that has a written line outside a generated
  region, other than its H1. The generator prints the intro too. Budget rules skip these docs, because the generator
  owns their size.
- **Impact.** `Scan.Impact` skips `generated: true` docs. The drift check already proves them true, so nobody spends a
  turn judging them. A doc that only has regions stays on the list, because its prose can still go stale.
- **Lists.** `hand-table` gains a sibling, `hand-list`: a bullet list of three or more names from one vocabulary. It
  uses the same patterns and the same exclusions.

### Generate first in every repo

Each repo wires its own generators, because only it knows its stack. good-vibes enforces the expectation and points at
the tools.

- **A generate-first doc type.** Doc types gain `generate_first = true|false`. The embedded defaults set it on
  `reference`, so every repo gets it, including repos that never edited the type.
- **A warning, `hand-reference`.** A doc of a generate-first type with no generated region and no `generated: true` gets
  a warning, at `warn` level even for a changed doc. It names the fix: register a generator, or give the reason the doc
  has no source of truth.
- **The reason.** A doc can set `handwritten: "<reason>"` in its front matter, such as "contracts with an external
  service we do not own". Like a `budget` override, lint reports a reason the doc no longer needs, which happens once
  the doc gains a region.
- **Native tools.** The `docs` and `configure` skills list native tools by what they document, and tell the agent to
  check the repo's own stack before writing a custom printer:

| Fact | Native source |
|---|---|
| CLI commands and flags | The parser's own help or doc output: cobra `doc`, click via `mkdocs-click` or `sphinx-click`, `clap-markdown`, commander or yargs help |
| Config and data shapes | A JSON Schema from the type: pydantic `model_json_schema`, `schemars`, `zod-to-json-schema`; then `jsonschema2md` |
| HTTP and RPC APIs | The OpenAPI, GraphQL, or protobuf spec: `redocly` or `widdershins`, `graphql-markdown`, `protoc-gen-doc` |
| Database schema | The live or migrated schema: `tbls` |
| Infrastructure | `terraform-docs` |
| Library API | The language's doc tool: `go doc` or `gomarkdoc`, `pdoc`, TypeDoc with its Markdown plugin, rustdoc |

A generator is any command that prints Markdown to stdout, registered as `[docs.generated.<name>]`. `configure` offers
to wire one for each hand-written reference doc it finds and writes the table entry.

- **Pruning existing trees.** The `docs-prune` skill gains two audits:
  - **The reader test:** for each doc, name the person or planner who needs it. A doc with no reader is deleted, or its
    facts move into code comments.
  - **The generate-first audit:** for each `hand-reference` finding, find the native source or record a `handwritten`
    reason.

  After upgrading, a repo's first prune change uses both.

### Rollout to other repos

The binary carries the prompts, lint, defaults, and `guide` text. The repo copies need `good-vibes update`, which
`skill-drift-check` now asks for. A repo's existing docs need its own prune change, accepted by its own people. After
the release:

1. In each repo, run `good-vibes update`. The drift warning goes away.
2. Run `good-vibes check` and read the `hand-reference`, `hand-list`, and `hand-table` findings.
3. Propose a prune change in that repo with `gv-docs-prune`, which wires generators and cuts docs with no reader.

```mermaid
flowchart LR
  REL[release with this change] --> UP[repo: good-vibes update, prompted by the drift warning]
  UP --> CHK[repo: check shows hand-reference findings]
  CHK --> PR[repo: docs-prune change wires native generators, cuts docs with no reader]
  PR --> SAME[same read and write flow as this repo]
```

### Generate this repo's references

`tools/docgen` gains whole-doc generators. Each prints the region body for one doc: a short intro and every section, so
`docs/reference/*.md` becomes one region per doc. The doc keeps its front matter and H1, which lint allows outside the
region. Each doc's facts move to the code that owns them:

| Doc | Source of truth | Where its prose moves |
|---|---|---|
| Commands | the CLI tree: `Use`, `Short`, `Long`, `Example`, flags, groups; the TUI key maps | each command's `Long` help, so `--help` and the doc say the same |
| Configuration | the embedded defaults file and its comments; the config schema | comments in the embedded defaults file |
| Run state | the `Run` record's fields, JSON tags, and doc comments | doc comments on the fields |
| Doc front matter | the front-matter fields and the lint rule registry | doc comments on fields and rules |

Narrative that fits no source stays put: the config layering, for example, lives in the concept doc. A reference with no
source of truth left is folded into a concept or guide.

### Trim the orchestrated-runs concept

`docs/concepts/orchestrated-runs.md` (1,385 lines) shrinks to the concept: what a run is, its stages, who owns what, and
how it resumes. Mechanics move to package doc comments in `orchestrate`, file names and fields move to the generated
run-state reference, and restated rules become links. The doc's `budget` override goes, so the default concept budget
applies.

### Rejected

- **A `readers` field on doc types.** Code would never read it. One sentence per type in the concept doc and the skill
  says the same thing.
- **A docs pass that edits docs itself.** It would be a second worker with write access at the gate. The final worker
  already fixes `[Docs]` issues, and a reviewer that cannot write keeps the gate's roles clean.
- **Skipping the docs pass in later rounds when no doc changed.** It saves a turn, but a code fix can make an unlisted
  doc stale. Revisit once `analyze` shows docs-pass cost per round.
- **Making `hand-reference` an error.** It would fail `check` in every adopting repo the day it upgrades, before anyone
  could wire a generator. A warning with a recorded reason makes the gap visible and lets the repo close it in its own
  prune change.
- **Shipping generators for other stacks.** Every ecosystem already has native tools, and a good-vibes copy would lag
  them. good-vibes owns the contract (a command that prints Markdown) and the check.
- **Generating whole docs through a region that spans the body.** That already works. But without the front matter flag,
  `Scan.Impact` cannot tell a fully generated doc from one with prose.

## Verification

- **Docs pass.**
  - A run whose diff hits a covered doc runs one docs pass after the code reviewers and writes `final-docs-r1.md`.
  - The code reviewer's prompt has no `## Docs to check` and no docs map.
  - A stale verdict raises a `[Docs]` issue, and the final worker fixes it. The next round's docs pass approves.
  - A docs pass that skips a listed doc gets one re-ask, then a `[Docs]` issue.
  - A run whose diff hits no doc and touches none runs no docs pass.
  - With `docs_pass = false`, the old behavior holds for a template that renders `.ImpactDocs`.
  - A custom template that renders `.ImpactDocs` merges its verdicts beside the docs pass.
  - The run summary and the ADR's `Docs checked` match the docs pass verdicts.
- **analyze.** It counts docs-pass findings as final scope and keeps them apart from code-reviewer findings.
- **Generated docs.**
  - A `generated: true` doc with a hand-written paragraph fails `generated-prose`.
  - The same doc drops off `docs impact`.
  - A three-name bullet list from a vocabulary raises `hand-list`, and an ADR does not.
- **This repo's references.**
  - `good-vibes docs generate --check` passes on all four reference docs.
  - `good-vibes accept --help` and the commands reference say the same thing.
  - `rg -c . docs/reference/*.md` minus region lines is under 20 per doc.
- **Generate first.**
  - A reference doc with no region gets `hand-reference` as a warning. Adding a region clears it. A `handwritten` reason
    clears it, and lint reports the reason once a region exists.
  - A repo whose config never mentions doc types still gets `generate_first` on `reference`.
  - `good-vibes init` in a scratch repo writes a reference starter whose generated-region placeholder passes lint.
- **Other repos.** Build the binary. Then, in throwaway copies of parlay-club and pr-triage:
  - Run `good-vibes update`: the managed block and skills carry the Readers rule and no unscoped `docs for` line.
  - Run `good-vibes check`: it warns `hand-reference` on their hand-written reference docs and fails nothing new.
  - Run `good-vibes guide docs-prune`: the output names both audits and the native tool table.
- **Skills.**
  - `good-vibes update` refreshes `.agents/skills/`.
  - The `implement` skill names no impact sweep, and the `close` skill names one.
  - `good-vibes guide design` states the reader-facing doc rule.
- **Measure after landing.** Rerun the transcript count from the proposal on the next ten runs. Doc edits should be
  under 10% of worker edits. Code findings should hold or rise, measured with `analyze` once `keep-review-rounds` lands.
- `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint --all`, `good-vibes check`.

## Risks

- **A stale doc slips past.** The docs pass sees what the reviewer saw before, but in a fresh session with less code
  context. A docs pass that approves while a planner later finds the doc wrong is the failure. We would notice it in
  `[Docs]` findings in later changes' reviews, or in a planner's corrections.
- **Generated reference loses nuance.** Moving prose into `Long` help makes `--help` longer. Keep `Long` to what a user
  of that command needs. Narrative goes to a concept or guide.
- **Fewer scheduled doc edits leave a concept doc stale.** The docs pass still judges every concept doc on the impact
  list, so a missed edit becomes a `[Docs]` issue, not silent drift.
- **Extra cost per round.** One more turn per final review round. It replaces the share of the code reviewer's turn that
  went to docs, and it runs only when the lists are non-empty.
- **Noise in adopting repos.** `hand-reference` lands on every hand-written reference doc at once. Keeping it a warning
  and offering a reason keeps it from failing hooks, and the throwaway-copy check above shows how loud it is before
  release. If it drowns other findings, `check` can group it into one line per repo.
- **Repos that never run `update`.** They keep the old skills. `skill-drift-check` warns in every `check` until they do.
  Anything that must reach them sooner belongs in the binary: prompts, defaults, lint, or `guide`.
- **Custom templates.** A repo with a custom final reviewer template that renders `.ImpactDocs` gets doc verdicts from
  both. Duplicates are harmless: `applyDocVerdicts` keys by path, and a stale verdict from either raises an issue.

## TODO

### Phase 1: Say who docs are for

Complexity: low (prose in the shipped templates, one concept doc, the README, and one glossary term)

Risk: medium (the `agents.md` template reaches every repo's managed block on update; template and guide tests pin it)

- [x] Add the Readers rule to the shipped text: the `agents.md` template's Rules (which also feeds the `guide`
      overview), and the `docs`, `propose`, and `design` skill templates, naming each doc type's readers in the `docs`
      skill. Add a Readers section to `docs/concepts/living-docs.md`, the **Planner** term to `GLOSSARY.md`, and one
      line to the README's Document section. Run `good-vibes update` to refresh this repo's `AGENTS.md` block and
      `.agents/skills/`.

### Phase 2: Move doc upkeep to the planner and one pass

Complexity: low (skill and template text that follows the existing skill layout)

Risk: medium (skill text steers every future session; only `guide` and update tests check it)

- [x] Narrow the `design` skill's doc rule to edits a person or planner reads, never a generated doc, a local why, or
      list syncing. Drop the high-level doc read, the `docs for` step, the impact sweep, and the handoff doc lines from
      the `implement` skill. Docs: update `docs/concepts/implement-sessions.md`.
- [x] Add the session docs pass to the `close` skill: `docs impact --base <change base>`, judge, fix, and list verdicts
      in the close-out. Scope the `docs for` rule in `AGENTS.md` and the `agents.md` template to planners. Docs: update
      `docs/concepts/change-lifecycle.md`. Run `good-vibes update`.

### Phase 3: Add the final gate docs pass

Complexity: medium (a new reviewer turn threaded through the round loop, verdict merging, re-ask, and analyze)

Risk: medium (every run with a final reviewer changes; orchestrate tests cover merging, and a run fixture covers the
round)

- [x] Add the docs pass turn with `prompts/final-docs.md`, the `docs-final` session, `final-docs-r<k>` files, the
      `implement.final.docs_pass` key, and verdict merging through `applyDocVerdicts`, `missingDocIssues`, and the
      re-ask. Docs: update the final gate section of `docs/concepts/orchestrated-runs.md` and the key in
      `docs/reference/config.md`.
- [x] Drop the docs map, touched docs, impact list, doc rules, and the `Docs` rank from the default `final-reviewer.md`,
      and teach `analyze` to parse `final-docs-r<k>.md`. Amend `GLOSSARY.md`: **Impact list** and **Doc verdict** name
      the docs pass as the judge. Amend `ARCHITECTURE.md`: add the docs pass to the reviewer roles in the Lenses diagram
      and the invariant on who keeps docs true. Amend the README flow diagram so the docs pass judges doc impact and the
      worker writes "code, tests, named docs".

### Phase 4: Generate first in every repo

Complexity: medium (front matter, three lint rules, a doc-type key, and the impact scan across `docs`, `frontmatter`,
and `config`)

Risk: medium (`hand-reference` lands in every adopting repo's `check`; lint is table-tested, and the throwaway-copy run
measures the noise)

- [x] Add `generated: true` front matter, the `generated-prose` rule, the budget skip, and the `Scan.Impact` skip. Docs:
      update `docs/reference/doc-front-matter.md` and the Generated regions section of `docs/concepts/living-docs.md`.
- [x] Add `hand-list` beside `hand-table`. Add the `generate_first` doc-type key (on for `reference` in the embedded
      defaults), the `hand-reference` warning, and the `handwritten` reason with its no-longer-needed report. Give the
      `reference.md` starter a generated-region placeholder. Docs: add the key to `docs/reference/config.md` and the
      rules to `docs/reference/doc-front-matter.md`.
- [x] Teach the `docs` and `configure` skills generate-first with the native tool table, and have `configure` offer to
      wire a generator per hand-written reference doc. Add the reader test and the generate-first audit to the
      `docs-prune` skill. Run `good-vibes update`, then verify on throwaway copies of parlay-club and pr-triage. Docs:
      update the Pruning section of `docs/concepts/living-docs.md`.

### Phase 5: Generate the commands reference

Complexity: medium (moves prose into CLI help across many commands and builds a whole-doc generator over the CLI tree
and key maps)

Risk: low (the drift check and docgen golden tests catch every mismatch; help text is user-visible but reviewable)

- [x] Move each command's reference prose into its `Long` help, generate `docs/reference/commands.md` whole from the CLI
      tree and the TUI key maps with `generated: true`, and drop the per-group regions from `good-vibes.toml`.

### Phase 6: Generate the config, run-state, and front-matter references

Complexity: medium (three generators over the defaults file, the run record, and the front-matter and lint registries)

Risk: low (drift check and golden tests; the sources are comments the compiler keeps next to the code)

- [x] Generate `docs/reference/config.md` whole from the embedded defaults and schema, moving its prose into the
      defaults file's comments and the layering narrative into `docs/concepts/living-docs.md` or a new concept link.
- [x] Generate `docs/reference/run-state.md` from the run record's fields and `docs/reference/doc-front-matter.md` from
      the front-matter fields and lint rules, moving their prose into doc comments.

### Phase 7: Trim the orchestrated-runs concept

Complexity: medium (judging which of 1,385 lines are concept, which are mechanics, and where each belongs)

Risk: low (docs and comments only; lint, names, and budgets check the result)

- [x] Docs: rewrite `docs/concepts/orchestrated-runs.md` as a concept under the default budget, move mechanics into
      `orchestrate` package comments or the generated references, replace restated rules with links, drop its `budget`
      override, and fix `covers` and `related` on the docs that pointed into it.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
