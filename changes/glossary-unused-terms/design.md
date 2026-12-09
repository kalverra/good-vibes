# Design: Flag glossary terms no doc uses

## Key decisions

**Approach:** Two new lint warnings on any high-level doc with `guard = "entries"`. `entries-unused` flags a term that
no living doc names and no doc links to. `entries-length` flags a definition over a configured word cap. The same keep
test goes into the managed `AGENTS.md` block, the design, implement, docs, and docs-prune skills, and the glossary
template. The prune skill turns these findings into a proposal that amends the doc. We ruled out gating additions behind
an amendment, since that taxes every real term. We also ruled out flagging terms that match a code identifier: Run and
Phase are both domain words and Go types.

**Touches:** The docs lint (one per-doc rule, one tree-wide rule), the high-level doc config (one new key), the lint
rule list and generated config reference, the embedded templates and skills with their repo copies, and this repo's
living docs where a term needs naming. Unchanged: the guard (adding a term stays free), the existing `entries` rule,
lint levels for every other rule, and `GLOSSARY.md` itself. This change does not amend `glossary`.

**Done when:** On a fixture copy of this repo's pre-trim glossary, `docs lint` warns `entries-unused` on exactly the
twelve terms trim-high-level-docs cut. A definition over 60 words gets `entries-length`. Neither rule ever raises an
error. Every skill and the `AGENTS.md` block state the keep test in the same sentence. `good-vibes docs lint --all` on
this repo shows no `entries-unused` warnings.

## Context

This change runs after trim-high-level-docs and cross-file-anchors (`depends_on`). This repo's glossary is already at 87
terms with short definitions, and `markdown.Slug` from cross-file-anchors already turns a heading into its GitHub
anchor.

```mermaid
flowchart TD
  LINT["Scan.Lint (internal/docs/lint.go)"] --> PERDOC[lintDoc per doc]
  PERDOC --> HL["lintHighLevelDoc: sections, diagrams, prose cap"]
  HL -->|guard = entries| ENT["lintEntries: unique, defined"]
  LINT --> TREE["tree-wide: lintCoversOverlap, lintRootDocs, lintAreaSizes, lintADRFolders"]
  CFG["config.HighLevelDoc: path, template, sections, max_prose_lines, guard"] --> HL
  RULES["docs.LintRules"] --> REF[docs/reference generated rule list]
  DEF["internal/config/defaults.toml [docs.high_level.glossary]"] --> DOCGEN["tools/docgen: config reference"]
```

Facts the design builds on:

- `lintHighLevelDoc` runs per doc with an `add(rule, message)` closure at the doc's level from `severityFor`. Rules that
  need the whole tree are `Scan` methods appended at the end of `Scan.Lint`, and each sets its own severity, as
  `lintCoversOverlap` does.
- `Entries(body)` returns each `##` term with its definition collapsed to one line. The `_Avoid:_` line is part of
  `Body`.
- `markdown.Links(body)` returns link destination spans with code, fences, comments, and generated regions masked.
  `markdown.WrittenOutsideGenerated` and the same masking let a rule skip generated regions.
- `Doc.Meta.Generated` marks a fully generated doc; `IsADR(doc)` marks decision docs. High-level docs, including
  `README.md`, are in the scan.
- `config.HighLevelDoc` holds `MaxProseLines`. `Validate` rejects a negative one. The per-doc keys are listed by hand
  inside `defaults.toml`'s `docgen:keys` block, which `tools/docgen` renders into `docs/reference/config.md`.
- Embedded skills live in `internal/templates/files/skills/<name>/SKILL.md`. The `AGENTS.md` block template is
  `internal/templates/files/agents.md`. The repo copies (`.agents/skills/gv-*`, the `AGENTS.md` block) are managed
  copies. `good-vibes check` flags a copy that differs from the binary, and `good-vibes update` rewrites it.

## Approach

### Config

Add `MaxEntryWords int` with TOML key `max_entry_words` to `config.HighLevelDoc`. It caps the words in one entry's
definition, not counting the `_Avoid:_` line. `0` means no cap. Lint reads it only when `guard = "entries"`. `Validate`
rejects a negative value with the `max_prose_lines` message pattern. Defaults: `max_entry_words = 60` under
`[docs.high_level.glossary]`, and `0` under architecture and readme. Add a row to the `docgen:keys` block beside
`max_prose_lines`:

| Key | Default | Description |
| --- | --- | --- |
| `docs.high_level.<name>.max_entry_words` | per doc | Words one term's definition may hold, not counting its `_Avoid:_` line, when `guard = "entries"`; `0` means no cap |

### Rules

```mermaid
flowchart TD
  LINT[Scan.Lint] --> HL[lintHighLevelDoc]
  HL -->|guard = entries| ENT[lintEntries: unique, defined]
  HL -->|guard = entries and max_entry_words > 0| LEN["entries-length: one warning per long term"]:::new
  LINT --> UNUSED["Scan.lintEntriesUnused"]:::new
  UNUSED --> SRC[for each entries-guarded doc in the scan]
  SRC --> TEXT["use text: bodies of non-ADR, non-generated docs,<br/>generated regions masked, the doc itself excluded"]
  SRC --> LINKS["anchor links: every doc, ADRs included,<br/>whose destination resolves to the doc with a term's slug"]
  TEXT --> MATCH{term named or linked?}
  LINKS --> MATCH
  MATCH -->|no| WARN["entries-unused warning on the doc"]
  classDef new stroke-width:3px
```

**`entries-length`** runs in `lintHighLevelDoc` beside `lintEntries`. For each entry, cut `Body` at the first `_Avoid:_`
and count `strings.Fields`. Over the cap, it reports `term "Hold" has 108 words, max 60` at `SeverityWarn` through
`addAt`. When the doc's level is off, the rule is skipped, as every per-doc rule is.

**`entries-unused`** is a `Scan` method appended in `Scan.Lint`, because it reads every doc. For each doc whose type
names a high-level config with `guard = "entries"` and a path:

1. **Use text.** Concatenate the bodies of every doc that is not an ADR, not `Meta.Generated`, and not the entries doc
   itself. Mask generated regions, HTML comments, and fenced code. Inline code spans stay, since `` `good-vibes fix` ``
   names Fix.
2. **Term match.** A term is named when its heading text appears case-insensitively in the use text with no letter or
   digit just before or after it. Inside the term, a hyphen and a space match each other, and the last word may take an
   `s` or `es` suffix. So `Close-out` matches "close out", and `Phase` matches "phases". Build one regexp per term with
   `regexp.QuoteMeta` on each word.
3. **Anchor links.** A term is also used when any doc in the scan, ADRs included, has a link whose path resolves
   relative to that doc to the entries doc and whose fragment equals the term's heading slug. Use `markdown.Slug` from
   cross-file-anchors, so both rules read an anchor the same way; do not write a second slug function.
4. Report each unused term once, on the entries doc, at `SeverityWarn` (skipped when the doc's level is off):
   `term "Turn guard" is not named in any living doc or linked from any doc; name it where readers meet it, or remove it in a change that amends glossary`.
   The amend name is the high-level config name.

Skills are not docs, so they do not count as use. A term only a skill mentions is a word no reader sees in the docs, and
it belongs in the doc that skill's output feeds.

Add both rules to `docs.LintRules` after `entries`, then regenerate the reference:

- `entries-unused`: "a term in a `guard = \"entries\"` doc is named in some non-ADR, non-generated doc or linked by its
  anchor from any doc; always a warning"
- `entries-length`: "a term's definition, not counting its `_Avoid:_` line, stays within `max_entry_words`; always a
  warning"

Rejected: running `entries-unused` per doc with a pre-built index passed through `lintDoc`. That widens a signature
every rule shares for one rule's sake; a `Scan` method mirrors `lintCoversOverlap`.

### Keep test text

One sentence, word for word, in every place an agent decides to add a term:

> Add a glossary term only when a reader will meet the word in docs, command output, or config; a name that lives only
> in code belongs in a code comment.

| File (embedded, then `good-vibes update` refreshes the repo copy) | Edit |
| --- | --- |
| `internal/templates/files/agents.md` | Replace "Add a glossary term when you coin it." with the sentence |
| `internal/templates/files/skills/design/SKILL.md` | Rule "A new term goes in the glossary in the task that coins it" gains the sentence |
| `internal/templates/files/skills/implement/SKILL.md` | Step that says "When the work coins a domain term" gains the sentence |
| `internal/templates/files/skills/docs/SKILL.md` | Step 6 and the `GLOSSARY.md` rule replace "(not internal helper or struct names)" with the sentence and name the 60-word default cap |
| `internal/templates/files/skills/docs-prune/SKILL.md` | Step 8: read `entries-unused`, `entries-length`, and `prose` findings on high-level docs; when any exist, run `good-vibes propose <slug> --amends <doc> --no-prompt` and draft the Context from the finding counts instead of editing the doc |
| `internal/templates/files/glossary.md` | Guidance comment states the sentence and the word cap |

The same edits reach this repo's `.agents/skills/gv-*` and `AGENTS.md` block through `good-vibes update`, not by hand;
the `.claude/skills` symlinks follow the repo skills, and this repo has no `CLAUDE.md`. The embedded glossary template
only affects new repos; this repo's `GLOSSARY.md` is untouched.

### This repo's warnings

After Phase 1, run `good-vibes docs lint --all` and read every `entries-unused` warning. Each term names something a
person sees. Name it in the living doc that covers that output: for example, `Upgrade notice` in
`docs/guides/install.md`'s Upgrade section, and `Unfilled section` where `docs/concepts/change-lifecycle.md` describes
the `unfilled` error. Use the term as a plain word in a sentence that already describes it, not a new paragraph. If a
term has no reader at all, leave the warning, list it in the handoff for a future glossary change, and do not edit
`GLOSSARY.md`.

## Verification

- **Length rule:** a fixture glossary with one 61-word definition plus an `_Avoid:_` line warns once; the same at 60
  words does not; `max_entry_words = 0` turns it off; an architecture doc (`guard = "file"`) with long paragraphs never
  gets it.
- **Unused rule, matching:** table tests on the matcher cover case, hyphen versus space (`Close-out` / "close out"),
  plural (`Phase` / "phases"), word boundaries (`Run` does not match "runner" or "rerun"), a term only in a fenced block
  or HTML comment (unused), a term only in a generated region (unused), a term only in an ADR (unused), and a term only
  in a `generated: true` doc (unused).
- **Unused rule, links:** a term linked only from an ADR by `GLOSSARY.md#lane-recorder` counts as used; a link to a
  different file with the same fragment does not.
- **Real-world fixture:** a test copies this repo's pre-trim `GLOSSARY.md` from git history into a testdata tree with
  the living docs it needs, or an integration check runs against the commit before the trim lands, and expects exactly
  the twelve cut terms. If assembling the fixture is too heavy, run the rule against the pre-trim commit by hand and
  record the twelve names in the handoff.
- **Severity:** neither rule produces an error with `docs.lint.changed = "error"`; both disappear with the doc's level
  `off`.
- **Config:** a negative `max_entry_words` fails `Validate` with the key in the message; the generated config reference
  shows the new row after `good-vibes docs generate`.
- **Managed copies:** after `good-vibes update`, `good-vibes check` reports no differing managed copy, and `rg` finds
  the keep sentence in each file in the table.
- **Repo:** `good-vibes docs lint --all` shows no `entries-unused` warning, or only those listed in the Phase 3 handoff.
- **Standard:** `good-vibes fix`, `good-vibes check`, lint, and `go test ./...` pass.

## Risks

- **The matcher misses a spelling**, such as an irregular plural or a term split across a line break. The term gets a
  false warning, which is noise, not a failure. Collapsing whitespace in the use text before matching handles the line
  break; irregular plurals get a sentence in the docs skill saying to name the term as written.
- **Short common terms always match.** Run, Fix, Step, and Gate appear everywhere, so the rule can never flag them even
  if the glossary entry is useless. That is the intended trade: the rule catches code-only names, and review judges the
  rest.
- **The slug drifts from GitHub's.** Avoided by reusing `markdown.Slug`; a second slug function in review is a finding.
- **Repo copies drift.** Editing `.agents/skills` by hand instead of running `good-vibes update` leaves the embedded
  copy unchanged; `check` reports the difference.
- **Cost on large trees.** One regexp per term over the concatenated docs is linear in docs size times terms; for this
  repo (about 90 terms, a few hundred KB) it is milliseconds. Building the use text once per scan keeps it so.

## TODO

### Phase 1: Add the glossary lint rules

Complexity: medium (the term matcher and anchor resolution must agree with how people write terms and links across the
whole tree, and the rule must hook into lint's per-doc and tree-wide paths without changing other rules' levels)

Risk: low (both rules only warn, table tests pin matching and severity, and a bad match shows up as a visible warning,
not a failed build)

- [x] Add `max_entry_words` to the high-level doc config (default 60 for the glossary, 0 elsewhere, negative rejected),
  its `docgen:keys` row, and the `entries-length` rule in `lintHighLevelDoc` as a warning that skips the `_Avoid:_`
  line. List the rule in `docs.LintRules`, regenerate the config and rule reference, and add tests for the cap, the
  zero value, and file-guarded docs.
- [x] Add the `entries-unused` tree-wide rule as a `Scan` method: build the use text from non-ADR, non-generated docs
      with generated regions, comments, and fences masked; match terms case-insensitively with hyphen-space and plural
      tolerance; count anchor links from any doc, ADRs included; warn once per unused term on the entries doc. List it
      in `docs.LintRules` and cover the matcher, link, and severity cases from Verification in tests, including the
      pre-trim glossary yielding the twelve cut terms.

### Phase 2: Teach the keep test

Complexity: low (text edits to known template files with one fixed sentence, then a command that refreshes the repo
copies)

Risk: low (guidance text only; `check` flags any managed copy left out of sync)

- [x] Put the keep sentence in the `AGENTS.md` block template and the design, implement, and docs skills, and the
  sentence plus the 60-word cap in the glossary template's guidance comment. Rewrite docs-prune step 8 to read the
  `entries-unused`, `entries-length`, and `prose` findings and draft a proposal that amends the doc. Run
  `good-vibes update` so the repo's `.agents/skills`, `AGENTS.md`, and `CLAUDE.md` copies match, and confirm `check`
  reports no differing managed copy.

### Phase 3: Clear this repo's unused-term warnings

Complexity: low (find each flagged term's user-facing output and name it in the doc that already describes it)

Risk: low (prose edits to living docs only; no glossary edit, and lint shows the result directly)

- [x] Run `good-vibes docs lint --all`, and for each `entries-unused` warning name the term as a plain word in the
      living doc that covers what a person sees. Leave `GLOSSARY.md` untouched. List any term with no reader in the
      handoff for a later glossary change.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
