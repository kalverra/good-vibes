# Design: Check links into another doc's headings

## Key decisions

**Approach:** One new `docs lint` rule, `anchor`. For every relative link from a scanned doc to another repo Markdown
file that carries a `#fragment`, it slugs the target's headings the way `rumdl` MD051 does (GitHub style, case ignored)
and reports a fragment that matches none. A living doc's finding uses the normal changed or existing lint level; a
decision doc's finding is always a warning. Ruled out: waiting for `rumdl` to check other files (MD051 is per-file by
design), a rename helper that rewrites links (a removed heading has nothing to point at), and a config key to tune the
rule (the existing `off`, `warn`, and `error` levels already cover it).

**Touches:** `internal/markdown` gains a heading-slug function and an anchor set per body. `internal/docs` gains the
rule, its registry entry, and a scan-level pass. The generated lint-rule list in `docs/reference/doc-front-matter.md`
picks up the entry. Unchanged: `rumdl` config, link parsing in `markdown.Links`, every other lint rule, and all ADR
files.

**Done when:** `good-vibes docs lint --all` on this repo reports no `anchor` finding across its 55 cross-file anchor
links. Renaming a glossary heading in a scratch copy makes each living doc that links it fail with the link, the target,
and the missing anchor named, and makes an ADR that links it warn.

## Context

Lint runs over a `docs.Scan`: every doc under the docs root plus each configured high-level doc (`README.md`,
`ARCHITECTURE.md`, `GLOSSARY.md`). Each `*Doc` carries `Rel` (project-relative), `Body` (front matter stripped), and
`Meta.Type`. `Scan.Lint` runs per-doc rules through `lintDoc` with an `add` closure at the doc's level (`severityFor`:
`docs.lint.changed` for touched paths, `docs.lint.existing` otherwise, defaulting to error and warn), and an `addAt`
closure for fixed-severity findings. Cross-doc rules such as `lintCoversOverlap` run after the loop as `Scan` methods.
`IsADR(doc)` tells decision docs apart, and the `related` rule already exempts them.

Link parsing already exists but lint does not use it yet: `markdown.Links(body)` returns destination spans for inline
links and reference definitions, skipping code spans, fences, HTML comments, and generated regions. Only
`docs/relocate.go` calls it, together with `relativeDestination` (no scheme, not `/`, not a bare `#`) and
`splitLinkSuffix` (path and `#`/`?` suffix). `markdown.ParseHeading` reads ATX headings, and `Sections` and `Title` show
the fence-skipping loop the anchor reader should copy.

`rumdl` MD051 runs with its defaults: `anchor-style = "github"` and `ignore-case = true`. It checks only same-file
fragments; MD057 checks that a link's target file exists.

`docs.LintRules` is the registry `tools/docgen` renders into the reference, so a new rule needs a row there and a
regenerated region.

```mermaid
flowchart LR
  SCAN[docs.Scan: docs tree + high-level docs] --> LINT[Scan.Lint]
  LINT --> PER[lintDoc per doc: add at doc level]
  LINT --> CROSS[scan passes: covers overlap, root docs, area sizes, ADR folders]
  LINKS[markdown.Links] --> RELOC[docs relocate only]
  RUMDL[rumdl MD051: same-file anchors] -.-> GAP[cross-file fragments unchecked]
```

## Approach

### Slugs and anchors in `internal/markdown`

A new file `internal/markdown/anchors.go`:

```go
// Slug returns the GitHub heading anchor for heading text, matching rumdl's
// MD051 github style.
func Slug(text string) string

// Anchors returns the anchors of every ATX heading outside fences, in order,
// with GitHub's -1, -2 suffix on repeats.
func Anchors(body string) []string
```

`Slug` rules, in order:

1. Strip inline markup to its text: code span backticks, `*` and `_` emphasis runs at word edges, link `[text](url)` to
   `text`, and inline HTML tags.
2. Lowercase (Unicode-aware).
3. Drop every rune that is not a letter, digit, space, hyphen, or underscore. Letters and digits include non-ASCII.
4. Replace each space with `-`. Do not collapse repeats: GitHub keeps `a--b` for `a - b`.

`Anchors` walks lines with the same fence toggle as `Sections`, reads headings with `ParseHeading`, strips a closing `#`
run, and counts repeats in a map so the second `## Usage` yields `usage-1`. Setext headings are out of scope: the repo's
`rumdl` config enforces ATX.

The table tests pin these against MD051's behavior, with cases taken from real headings in this repo: `Ship recipe`,
`` `good-vibes consult` ``, `Close-out`, `Pre-check`, `Cost & Stats`, a heading with an emoji, a repeated heading, and a
heading inside a fence that must not count.

### The `anchor` rule in `internal/docs`

A new file `internal/docs/anchors.go` with a scan-level pass, called from `Scan.Lint` after `lintADRFolders`:

```go
func (s Scan) lintAnchors(cfg config.DocsConfig, opts LintOptions) []Finding
```

```mermaid
flowchart TD
  DOC[each scanned doc] --> LV{severityFor doc}
  LV -->|off| SKIP[skip doc]
  LV --> LINKS[markdown.Links on Body]
  LINKS --> REL{relative, has fragment,<br/>path not empty, ends .md?}
  REL -->|no| NEXT[skip link]
  REL -->|yes| RESOLVE[target = path.Clean of dir of doc.Rel joined with link path]
  RESOLVE --> INSIDE{inside project root<br/>and file exists?}
  INSIDE -->|no| NEXT
  INSIDE -->|yes| CACHE[anchor set for target:<br/>scanned doc Body, else file read with front matter stripped;<br/>cached by target Rel]
  CACHE --> MATCH{fragment, URL-decoded,<br/>matches an anchor ignoring case?}
  MATCH -->|yes| NEXT
  MATCH -->|no| FIND[finding: anchor]
  FIND -->|IsADR doc| WARN[warn]
  FIND -->|living doc| LEVEL[doc's lint level]
```

Resolution rules:

- Skip a bare `#fragment` (MD051 owns it), a link with a scheme or a leading `/`, a fragment-less link, and a target
  that is not `.md`.
- Skip a target outside the project root or missing on disk. MD057 owns missing files, and one finding per break is
  enough.
- Look the target up in the scan by `Rel` first so its front matter is already stripped. A target outside the scan, such
  as `AGENTS.md` or a file under `changes/`, is read from disk once and its front matter dropped with the same splitter
  `docs` already uses to load a doc.
- Decode the fragment with `url.PathUnescape`, falling back to the raw text, and compare case-insensitively, matching
  MD051's `ignore-case = true`.
- A link to the linking doc's own file (`GLOSSARY.md#turn` from inside `GLOSSARY.md`) is still checked: it is a
  cross-file form even when the file is the same.

The finding message names all three parts, for example:
`link "../../GLOSSARY.md#lane-recorder": GLOSSARY.md has no heading with anchor "lane-recorder"`. The printer adds the
doc's path and line context the way other rules do. Each finding carries the linking doc's `Path` and `Rel`.

Severity: `IsADR(doc)` findings use `SeverityWarn`, so history never fails lint. Living-doc findings use
`severityFor(doc.Rel, cfg.Lint, opts.Changed)`, the same level every per-doc rule uses.

Registry: add
`{"anchor", "a link into another Markdown file's heading names an anchor that heading produces (GitHub style, case ignored); always a warning in decision docs"}`
to `LintRules` right after `related`, then let `good-vibes fix` regenerate the reference list.

Trade-off: scanning on every lint reads each linked file at most once per run, and this repo links about a dozen
distinct targets, so cost stays small. A per-doc rule inside `lintDoc` would need the cache threaded through its already
long parameter list, so a scan pass is simpler.

## Verification

- **Slug parity with `rumdl`:** for each table case in `Slug` tests, a same-file link to the expected anchor passes
  `rumdl check` and a link to a near miss fails. Run this once by hand while writing the cases, and record the cases in
  the test.
- **Real repo:** `good-vibes docs lint --all` reports no `anchor` finding. Separately, a test-only count of links
  `lintAnchors` resolved on this repo's tree confirms it saw the cross-file links (about 55, 49 in living docs) rather
  than skipping them all.
- **Renamed heading:** a fixture tree with a glossary, a concept doc, and an ADR that each link `GLOSSARY.md#turn`.
  Renaming `## Turn` to `## Agent turn` gives one error on the concept doc when it is in `opts.Changed`, one warning
  when it is not, and one warning on the ADR.
- **Skips:** fixture links to an external URL, a bare `#x`, a missing file, a `.txt` file, a path that climbs outside
  the root, and a fragment inside a code span or fence produce no `anchor` finding.
- **Repeats and decoding:** `#usage-1` resolves to a second `## Usage`; `#cost--stats` and a percent-encoded fragment
  resolve; `#Turn` matches `## Turn`.
- **Unscanned target:** a link to `AGENTS.md#agents` resolves against a file outside the scan.
- **Standard:** `go test ./...`, `good-vibes fix`, `good-vibes check`, and `good-vibes docs lint --all` pass.

## Risks

- **Slug mismatch with GitHub or `rumdl`.** A missed rule flags good links or misses broken ones. Table tests built from
  real headings, plus the repo-wide run, catch the common cases. A false positive shows up as a lint error on a changed
  doc, which is loud and easy to report.
- **A false positive blocks a change in a consuming repo.** The rule follows `docs.lint.changed`, so a repo can set the
  level to `warn`. The finding names the anchor, so a person can confirm it by hand.
- **Inline HTML anchors (`<a id="x">`).** They are not headings, so a link to one is reported. The proposal accepts
  this; the fix is to link the file without the fragment or add a heading.
- **Large repos.** Reading every linked target is bounded by distinct targets, and the cache keeps it to one read each.

## TODO

### Phase 1: Heading anchors in markdown

Complexity: medium (GitHub slug rules have edge cases in punctuation, Unicode, markup, and repeats that must match
`rumdl` exactly)

Risk: low (a new pure function with table tests; nothing calls it until phase 2)

- [x] Add `markdown.Slug` and `markdown.Anchors` in `internal/markdown/anchors.go`, following the slug rules and fence
  handling in the design, with table tests built from this repo's real headings, repeats, a fenced heading, and the
  `rumdl` parity cases.

### Phase 2: The anchor lint rule

Complexity: medium (resolves links across files with a cache, a decision-doc severity exception, and several skip cases)

Risk: low (lint reads docs only; fixture tests and a clean run over this repo's 55 links cover it, and a false positive
fails loudly)

- [x] Add `Scan.lintAnchors` in `internal/docs/anchors.go` and call it from `Scan.Lint`, with the resolution, skip,
  decode, and severity rules from the design. Add the `anchor` row to `LintRules` after `related` and run
  `good-vibes fix` to regenerate the reference list. Cover the renamed-heading, skip, repeat, decode, and
  unscanned-target fixtures in tests, and confirm `good-vibes docs lint --all` on this repo reports no `anchor`
  finding.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
