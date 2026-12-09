# Phase 1: Phase 1: Heading anchors in markdown

## Done

### Task 1: Add `markdown.Slug` and `markdown.Anchors` in `internal/markdown/anchors.go`, following…

- Added `internal/markdown/anchors.go` with `Slug` (inline markup reduced to its text, lowercase, GitHub rune filter,
  space to hyphen without collapsing, intraword underscore kept) and `Anchors` (ATX headings outside fences, closing
  hash run stripped, `-1`/`-2` suffix on repeats, empty slugs dropped).
- Added `internal/markdown/anchors_test.go` with a `Slug` table built from this repo's real headings (`Ship recipe`,
  `` `good-vibes consult` ``, `Close-out`, `Pre-check`, `Cost & Stats`, `2. Run a change (no `init` required)`,
  non-ASCII text) and an `Anchors` table covering order, repeats, both fence styles, closing hashes, an emoji-only
  heading, and setext headings.

## Deviations

### Task 1

- Ran a one-off parity helper over the whole repo instead of only the table cases: every anchor computed for all 2,018
  headings in 237 Markdown files was accepted by `rumdl check`, and near misses for each table case were rejected with
  the expected MD051 hint. The helper was deleted; the table tests are what remain, as the design asks.
- `Anchors` numbers repeats with a per-base counter and does not avoid colliding with a heading that already claims the
  suffixed form. That is rumdl's behavior (verified: `Usage`, `Usage-1`, `Usage` yields `usage`, `usage-1`, `usage-1`),
  and matching the linter that owns same-file links matters more than GitHub's collision avoidance. A test pins it.
- No Unicode normalization (NFC). rumdl normalizes heading text before slugging, so a decomposed heading and a
  precomposed fragment disagree with our slugs. No scanned doc has a non-ASCII heading, and the design names no
  normalization step, so this is a known gap rather than a change of approach.

## Open issues

### Task 1

- Setext headings produce no anchor, by design. `rumdl` config forces ATX, so nothing in a compliant repo is missed.
- A heading whose whole text is an emoji produces no anchor at all (rumdl matches nothing for it either), so a link to
  it is still reported by the phase 2 rule.

## Next-phase notes

### Task 1

- `Anchors` expects a body without front matter. A target file read from disk must be split the way `docs` loads a doc,
  or the `# summary: ...` comment lines in a proposal template parse as level-one headings.
- Compare fragments case-insensitively at the lint layer; `Slug` already lowercases, so the rule only needs
  `strings.EqualFold`.

## Files touched

- `docs/decisions/docs/architecture-prose-budget.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/markdown/anchors.go`
- `internal/markdown/anchors_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix reused, lint 10.9s, markdown changed: docs/decisions/docs/architecture-prose-budget.md, docs/reference/config.md, docs/reference/doc-front-matter.md, test reused, tidy 0s, docs 300ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
