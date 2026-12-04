# Close-out

## Overview

Doc upkeep now follows the reader. Planners read docs and distill what workers need into the design. Workers write
code, tests, and only the docs a task names. Generators own the mechanical reference facts. One docs pass per change
judges the impact list, either at the final gate of a run or in the close skill of a manual change.

```mermaid
flowchart LR
  subgraph Before
    BP["planner"] -->|reads| BD["docs"]
    BW["worker, every task"] -->|reads to edit, sweeps impact, edits| BD
    BF["final reviewer"] -->|code review plus one verdict per doc| BD
    BH["hand-typed reference facts"] --> BD
  end
  subgraph After
    AP["planner"] -->|reads and distills into design| AD["docs"]
    AW["worker, every task"] -->|edits only the docs the TODO names| AD
    AG["generators: commands, config, run state, front matter"]:::new -->|render whole reference docs| AD
    AX["one docs pass: final gate or close skill"]:::new -->|verdicts and fixes for the impact list| AD
    AF["final reviewer"] -->|code only| AC["code"]
  end
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** workers stop reading docs for context and sweeping `docs impact` every task. They work from the design,
  the code, and the checks the binary puts in their prompt.
- **Easier:** code reviewers spend their turn on code. The docs pass holds the impact list, the touched docs, and the
  doc rules, and its verdict merges through the same path the reviewer used.
- **Easier:** reference facts with a source of truth change with the code. `docs generate --check` fails a stale
  `commands`, `config`, `run-state`, or `doc-front-matter` region.
- **Easier:** every repo gets the reader rule and the generate-first defaults through the binary, not through this
  repo's `docs/`. `hand-reference` makes a hand-typed reference visible without failing `check`.
- **Easier:** `docs/concepts/orchestrated-runs.md` reads as a concept again at 194 lines, and the run mechanics live in
  package comments or the generated reference.
- **Harder:** an adopting repo sees `hand-reference` on every hand-written reference doc until its first docs-prune
  change wires a generator or records a `handwritten` reason.
- **Harder:** the config reference's prose now sits in a roughly 900-line comment block in `defaults.toml`. Editing that
  block and the key comments is how a maintainer changes the reference.
- **Harder:** each final review round pays one more turn when the impact or touched lists are non-empty. The docs pass
  also sees less code context than the code reviewer did.
- **Revisit:** whether later rounds can skip the docs pass when no doc changed. The change keeps it for safety until
  `analyze` shows the docs-pass cost per round.
- **Revisit:** a resumed run reads `docs_pass` from current config because `RunSettings` does not save it.
- **Revisit:** `runview` and `status` still show only a code reviewer's final verdict, so a round whose only final
  verdict is the docs pass is invisible there.
- **Revisit:** `hand-list` sees adjacent bullet lines only, so a loose list with blank lines between items escapes it.

## Alternatives considered

- **A `readers` field on doc types.** Code would never read it. One sentence per type in the concept doc and the skill
  carries the same rule without a field that can drift.
- **A docs pass that edits docs itself.** It would make the gate a second writer. The final worker already fixes
  `[Docs]` issues, and a reviewer that cannot write keeps the gate's roles clean.
- **Skipping the docs pass in later rounds when no doc changed.** A code fix can make an unlisted doc stale, so the
  pass stays until the cost data justifies the risk.
- **Making `hand-reference` an error.** It would fail `check` in every adopting repo the day it upgrades. A warning plus
  a recorded reason lets each repo close the gap in its own accepted prune change.
- **Shipping generators for other stacks.** Every ecosystem already has native tools, and a good-vibes copy would lag
  them. good-vibes owns the contract (a command that prints Markdown) and the check.
- **Generating whole docs through a region that spans the body without a front-matter flag.** Regions already support
  that, but `Scan.Impact` could not tell a fully generated doc from one with prose. `generated: true` gives the impact
  list and the budget rules the distinction.
- **Keeping per-task doc upkeep, stopping upkeep, making workers read more, or leaving cleanup to a person after each
  run.** Per-task upkeep charges workers who do not read. Stopping it leaves planners, the heaviest readers, with stale
  context. More reading adds cost with no evidence it helps. A person doing mechanical cleanup spends the costliest
  reader's time on the cheapest work.

## Implementation notes

- **Whole-doc generators print the region body only.** The doc keeps its front matter and H1, which `generated-prose`
  allows. The design expected the generator to print them; the shipped contract is simpler.
- **Prose sources differ by reference.** Command prose lives in `Long` help through `internal/cli/reference.go`, config
  prose in a marked block in `defaults.toml`, run-state prose in `internal/orchestrate/doc.go`, and lint rules in
  `docs.LintRules`. The status-feed JSON example is still hand-maintained inside the run-state prose block.
- **The `status --json` example moved to `run-state.md`, not into `status --help`.** Embedding the schema in help would
  be unusable; the help now links to the reference section.
- **The config layering narrative moved to a new concept doc.** `living-docs.md` was at its concept budget, so
  `docs/concepts/configuration.md` owns the layer order and the config reference links to it.
- **Round-one review fixes tightened the seam.** `docsChecked` is now the one source for the ADR's `Docs checked` and
  its `related` list, `missingDocIssues` prints the verdict's own reviewer label, and the unused docs-pass verify fields
  were removed. The docs pass reuses `applyDocVerdicts`, the re-ask, and `docChecks` rather than adding a second path.
- **A `generated: true` doc with no region at all passes `generated-prose`.** Only a region proves the doc's body is
  generated, so the drift check cannot verify an empty claim.
- **The budget skip reaches configured doc types only.** High-level docs still use `max_prose_lines`, so a generated
  high-level doc would need separate handling.
- **Fences and code spans inside a generated doc are skipped by `docs fences`, `docs names`, and the hand rules.** The
  config reference's TOML samples are therefore unchecked; its key table is still checked against `config.Keys()`.
- **A custom final reviewer template that renders `.ImpactDocs` still asks code reviewers for doc verdicts.** Its
  verdicts merge beside the docs pass, which produces harmless duplicates because `applyDocVerdicts` keys by path.
- **`docs/reference/change-files.md` remains hand-written.** It still warns `hand-reference`; the change generated the
  four references the design named.
- **The native tool table lives in both the `docs` and `configure` skills.** They must be edited together until a shared
  partial exists.
- **The `reference.md` starter's placeholder region is unregistered.** `docs lint` passes, but a repo's `check` asks for
  a `docs.generated` table before that region checks clean. `configure` now offers to wire one.

## Follow-ups

- Register a generator for `docs/reference/change-files.md`, or record a `handwritten` reason, so its `hand-reference`
  warning clears.
- Surface a docs-pass-only final verdict in `runview` and `status`, so a round with no code-review verdict is still
  visible.
- Save `docs_pass` in `RunSettings` so a resumed run keeps the docs behavior it started with.
- Generate the status-feed JSON example from `feed.Document` or a golden fixture instead of maintaining it by hand.
- Share the native tool table between the `docs` and `configure` skills through one template partial.
- Remove or simplify the `docgen config-keys` subcommand, which now exists only for its own tests.
- Add an index table to the generated commands reference, or move narrative `Long` help into a concept doc, if
  `--help` grows too long.
- Handle generated high-level docs in the `max_prose_lines` budget path.
- Make `hand-list` detect loose bullet lists with blank lines between items.
- Run a docs-prune change in each adopting repo to wire native generators and retire docs with no reader.
- After landing, measure doc edits against worker edits on the next ten runs. If they stay above 10%, revisit how much
  doc work remains in the design TODO.

## Docs checked

- docs/guides/agent-access.md — still true: it covers the stubs, `guide`, and version stamps, none of which changed; the
  skill rewrites alter text it does not quote.
- docs/guides/analyze-reviews.md — still true: clusters, levers, and coverage are unchanged; `final-docs-r<k>.md` is
  just read as final scope.
- docs/guides/git-hooks.md — still true: the only covered change is a test helper parameter, with no behavior change.
- docs/guides/herdr.md — still true: `keys.go` records the existing dashboard keys, and the doc's hosted-layout claim
  (`u` and `q` only) matches them.
- docs/guides/markdown.md — still true: the `internal/markdown` additions are lint helpers and do not change the rumdl
  standard or where it runs.
