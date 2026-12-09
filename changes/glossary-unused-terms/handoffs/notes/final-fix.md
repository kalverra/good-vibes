# Final fix notes

## Done

- Masked link destinations in the `entries-unused` use text with `markdown.Links` spans. A term in visible link text still
  counts, but a path or fragment into another file no longer does; the anchor-link rule is the only way a destination
  counts.
- Rewrote the anchor-link tests to use plain `#lane-recorder` fragments, kept one percent-encoded case for
  `anchorLink` decoding, and updated `use.txt` where `Budget override` and `Status feed` had been named only inside link
  destinations.
- Removed the "as you coin it" sentence from the docs skill's step 6 and changed "Adding a term is free" to "Adding a term
  needs no amendment", so the keep sentence is the only add rule. `good-vibes update` refreshed
  `.agents/skills/gv-docs/SKILL.md`.

## Commit

fix(docs): mask link targets in glossary lint

A link to another file could name a term through its fragment, so a code-only
term looked used and the unused-term warning never fired. Masking destinations
makes the anchor rule the only way a destination counts. The docs skill now
states one add rule instead of two that pointed opposite ways.
