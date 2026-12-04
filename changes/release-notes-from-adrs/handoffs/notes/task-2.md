# Task 2 note

## Done

- Added one rule to the embedded `gv-propose` skill: set `breaking` with `--breaking <note>` or the front-matter field
  only when an upgrade needs a hand edit, and write one sentence naming what broke and the fix.
- Refreshed the installed copy at `.agents/skills/gv-propose/SKILL.md` so its body matches the template.
- Added a `Breaking change` term to `GLOSSARY.md` covering the proposal field, the ADR copy, and its place in release
  notes.

## Deviations

- The installed skill copy was edited by hand instead of with `good-vibes update`. A `go run` build resolves to a dirty
  dev version, so `update` would have rewritten the copy's stamp to `dev-<rev>-dirty`; the hand edit keeps the existing
  `dev` stamp and leaves every other managed copy untouched.
- The glossary term says "the release notes" in prose rather than naming `good-vibes release notes`, because that
  command does not exist yet and `docs lint` rejects an unknown command name. The command's own task adds its glossary
  term.

## Open issues

None.

## Next-phase notes

Task 3 can add the `good-vibes release notes` command and then name it in the glossary. The `Breaking change` term
already describes where a set `breaking` note shows up, so that term needs no further edit.

## Commit

docs(skills): document when to mark breaking

Proposal authors had no guidance on when a breaking note is needed, so release
notes would miss the cases that matter. The skill rule and glossary term make
the field's purpose clear at authoring time.
