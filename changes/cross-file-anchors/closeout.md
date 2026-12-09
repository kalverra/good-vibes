# Close-out

## Overview

`good-vibes docs lint` now resolves a relative `file.md#fragment` link against the headings the target file actually
has. A new `anchor` rule runs as a scan pass, so a renamed or removed heading fails a living doc that links it and warns
in a decision doc. Slugs match `rumdl` MD051's GitHub style, including literal code-span content.

```mermaid
flowchart LR
  LINK["link: GLOSSARY.md#turn"] --> RULE[anchor rule in Scan.Lint]
  RULE --> PARSE{relative .md path<br/>with a fragment?}
  PARSE -->|no| SKIP[skip: MD051 or MD057 owns it]
  PARSE -->|yes| TARGET[target anchors:<br/>scan Body, else file read once<br/>and front matter stripped]
  TARGET --> SLUG[markdown.Slug / markdown.Anchors]
  SLUG --> MATCH{fragment matches,<br/>case ignored?}
  MATCH -->|yes| OK[no finding]
  MATCH -->|no| SEV{doc kind}
  SEV -->|decision doc| WARN[warn]
  SEV -->|living doc| LEVEL[changed / existing level]
```

## Consequences

- **Easier:** a cross-file anchor link that rots now fails `good-vibes check` and `docs lint` with the destination,
  target path, and missing anchor named, instead of surfacing only when a reader clicks.
- **Easier:** prune and trim changes can rely on deterministic lint rather than a hand-run `rg` over glossary links.
- **Easier:** `markdown.Anchors` and `markdown.Slug` are reusable by any future doc command that needs heading identity.
- **Easier:** a broken link in an ADR never blocks a change, so history can keep links that rotted.
- **Harder:** the slug rules must track `rumdl`'s GitHub style. An upstream change to MD051's anchor handling turns
  into a mismatch that either misses breaks or flags good links.
- **Harder:** a non-ASCII heading written in decomposed form disagrees with a precomposed fragment, because neither
  `Slug` nor the matcher normalizes Unicode. No scanned doc has such a heading today.
- **Revisit:** repeat numbering follows `rumdl` exactly, so `Usage`, `Usage-1`, `Usage` yields two `usage-1` anchors.
  GitHub avoids that collision; we chose parity with the linter that owns same-file links.

## Alternatives considered

- **Wait for `rumdl` to check cross-file anchors.** Its MD051 is per-file by design, and good-vibes would be shipping
  on a promise to change that. Rejected.
- **Rewrite links when a heading moves.** A rename helper fixes the common case, but a removed heading leaves nothing
  to rewrite to, and removed headings are what the prune changes actually hit. Rejected.
- **A config key to tune the rule.** The existing `off`, `warn`, and `error` levels already cover it, so a fourth knob
  would add surface without a use. Rejected.
- **A per-doc rule inside `lintDoc`.** It would need the target cache threaded through an already long parameter list;
  a `Scan` method keeps the cache local. Rejected.

## Implementation notes

- The design estimated 99 cross-file anchor links. The measured tree has 73 fragment links, of which 55 cross-file
  (49 in living docs) and 18 bare same-file fragments left to MD051. All 55 resolve. The proposal, design, and
  living-docs concept now carry the measured numbers.
- The design described stripping underscore emphasis at word edges but did not anticipate code spans. `Slug` protects
  code-span underscores with a sentinel and applies a proper CommonMark backtick-run match, so `` `__init__` ``,
  `` `_meta` ``, and `` `a_b_` `` keep every underscore while ordinary emphasis still drops its markers.
- `good-vibes fix --fast` skips generated regions, so the `LintRules` reference list needed a plain `good-vibes fix`
  run; a later `verify markdown` pass re-wrapped two generator lines.
- `docs lint --all` still exits 1 in this worktree on a pre-existing finding unrelated to this change:
  `ARCHITECTURE.md` is 907 prose words against a 700 cap, plus `summary-short` and `area-size` warnings. It reports no
  `anchor` finding.
- Setext headings produce no anchor and an emoji-only heading slugs to nothing, so a link to either is still reported.
  `rumdl`'s config forces ATX, so a compliant repo does not hit the first case.
- Explicit HTML anchors (`<a id="x">`) are not headings and are reported; the fix today is a heading or a link without
  the fragment.

## Follow-ups

- **Normalize Unicode in slugs.** Normalize heading text and fragments to NFC, or compare normalized forms, so a
  decomposed non-ASCII heading and a precomposed fragment agree with `rumdl`; add a table case with an accented
  heading.
- **Retire the trim change's hand-run grep.** `changes/trim-high-level-docs/design.md` still says no check follows
  cross-file anchors and verifies with an `rg`. Rewrite that line to use `good-vibes docs lint --all` and drop the
  "the worker rewords a heading" risk it guards by hand.
- **Settle the `ARCHITECTURE.md` prose budget.** Bring the doc under the 700-word cap, or record a deliberate
  override, so a full `docs lint --all` exits 0.
- **Decide on explicit HTML anchors.** Either resolve `<a id="x">` (and `<a name="x">`) as anchors or document a
  supported way to link a hand-placed anchor without tripping the rule.
- **Align repeat numbering with GitHub if `rumdl` moves.** If MD051 adopts collision-avoiding suffixes, update
  `markdown.Anchors` and its repeat test together so the two stay in step.
