# Design: Lint docs against the principles they should follow

## Context

All doc rules live in `internal/docs`. `Scan.Lint` runs the cheap rules on every doc: front matter, type and folder,
required sections, ids, `related`, retired keys, the high-level shape rules, and the `names-path` rule. `Scan.LintVocab`
runs the vocabulary list commands and checks code spans; it stays out of `check --fast` and the per-turn `docs lint`.
Every finding takes its severity from `severityFor`: `docs.lint.changed` for a doc this change touched, and
`docs.lint.existing` for the rest.

```mermaid
flowchart TD
  CLI[cli: docs lint, docs index, docs names] --> SCAN[docs.Scan]
  CHECK[check.Docs] --> SCAN
  SCAN --> LINT[Lint: front matter, type, sections,<br/>high-level shape, names-path]
  SCAN --> VOCAB[LintVocab: runs list commands]
  SCAN --> MAP[LLMSTxt: one map, every type]
  MD[markdown: Sections, ProseLines,<br/>HasFence, CodeSpans] --> LINT
  MAP --> IDX[docs/llms.txt]
  MAP --> FINAL[orchestrate finalDocs:<br/>final reviewer DocsMap]
  CHECK -->|IndexOutdated| IDX
```

The pieces this change builds on:

- **Doc types** are `config.DocType` tables under `[docs.types.<name>]` with `dir`, `required_sections`, and `template`.
  Config layers merge key by key, so a project that sets one key in a type table keeps the other defaults.
- **High-level docs** already have a shape budget: `max_prose_lines` per section and `diagram_sections`, with `0`
  meaning no cap. The type budgets copy that pattern.
- **Front matter** is strict: `docs.Load` decodes with `KnownFields(true)`, so a new key needs a field on
  `docs.FrontMatter`, and a typo in it fails to load.
- **`markdown.CodeSpans`** already skips fences, HTML comments, and generated regions. `markdown` also holds the
  generated-region marker regexes and `isFence`, but has no table parser.
- **`tested-examples` comes first.** The proposal lists it in `depends_on`. Its phase 1 adds
  `markdown.Fences(body string) (fences []Fence, stray []UncheckedMarker)`: each fence's opening line, its `Lang` (the
  lowercased first word of the info string, `""` when bare), and its body, with fences inside generated regions left
  out. The budget rule reads that list and adds no fence parser of its own.
- **ADR summaries.** `RenderDecision` takes the first sentence of the Decision section through `FirstSentence`, which
  now strips fences. Five old ADRs were written before that fix and still carry a whole Mermaid block or several
  paragraphs as their summary: `fast-test-suites`, `reuse-check-results`, `phase-notes-from-tasks`, `reviewer-feedback`,
  and `simplify-implement-agent-selection`. Nothing reports them.
- **Retired keys.** `sources` and `last_verified` still sit on `docs.FrontMatter` so old docs load. `retired.go` finds
  them, the `retired` rule reports them, and `docs lint --fix` runs `FixRetired`, a line-based front matter edit that
  leaves every other byte alone. No doc or template in this repo carries either key today; one old ADR names
  `last_verified` in prose only.
- **Concept diagrams.** The `docs` skill says every concept doc keeps a Mermaid diagram in its Overview. None of the
  four concept docs here has an Overview or any Mermaid block, because nothing checks it. High-level docs already have
  the check: `diagram_sections` in `lintHighLevelDoc`.
- **The map.** `Scan.LLMSTxt` writes one `docs/llms.txt`: high-level docs, then one section per type. 81 of the 97 docs
  under `docs/` are ADRs. `Tree.IndexOutdated` returns one bool, and `check.Docs` turns it into one `index` warning. The
  final reviewer gets `scan.LLMSTxt` as `DocsMap` from `lane.finalDocs`, and its prompt already says ADRs are history.
- **CI** runs `rumdl`, not `docs lint --all`. The per-turn verify runs `docs lint`, which fails only on errors, so an
  existing doc over a new limit warns and keeps the repo green.

Measured today (body lines outside generated regions, and code spans per 100 of those lines):

| Doc | Lines | Spans per 100 | Fences |
|---|---|---|---|
| `concepts/orchestrated-runs.md` | 1119 | 63 | toml ×7, sh ×2, markdown |
| `concepts/change-lifecycle.md` | 222 | 65 | yaml ×4, markdown ×3 |
| `concepts/implement-sessions.md` | 175 | 51 | none |
| `concepts/living-docs.md` | 103 | 44 | markdown |
| `guides/herdr.md` | 480 | 47 | text, json, toml, sh ×2 |
| other guides | 42–130 | 14–49 | sh, toml, yaml |
| `reference/config.md` | 662 | 59 | toml ×16, markdown |
| `reference/commands.md` | 544 | 93 | json |
| `reference/doc-front-matter.md` | 103 | 49 | yaml ×2, markdown |
| `runbooks/release.md` | 65 | 23 | sh ×5 |
| ADRs (81) | median 116, max 211 | max 73 | mermaid, text |

Plain summaries run up to 238 characters. The broken ones run 547 to 769. No hand-written table today lists names from
one configured vocabulary; the config and command tables are already generated regions.

## Approach

Each principle gets the cheapest check that catches its common failure. Every new rule lives in `internal/docs` and
reports through the same `add(rule, message)` callback, so the changed/existing split applies with no new plumbing.

```mermaid
flowchart LR
  P1[1. explain what code cannot] --> B[budget-lines<br/>budget-spans]:::new
  P1 --> DG[diagram in concept Overview]:::new
  P3[3. little code, tested code] --> F[budget-fences]:::new
  P2[2. generate what can be] --> T[hand-table]:::new
  P4[4. stay true] --> N[names-path, names-vocab,<br/>generated drift, final reviewer]
  P5[5. easy to find] --> S[summary]:::new
  P5 --> M[ADR map]:::new
  B --> O[budget override<br/>in front matter]:::new
  F --> O
  classDef new stroke-width:3px
```

What no rule can judge stays in prose: the five principles, each with a "code checks" and a "you judge" half, go in
`docs/concepts/living-docs.md` and the `docs` skill.

### One plain sentence

A new `summary` rule in `lintDoc` runs on every doc, ADRs and high-level docs included. It reads the parsed value,
trimmed:

- holds a fence opener (```` ``` ```` or `~~~`): "summary holds a code fence; write one plain sentence"
- holds a line break (a YAML `|` block): "summary spans more than one line"
- is longer than `docs.lint.summary_max` runes: "summary is 412 characters, max 240"

`docs.lint.summary_max` defaults to `240`; `0` turns the cap off. 240 passes every plain summary in this repo (the
longest is 238) and fails every broken one (the shortest is 547). The cap is a backstop against pasted blocks, not a
style rule.

The repair path is `docs lint --fix`. A new `Scan.FixSummaries` rewrites the summary of each ADR that fails the rule,
using the same function `RenderDecision` uses. Other types are reported, not fixed: code cannot write their sentence.

```mermaid
flowchart TD
  FIX[docs lint --fix] --> S[FixSummaries]:::new
  S --> D{type decision and<br/>summary fails?}
  D -->|no| SKIP[leave it]
  D -->|yes| SEC[Decision section]
  SEC --> FS[FirstSentence]
  FS --> OK{passes the rule?}
  OK -->|yes| W[rewrite summary key]
  OK -->|no| TITLE[use the title]
  TITLE --> W
  classDef new stroke-width:3px
```

`decisionSummary` gains the same fallback, so `good-vibes done` never writes a summary the rule rejects. It checks
against `docs.DefaultSummaryMax` (240), because `renderADR` has no config; a project with a lower cap gets a lint
finding on the new ADR and edits one line.

The rewrite keeps the line-based approach of `removeRetired` in a new `internal/docs/frontedit.go`: replace a top-level
key and its indented continuation lines with one `key: <yaml scalar>` line. Every other line stays byte for byte.
Rewriting an ADR's summary is a metadata repair, not an edit to its history; the body is untouched.

### Drop the retired keys

`sources` and `last_verified` go away for good in the same phase. `docs.FrontMatter` loses both fields, so strict
decoding rejects a doc that still carries one, with the usual `front-matter` finding naming the key. `retired.go`, the
`Retired` field on `Doc`, the `retired` rule, and `FixRetired` are deleted. `docs lint --fix` then runs `FixSummaries`
alone, and its help says so. The paragraph on retired keys leaves `docs/concepts/living-docs.md`, the "Retired keys"
section and the lint list entry leave `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md` drops the
`--fix` sentence about them. This closes the follow-up the retired-keys ADR left open.

### Type budgets

`config.DocType` gains three budget keys and `diagram_sections`. Zero and empty mean no limit, as `max_prose_lines`
does.

```go
type DocType struct {
    Dir              string   `toml:"dir"`
    RequiredSections []string `toml:"required_sections"`
    Template         string   `toml:"template"`
    // MaxLines caps body lines outside generated region bodies. 0 means no cap.
    MaxLines int `toml:"max_lines"`
    // MaxSpansPer100Lines caps code spans per 100 body lines. A doc shorter than
    // 100 lines counts as 100. 0 means no cap.
    MaxSpansPer100Lines int `toml:"max_spans_per_100_lines"`
    // AllowedFences lists fence languages a doc may use. Empty allows any.
    AllowedFences []string `toml:"allowed_fences"`
    // DiagramSections must each hold at least one Mermaid fence, as for
    // high-level docs.
    DiagramSections []string `toml:"diagram_sections"`
    // OwnMap lists the type in <dir>/llms.txt instead of the main map (phase 4).
    OwnMap bool `toml:"own_map"`
}
```

What each limit measures:

- **Lines** are body lines, blank ones included, minus the lines inside generated region bodies. A generated table is
  principle 2 working, so it costs nothing. Fence lines count: code is what the budget limits.
- **Spans** come from `markdown.CodeSpans`, which already skips fences and generated regions. Density is
  `spans * 100 / max(lines, 100)`, so a short doc cannot trip the rule with five spans, and needs no special case.
- **Fences** come from `tested-examples`' `markdown.Fences`, which marks a fence inside a generated region with
  `Generated`. The rule skips those and reads `Fence.Line` and `Fence.Lang`; it ignores the stray markers, which
  `tested-examples` reports itself. A bare fence (`Lang == ""`) counts as `text`.

One small helper goes in `internal/markdown`: `WrittenLines`, the body lines outside generated region bodies.

The defaults, set in the last phase:

| Type | `max_lines` | `max_spans_per_100_lines` | `allowed_fences` | `diagram_sections` |
|---|---|---|---|---|
| `concept` | 250 | 60 | `mermaid` | `Overview` |
| `guide` | 300 | 60 | `sh`, `toml`, `yaml`, `json`, `text`, `mermaid` | none |
| `runbook` | 200 | 60 | `sh`, `text`, `mermaid` | none |
| `reference` | 600 | 0 | any | none |
| `decision` | 0 | 0 | any | none |

Why these numbers:

- **Concept, 60 spans.** The two concept docs that read as ideas, `living-docs` (44) and `implement-sessions` (51),
  pass. The two that retell mechanics, `orchestrated-runs` (63) and `change-lifecycle` (65), fail. 250 lines is above
  every concept doc but one, and that one is 1,119.
- **Concept, `mermaid` only.** "Diagrams and short prose" is the proposal's line. A TOML block in a concept doc is a
  reference fact in the wrong place.
- **Guides** run commands, so they keep `sh` and config fences. 300 lines passes every guide but `herdr` (480).
- **Reference, no span cap.** Naming flags and keys is the point of a reference doc. 600 lines passes `commands` (544)
  and flags `config` (662).
- **Concept, a diagram in `Overview`.** The skill already asks for it. Making it a rule is what makes it true.
- **ADRs, no budget.** `done` writes them from the close-out, and they are history. Trimming one to fit a budget would
  rewrite it. The summary rule still applies.

Findings, one rule each so a reader can grep and so the fence rule stays apart from `tested-examples`:

- `budget-lines`: "1119 lines, max 250 for concept docs; split it, move mechanics to a reference doc, or add a budget
  override with a reason"
- `budget-spans`: "63 code spans per 100 lines, max 60 for concept docs; ..."
- `budget-fences`: "line 133: fence language "toml" is not allowed in concept docs (allowed: mermaid)"

Budgets apply to docs-tree types only. High-level docs keep their own `max_prose_lines` and `diagram_sections`.

### Concept diagrams

`diagram_sections` on a doc type means what it means on a high-level doc, and runs the same code. The diagram loop in
`lintHighLevelDoc` moves into `lintDiagrams(body, required, diagramSections, add)`, and `lintDoc` calls it for both
kinds. A listed section that is missing gives the existing `section` finding; a section with no Mermaid fence gives the
existing `diagram` finding. A budget override does not cover it: a concept doc that cannot draw its parts is the wrong
type. A new `require_diagram = true` flag would be simpler to read but would add a second rule for the same check; this
reuses the rule, the messages, and the config shape a reader already knows.

### Budget overrides

An override lives in the doc's own front matter:

```yaml
budget:
  max_lines: 1150
  max_spans_per_100_lines: 70
  extra_fences: [toml, sh, markdown]
  reason: The run loop has many knobs and no reference doc yet; split it into a reference doc.
```

Front matter beats a config table for three reasons. The override travels with the doc through a rename. A reviewer sees
it in the same diff as the doc that needs it, and the final reviewer already gets the list of touched docs. And when
someone trims the doc, the override sits right there to delete.

```mermaid
flowchart TD
  D[doc] --> M[measure: lines, spans, fences]
  M --> T{type budget<br/>alone passes?}
  T -->|yes, no override| PASS[no finding]
  T -->|yes, has override| STALE[budget-override:<br/>doc fits; remove the override]:::new
  T -->|no| O{override?}
  O -->|no| FAIL[budget-lines, -spans, -fences]
  O -->|yes| R{reason set?}
  R -->|no| NR[budget-override:<br/>override needs a reason]:::new
  R -->|yes| L{passes type budget<br/>plus override?}
  L -->|yes| PASS
  L -->|no| FAIL
  classDef new stroke-width:3px
```

- `max_lines` and `max_spans_per_100_lines` replace the type's numbers. `extra_fences` adds to the type's list, so the
  front matter shows only the exceptions.
- `reason` is required. A blank one is a `budget-override` finding.
- An override the doc no longer needs is a `budget-override` finding. "Needs" means the doc fails the type budget
  without it. This keeps overrides from outliving the bloat they excuse.
- `docs.FrontMatter` gets `Budget *Budget` with `yaml:"budget,omitempty"`. Strict decoding covers its keys too.

The final reviewer prompt gains one line in phase 4: an override the diff adds or raises is a `[Docs]` finding unless
its reason holds.

### Tables that should be generated

A new `hand-table` rule runs in `Scan.Lint`, not `LintVocab`. It needs only the vocabulary patterns, not their list
commands, so `docs lint` and `check --fast` see it.

```mermaid
flowchart TD
  T[markdown.Tables: pipe tables outside<br/>fences, comments, generated regions]:::new --> R{3 or more body rows?}
  R -->|no| SKIP[skip]
  R -->|yes| C{every first cell is<br/>exactly one code span?}
  C -->|no| SKIP
  C -->|yes| V{every span owned by<br/>the same vocab pattern?}
  V -->|no| SKIP
  V -->|yes| F[hand-table: line 12: table lists 5<br/>config-keys names by hand;<br/>make it a generated region]
  classDef new stroke-width:3px
```

- Ownership uses the `LintVocab` rule: the first pattern that matches, in `config.SortedVocabNames` order. The rule
  reuses `compileVocabs` and never runs a list command.
- Listed-ness does not matter here. A name missing from its list is already a `names-<vocab>` finding.
- Three rows is the floor: two names in a table read fine and change rarely.
- Docs under `docs.names.exclude` are skipped, so ADRs never warn.
- `markdown.Tables(body) []Table` returns each table's start line and first-column cells. It skips the header and the
  delimiter row.

There is no escape hatch. A generator takes arguments, as `docgen commands --group setup` shows, so a curated subset can
be generated too.

### The ADR map

A type with `own_map = true` moves out of the main map into `<docs root>/<type dir>/llms.txt`. The default sets it on
`decision`. Deriving the path from the type's `dir` means a project that renames the folder needs no second setting.

```mermaid
flowchart LR
  SCAN[Scan] --> MAPS[Maps: main first,<br/>then one per own_map type]:::new
  MAPS --> MAIN[docs/llms.txt:<br/>high-level, living docs,<br/>one link per own map]
  MAPS --> ADR[docs/decisions/llms.txt:<br/>every ADR]:::new
  MAIN --> FINAL[final reviewer DocsMap]
  MAIN -.link.-> ADR
  classDef new stroke-width:3px
```

```go
// Map is one generated docs map.
type Map struct {
    Rel  string // relative to the docs root: "llms.txt", "decisions/llms.txt"
    Body []byte
}

func (s Scan) Maps(projectName string) []Map
func (s Scan) LLMSTxt(projectName string) []byte // Maps(...)[0].Body
func (t *Tree) StaleIndexes(scan Scan, projectName, navPath string) []string // replaces IndexOutdated
```

The main map keeps its shape. In place of the ADR list, the type's section holds one line:

```text
## Decision

- [Decision map](decisions/llms.txt): Listed in its own map.
```

The line holds no count, so the main map does not change each time `done` adds an ADR. The ADR map has the same header
and one line per ADR, with links relative to its own folder.

- `docs index` writes every map and prints each path.
- `check` reports one `index` warning per stale or missing map: "decisions/llms.txt is out of date; run
  `good-vibes docs index`". As today, a missing main map means the project opted out, and nothing is reported. An own
  map that is missing while the main map exists is reported, because the main map links it.
- `docs index` deletes nothing. A map left behind after a project turns `own_map` off is harmless and unlinked.
- `NavJSON` does not change. A site nav still lists every type.
- The final reviewer keeps calling `scan.LLMSTxt`, so its `DocsMap` drops 81 ADR lines with no code change in
  `orchestrate`. Its prompt already says ADRs are history and never to edit them.

### Where the principles are written

`docs/concepts/living-docs.md` gains a `## Principles` section near the top: the five principles in a short table, one
row each, with a "code checks" and a "you judge" column. The `docs` skill states the same five in a few lines and adds
what to do on each finding. Both copies of the skill, `.agents/skills/docs/SKILL.md` and
`internal/templates/files/skills/docs/SKILL.md`, change together with the golden file.

| Principle | Code checks | You judge |
|---|---|---|
| Explain what code cannot | `budget-lines`, `budget-spans` | Is this paragraph a concept or a retelling? |
| Generate what can be | `hand-table`, generated drift | Which other facts are mechanical? |
| Little code, tested code | `budget-fences`; tests come with `tested-examples` | Does this example earn its place? |
| Stay true | `names-path`, vocab names, generated drift, final reviewer | Does the prose still match the code? |
| Easy to find | `summary`, the ADR map, `docs get glossary#<Term>` | Does the title and summary say what a reader searches for? |

### Rejected

- **Budget overrides in `good-vibes.toml`.** One list of all exemptions is easy to scan, but a path key drifts on a
  rename, and the reviewer of a doc change never sees it.
- **Budgets on by default in the phase that adds them.** That phase edits `config.md`, which is over 600 lines, so the
  repo would go red mid-change. The mechanism lands with zero defaults; the numbers land with the overrides.
- **Override `change-lifecycle`.** Its examples document the change-folder files, which have no reference doc. Moving
  them gives them one, and the concept keeps the ideas.
- **Density per prose line.** It ignores fences, which hides the code-heavy docs the rule is for.
- **Requiring table names to be listed.** It would push the rule into `LintVocab` and out of fast lint, for no gain: an
  unlisted name already has its own finding.
- **One `budget` rule for lines, spans, and fences.** Separate rules let `tested-examples` add its fence checks beside
  `budget-fences` with no overlap: `budget-fences` says which languages a doc type may hold; a fence check says whether
  a fence of an allowed language runs.
- **An `## Optional` section in the main map for ADRs.** It keeps one file, but the final reviewer and every agent still
  read 81 history lines first.
- **A one-time script to fix old summaries.** `docs lint --fix` already exists, and a user project has the same broken
  ADRs.

## Verification

- `go test ./...`, `golangci-lint run ./...`, `go run ./cmd/good-vibes docs lint --all`, `docs generate --check`, and
  `docs names` pass, with the skill golden files updated.
- **Summary rule:** a fence summary, a `|` block summary, and a 241-rune summary each give one `summary` finding; a
  240-rune one does not; `summary_max = 0` turns the length check off; a changed doc errors and an existing one warns.
- **Summary fix:** `docs lint --fix` on an ADR whose summary is a Mermaid block rewrites only the `summary` key, from
  the Decision section's first sentence. Other keys, comments, and the body stay byte for byte. A Decision section whose
  first sentence is over the cap gets the title. A concept doc with a bad summary is reported and not touched. A second
  run changes nothing.
- **`done`:** a proposal whose Decision section opens with a diagram and a 300-character sentence gives an ADR whose
  summary is its title.
- **Lines:** a concept doc of 251 lines fails at 250; the same doc with a 40-line generated region inside passes.
- **Spans:** a 30-line doc with 59 spans passes at 60 (counted as 100 lines); 61 spans fails. A span inside a fence or a
  generated region does not count.
- **Fences:** a `toml` fence in a concept doc fails and names its line; an unlabeled fence counts as `text`; a `go`
  fence inside a generated region is skipped; uppercase `Mermaid` passes.
- **Diagrams:** with `diagram_sections = ["Overview"]` on `concept`, a concept doc with no `## Overview` gives a
  `section` finding, and one whose Overview has only a `text` fence gives a `diagram` finding. A high-level doc's
  findings and messages are unchanged.
- **Retired keys:** a doc with `sources:` or `last_verified:` fails to load with a `front-matter` finding naming the
  key; `docs lint --fix` no longer touches it; no `retired` rule remains.
- **Overrides:** an override with no reason fails; an override on a doc that fits its type fails as stale;
  `extra_fences: [toml]` lets one doc hold TOML; an unknown key under `budget` fails to load.
- **Config:** a negative `max_lines` or `max_spans_per_100_lines`, or a blank `allowed_fences` entry, fails `Load`.
  `config show --origin` lists the new keys, and the generated config key table holds a row for each.
- **Hand tables:** a hand table of four `config-keys` spans fails; the same table as a generated region passes; a table
  of two passes; a table mixing a command and a config key passes; a table in an excluded doc passes. `check --fast`
  reports it.
- **Maps:** with `own_map` on `decision`, `docs index` writes `docs/llms.txt` with no ADR lines and a link to
  `decisions/llms.txt`, and that file lists every ADR with links that resolve from its folder. Adding an ADR changes
  only the ADR map. `check` warns once per stale map and names it, and says nothing when the main map is missing.
- **Final reviewer:** the final reviewer prompt in a run test holds living docs and the map link, and no ADR entry.
- **This repo:** after the last phase, `docs lint --all` reports no `budget-*`, `summary`, `hand-table`, `diagram`, or
  `section` finding; `change-lifecycle` carries no override and no fence but Mermaid; every override names a reason a
  reviewer can check.

## Risks

- **Shared files with `doc-coverage`.** It adds a front matter field naming code paths. Both changes edit
  `docs.FrontMatter` in `internal/docs/doc.go`, the field table in `docs/reference/doc-front-matter.md`, `lintDoc` in
  `internal/docs/lint.go`, `docs/concepts/living-docs.md`, and the `docs` skill with its golden file. Its reviewer
  verdicts may also edit `internal/orchestrate/prompts/final-reviewer.md`, which phase 4 touches. These are additive
  edits to the same lists; whichever lands second rebases and keeps both.
- **Built on `tested-examples`.** This change waits for it through `depends_on` and reads its `markdown.Fences`. If its
  `Fence` shape changes before it lands, phase 2 follows the new shape. Its fence check config and `budget-fences` stay
  separate rules with separate config. Its generated regions sourced from Go Example tests emit `go` fences, which
  `budget-fences` skips because they sit inside a generated region. Both edit the living-docs concept and the `docs`
  skill.
- **`doc-review` reads the map.** Its design (designed, not built) feeds `docs/llms.txt` to proposal reviewers so they
  can spot overlap with ADRs. After phase 4 that map holds a link, not the ADRs. Its implementer should pass the ADR map
  too. The link in the main map makes the gap visible.
- **User projects go red on edit.** After an upgrade, every doc over the new defaults warns, and a doc someone edits
  errors. That is the point, but it lands as a surprise. The finding names the override, and `docs.types.<name>.*` keys
  set to `0` turn a budget off. The concept docs a user wrote under the old skill are the likely hits.
- **Crude limits annoy.** A good reference doc with many names can trip a line cap, and a concept doc that needs one
  YAML snippet trips the fence rule. The override costs one front matter block, and the stale check removes it once it
  is not needed.
- **Dropping retired keys breaks old docs on load.** A user project that never ran `docs lint --fix` gets a
  `front-matter` error on every doc that still has `sources` or `last_verified`, and the fix is to delete two lines by
  hand. PoC status allows the break; the error names the key, so the fix is obvious.
- **Summary repair rewrites ADRs.** Five files under `docs/decisions/` change. Only the `summary` key moves; the line
  editor tests pin that.
- **Two files named `llms.txt`.** Messages and `docs index` output print the path relative to the project root, so the
  two never blur.
- **Concept docs grow.** Each concept doc gains an Overview diagram, which costs lines against the 250 budget. A
  high-level diagram is short; `living-docs` and `implement-sessions` stay well under it.
- **No architecture amendment.** The change adds rules and a second map inside `docs` and leaves every module's
  responsibility and every invariant alone. If the implementer finds the code map must change, stop and ask for an
  `amends: [architecture]` proposal edit. Glossary additions (**Doc budget**, **Budget override**, **ADR map**) are
  free.

## TODO

Effort: medium (adds several lint rules across config, markdown, and docs, splits the index that check and the final
reviewer read, and needs judgment on defaults and on which docs to trim versus override)

### Phase 1: Plain summaries

Effort: easy (one new lint rule, a line-based front matter edit that follows `FixRetired`, and a deletion)

- [x] Add the `summary` lint rule and `docs.lint.summary_max` (default 240, `0` turns the cap off) with config
      validation, the defaults row, and the regenerated config key table; update the lint rules list in
      `docs/reference/doc-front-matter.md`
- [x] Remove the retired keys: drop `sources` and `last_verified` from `docs.FrontMatter`, delete
      `internal/docs/retired.go`, the `Retired` field, the `retired` rule, and `FixRetired`, and confirm no doc or
      template carries either key; remove the retired-keys text from `docs/concepts/living-docs.md`,
      `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md`
- [x] Add `Scan.FixSummaries` as the only `docs lint --fix` action, on a line-based front matter editor in
      `internal/docs/frontedit.go`, give `decisionSummary` the title fallback, run `docs lint --fix` on this repo to
      repair the broken ADR summaries, and run `docs index`; update the `docs lint` help, `docs/reference/commands.md`,
      and `docs/reference/doc-front-matter.md`

### Phase 2: Type budgets

- [x] Add `max_lines`, `max_spans_per_100_lines`, and `allowed_fences` to `config.DocType` with validation and zero
      defaults, `markdown.WrittenLines`, and the `budget-lines`, `budget-spans`, and `budget-fences` rules reading
      `tested-examples`' `markdown.Fences`; update `docs/reference/config.md`, `docs/reference/doc-front-matter.md`, and
      the defaults key rows, and add **Doc budget** to `GLOSSARY.md`
- [x] Add the `budget` front matter override with `max_lines`, `max_spans_per_100_lines`, `extra_fences`, and a required
      `reason`, and the `budget-override` rule for a missing reason and a stale override; document the field in
      `docs/reference/doc-front-matter.md` and add **Budget override** to `GLOSSARY.md`
- [x] Add `diagram_sections` to `config.DocType` (empty by default), move the diagram loop out of `lintHighLevelDoc`
      into a shared `lintDiagrams`, and call it for doc types; document the key in `docs/reference/config.md` and
      `docs/reference/doc-front-matter.md`

### Phase 3: Tables that should be generated

Effort: easy (one rule over a new table parser, reusing the vocab pattern order)

- [x] Add `markdown.Tables` and the `hand-table` rule in `Scan.Lint`, using `compileVocabs` order, a three-row floor,
      and `docs.names.exclude`; describe it in `docs/concepts/living-docs.md` and the lint rules list in
      `docs/reference/doc-front-matter.md`

### Phase 4: Split the ADR map

- [x] Add `own_map` to `config.DocType` (default `true` on `decision`), `Scan.Maps`, the per-type map at
      `<type dir>/llms.txt`, the link line in the main map, `docs index` writing every map, and `Tree.StaleIndexes` with
      one `check` warning per stale map; regenerate `docs/llms.txt` and `docs/decisions/llms.txt`; update "The map" in
      `docs/concepts/living-docs.md`, `docs index` in `docs/reference/commands.md`, `docs/reference/config.md`, and the
      map step in the `docs` skill (both copies and the golden file), and add **ADR map** to `GLOSSARY.md`
- [x] Prove the final reviewer's `DocsMap` holds no ADR entry with a run test, and add the line to
      `internal/orchestrate/prompts/final-reviewer.md` that an added or raised budget override is a `[Docs]` finding
      unless its reason holds; update "Doc impact" in `docs/concepts/living-docs.md`

### Phase 5: Principles and default budgets

Effort: easy (writes prose and diagrams, sets numbers the design fixes, and moves examples between known docs)

- [x] Write the five principles, each split into what code checks and what the writer judges, in a `## Principles`
      section of `docs/concepts/living-docs.md` and in the `docs` skill (both copies and the golden file), with the
      skill's concept-diagram rule reworded to name the `diagram` finding
- [x] Move `docs/concepts/change-lifecycle.md`'s YAML and Markdown examples, with the field and grammar detail they
      show, into a new `docs/reference/change-files.md` (proposal front matter fields and the TODO, `Parallel:`, and
      `Effort:` grammar), link it from the concept, and run `docs index`; move the marker example out of
      `docs/concepts/living-docs.md` into `docs/reference/doc-front-matter.md`
- [x] Set the default budgets and `diagram_sections = ["Overview"]` on `concept` from the design's table in
      `internal/config/defaults.toml`; write an `## Overview` with a high-level Mermaid diagram into `change-lifecycle`,
      `implement-sessions`, `living-docs`, and `orchestrated-runs`; add budget overrides with reasons to
      `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, and `docs/reference/config.md`, or trim one under
      its limit; confirm `docs lint --all` reports no `budget-*`, `diagram`, or `section` finding; update the defaults
      in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
