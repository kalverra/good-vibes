# Final fix

## Done

- Kept code-span content literal in `markdown.Slug`: underscores inside a span are protected from the intraword rule, so
  `` `__init__` `` slugs to `__init__`, `` `_meta` `` to `_meta`, and `` `a_b_` `` to `a_b_`. Text outside code spans
  still drops underscore emphasis markers and keeps intraword ones.
- Added `Slug` cases for those three headings and for `` `__init__` and `_meta` ``, each checked by hand against
  `rumdl check` (it accepts `#__init__-and-_meta` and rejects `#init-and-meta`).
- Added `TestLintAnchorsOffLevel`, so an `off` level suppresses the `anchor` rule for living and decision docs.
- Extended the anchor tests with a `GLOSSARY.md?x=1#turn` link that resolves and a `?x=1#turn` link whose empty path is
  skipped.
- Added a paragraph to `docs/concepts/living-docs.md` under Lint levels: lint follows `file.md#fragment` links into a
  target's headings, a decision-doc finding always warns, and a non-heading anchor is linked without the fragment. It
  links the rule list in `docs/reference/doc-front-matter.md#lint-rules`.
- Corrected the cross-file anchor-link counts in `proposal.md` and `design.md` from 99 (93 living) to the measured 55
  (49 living), including the Done-when, Verification, and phase 2 risk lines.

## Deviations

- The design's original count was wrong. The phase 2 handoff already records the measured 55 cross-file fragment links
  (49 in living docs), and the proposal and design now carry the same numbers; a closeout should repeat 55 and 49.
- A quick `fix --fast` re-wraps prose inside the whole-body generated region of `doc-front-matter.md`, which then reads
  as stale. A plain `good-vibes fix` regenerates it; the tree is left in that state and `docs generate --check` passes.

## Open issues

- `good-vibes docs lint --all` still exits 1 on this worktree from a pre-existing finding unrelated to this change:
  `ARCHITECTURE.md` has 907 prose words against a 700 cap. It reports no `anchor` finding.
- Inline HTML anchors (`<a id="x">`) are still reported, as the design accepts.

## Commit

feat(docs): check cross-file heading anchors

rumdl's MD051 only checks same-file anchors, so a link like `GLOSSARY.md#turn` rots silently when the heading is
renamed. The new `anchor` rule resolves the fragment against the target's heading slugs in rumdl's GitHub style,
including literal underscores in code spans, and always warns in decision docs so history never blocks a change.
