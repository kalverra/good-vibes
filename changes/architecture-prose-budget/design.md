# Design: Give the architecture doc a whole-doc prose budget

## Key decisions

**Approach:** Add `max_prose_words` to each `[docs.high_level.<name>]` table: a cap on prose words across the whole doc.
Lower the embedded architecture defaults to 12 prose lines a section and 700 prose words. Both caps report under the
existing `prose` rule. Prose means visible text: not front matter, headings, code fences, HTML comments, generated
regions, or indented code. The line cap applies to each heading's own text, up to the next heading of any level, rather
than to a whole `##` section with its subsections. Ruled out: only lowering the line cap (many short sections still add
up, and a tight cap pushes writers to split sections instead of cutting), and a total written-line cap like doc types
use (it counts diagrams, so writers would trade a diagram for prose).

**Touches:** high-level doc config and its validation, the high-level lint pass, the Markdown prose counter, the
embedded defaults and the commented config example, the architecture template's guidance comment, the lint rule list,
and the generated config and front-matter references. Unchanged: the glossary and README caps (both stay `0`), doc-type
budgets, the guard, and every other lint rule.

**Done when:** A temp repo whose `ARCHITECTURE.md` has 701 prose words gets one `prose` finding naming 701 and 700. A
section with 13 prose lines gets one naming 13 and 12. Raising either key in `good-vibes.toml` clears its finding. This
repo's trimmed `ARCHITECTURE.md` passes with its configured 10 lines and the default 700 words. A fresh
`good-vibes init` doc passes.

## Context

```mermaid
flowchart LR
  CFG[config.HighLevelDoc: MaxProseLines] --> LINT[docs lint: high-level pass]
  LINT -->|each ## section, via SectionBody| PL[markdown.ProseLines]
  PL -->|non-blank lines outside fences| FIND[prose finding]
  DEF[defaults.toml: architecture 25, glossary 0, readme 0] --> CFG
  EX[defaults.toml commented example: architecture 10] --> REF[docs/reference/config.md, generated]
  ROW[defaults.toml docgen:keys row] --> REF
  RULES[docs.LintRules: prose entry] --> FMREF[front-matter reference, generated]
```

- `config.HighLevelDoc` (`internal/config/config.go`) holds `MaxProseLines`. `validateHighLevelDocs` rejects a negative
  value.
- The high-level lint pass (`internal/docs/lint.go`, near the `MaxProseLines > 0` branch) loops over
  `markdown.Sections`, which returns `##` headings only, and counts each section body with `markdown.ProseLines`.
- **The count today is broader than prose.** `SectionBody` runs to the next heading of the same or higher level, so a
  `##` section includes its `###` subsections. `ProseLines` counts every non-blank line outside fences, including `###`
  heading lines and HTML comment lines. This repo's Code map counts 25 lines and Cross-cutting concerns 23, both near
  the 25 cap, mostly from subsection headings and per-subsection prose. The proposal's "11 of 25" measured each `###`
  subsection on its own. This design makes the rule count the way the proposal measured.
- `internal/markdown/visible.go` already has the right filter: `visibleLines` drops fences, generated regions, and HTML
  comments, and tables and lists already use it. Indented code is handled there as well.
- `internal/config/defaults.toml` has three places to edit: the live `[docs.high_level.architecture]` table
  (`max_prose_lines = 25`), the commented example block (says `max_prose_lines = 10`, already out of step with the live
  25), and the `docgen:keys` rows. `tools/docgen` renders the commented example and the key rows into
  `docs/reference/config.md`. `docs.LintRules` renders into the front-matter reference, and `internal/docs/docgen.go`
  holds the prose text around both. `good-vibes fix` regenerates them, so no task edits a generated file by hand.
- `trim-high-level-docs` depends on this change: it needs the per-heading count to meet its 10-line cap. Until it lands,
  this repo's unchanged 907-word `ARCHITECTURE.md` draws a word-cap warning at the existing-doc lint level, not an
  error. Its `good-vibes.toml` override of 25 lines still applies.

## Approach

### Counting

```mermaid
flowchart TD
  BODY[doc body without front matter] --> VIS[visibleLines: drop fences, comments, generated regions, indented code]
  VIS --> SPLIT[split at every heading line, any level]
  SPLIT --> SEC[ProseSection: heading text, lines, words]
  SEC -->|lines over max_prose_lines| F1["prose: section 'X' has N prose lines, max M"]
  SEC --> SUM[sum words across every section, including text before the first heading]
  SUM -->|over max_prose_words| F2["prose: doc has N prose words, max M"]
```

Add one exported function to `internal/markdown`, next to `visibleLines`:

```go
// ProseSection is the visible prose under one heading, up to the next heading
// of any level. Heading lines, fences, HTML comments, generated regions, and
// indented code do not count.
type ProseSection struct {
	Heading string // "" for text before the first heading
	Lines   int    // non-blank visible lines
	Words   int    // strings.Fields over the visible text
}

func ProseSections(body string) []ProseSection
```

- **Headings do not count.** They are the map's labels, and counting them penalizes splitting a concern into its own
  subsection, the shape the template asks for.
- **HTML comments do not count.** The template's guidance comments are not prose a reader sees, and a fresh doc must not
  start with part of its budget spent.
- **Words** are whitespace-separated tokens of the visible text, so a code span or link counts as its tokens.
  Predictable beats precise here, and the cap has wide room.
- **The line cap applies per heading, any level.** A `###` concern is the section a writer edits, and the word cap now
  covers the total that a `##` with many subsections used to stand in for.

`ProseLines` stays as is if anything else needs it. Its only caller is the high-level lint pass, so the implementer
deletes it when that caller moves to `ProseSections`.

### Config and lint

- `config.HighLevelDoc` gains
  `MaxProseWords int \`toml:"max_prose_words"\``, with a doc comment matching `MaxProseLines`. `validateHighLevelDocs` rejects a negative value with `docs.high_level.<name>.max_prose_words
  must not be negative`.
- The high-level lint pass calls `ProseSections` once. Each section over `MaxProseLines` (when above 0) adds
  `section "<heading>" has N prose lines, max M`; the unnamed leading section reads `text before the first heading`. A
  total over `MaxProseWords` (when above 0) adds one `doc has N prose words, max M`. Both use rule `prose`, so levels
  and output stay as they are.
- `docs.LintRules`' `prose` description becomes: "no high-level doc section exceeds `max_prose_lines` visible prose
  lines, and the doc stays within `max_prose_words` prose words; headings, fences, HTML comments, and generated regions
  do not count."

### Defaults, template, and references

| Place | Edit |
| --- | --- |
| Live `[docs.high_level.architecture]` in `defaults.toml` | `max_prose_lines = 12`, add `max_prose_words = 700`, and rewrite the comment above to say why: a map, not an essay |
| Live glossary and readme tables | add `max_prose_words = 0` |
| Comment above the high-level tables (`caps non-blank lines ...`) | describe both caps and what prose excludes |
| Commented example block | architecture `max_prose_lines = 12`, `max_prose_words = 700` with a one-line comment; glossary and readme `max_prose_words = 0` |
| `docgen:keys` rows | reword the `max_prose_lines` row to "visible prose lines under one heading"; add a `max_prose_words` row |
| `internal/docs/docgen.go` high-level text | name both caps where it names `max_prose_lines` |
| `internal/templates/files/architecture.md` top comment | add: "Prose stays under 12 lines a section and 700 words in all; raise the caps in config only with a reason." |

No `good-vibes update` migration. A repo that already set its own values keeps them, and a repo on the defaults gets the
new caps. Its next architecture edit fails lint only if the doc is over, and the change's `breaking` note gives the two
fixes. The `.agents/skills/` copies are unaffected, because no skill text changes.

### Rejected

- **A separate `prose-words` rule name.** It adds a rule to document for the same concern, and a person fixes both the
  same way.
- **Keeping the per-`##` line count.** At 12 lines, a `##` with five `###` concerns would have seven lines left for all
  five, which pushes concerns into unlabeled prose or forces the cap up.

## Verification

- **Counter table tests** for `ProseSections`: headings at levels 1–4, fenced code, a comment spanning lines, a comment
  sharing a line with text, a generated region, indented code, text before the first heading, and an empty doc.
- **Lint tests** on fixture docs: 701 words gives one finding with both numbers, and 700 gives none. A 13-line `###`
  section gives one finding naming it. A `##` whose subsections each stay under the cap gives none.
  `max_prose_words = 0` turns the word cap off. A negative value fails config load with the key name.
- **Template:** a `good-vibes init` temp repo's `ARCHITECTURE.md` passes `docs lint` with no `prose` finding.
- **This repo:** after the trim lands, `good-vibes docs lint --all` reports no `prose` finding on `ARCHITECTURE.md`.
- **Generated references:** after `good-vibes fix`, `docs/reference/config.md` lists `max_prose_words` with its default
  in the example, and the front-matter reference's `prose` row matches `LintRules`.
- **Standard:** `good-vibes fix`, `good-vibes check`, and `go test ./...` pass.

## Risks

- **The new count changes existing results.** Dropping headings and comments loosens the line count, and counting per
  heading moves where a finding lands. A repo with a custom low `max_prose_lines` could see a finding move or vanish.
  The lint tests pin the new behavior, and the breaking note covers the tighter defaults.
- **Word counting disagrees with a reader's sense of length.** Code spans and links count by token. The 700 cap leaves
  about 150 words of room over this repo's trimmed doc, and a finding prints the number, so a person can tell how far
  over it is.
- **The commented example drifts again.** It already said 10 against a live 25. The config docgen check only renders it,
  so the task edits both places together and the review compares them.
- **The trim lands first under the old count.** `trim-high-level-docs` sets this repo's cap to 10 while the rule still
  counts subsection headings and comments per `##`. Its Code map and Cross-cutting concerns sections may not fit 10
  under that count. If they don't, the trim's gate fails loudly and someone resolves it then.

## TODO

### Phase 1: Count visible prose per heading and cap total words

Complexity: medium (the counter must agree with the existing visible-text filter across fences, comments, and generated
regions, and the per-heading split changes where existing findings land)

Risk: low (lint-only behavior pinned by table tests; a miscount fails loudly as a finding with its numbers)

- [x] Add `markdown.ProseSections` beside `visibleLines`, counting visible lines and words under each heading of any
      level and excluding headings, fences, HTML comments, generated regions, and indented code. Move the high-level
      `prose` lint to it so `max_prose_lines` applies per heading, and delete `ProseLines` if nothing else calls it.
      Update the `prose` entry in `docs.LintRules` and the high-level text in `internal/docs/docgen.go`. Table tests
      cover the counter, and lint tests cover findings moving from `##` to per-heading.
- [x] Add `max_prose_words` to `config.HighLevelDoc` with negative-value validation, and report one `prose` finding when
  a doc's total visible words exceed it. Add the key to every live high-level table and the commented example in
  `defaults.toml` (architecture 700, glossary and readme 0), plus its `docgen:keys` row, and reword the
  `max_prose_lines` row. Tests cover the 700/701 boundary, `0` off, and the validation error.

### Phase 2: Lower the architecture defaults

Complexity: low (config values and one template comment, following the pattern Phase 1 set)

Risk: low (defaults change lint results only; a fresh-init test and this repo's lint prove the new numbers fit)

- [x] Set the embedded architecture default to `max_prose_lines = 12` and `max_prose_words = 700` in the live table and
      the commented example, with a comment saying the doc is a map. Add the two caps to the guidance comment at the top
      of `internal/templates/files/architecture.md`. Add a test that a freshly initialized repo's architecture doc
      passes `docs lint` with no `prose` finding. Run `good-vibes fix` so the generated references pick up the new
      defaults, and confirm this repo's `ARCHITECTURE.md` passes.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
