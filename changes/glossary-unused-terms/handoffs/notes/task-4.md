# Task 4 notes

## Done

- Named all eleven `entries-unused` terms as plain words in the living doc that covers the output a reader meets:
  `Unfilled section` and `Reviews checklist` in `docs/concepts/change-lifecycle.md`, `Upgrade notice` in
  `docs/guides/install.md`, `Doc budget`, `Doc verdict`, `Derived file`, and `Fence check` in
  `docs/concepts/living-docs.md`, `Base sync`, `Suggested cadence`, and `Resume plan` in
  `docs/concepts/orchestrated-runs.md`, and `Hosted dashboard` in `docs/guides/herdr.md`.
- Left `GLOSSARY.md` untouched; every term already had a reader in the docs.
- `good-vibes docs lint --all` now reports no `entries-unused` or `entries-length` warning. The only warnings left are
  the two pre-existing ones: `summary-short` on `docs/decisions/release/build-version.md` and `area-size` on the
  orchestration area.

## Deviations

None.

## Open issues

- No term lacked a reader, so nothing is deferred to a later glossary change.
- The two remaining repo warnings are outside this change: the ADR summary is 38 characters, and the orchestration ADR
  area is at 27 live entries against a 25 cap.

## Next-phase notes

- A term that a doc only holds inside a generated doc (`commands.md`, `config.md`, `run-state.md`, or
  `doc-front-matter.md`) still counts as unused, because generated docs are excluded from the use text. Give it a home in
  a hand-written concept or guide, not in a generated reference.
- `good-vibes verify markdown` reflowed the edited paragraphs; later doc edits should run the markdown check after
  writing so line-length fixes land in the same turn.

## Commit

docs: name unused glossary terms in living docs

The unused-term lint only cleared when a hand-written doc named each glossary term where a reader meets it. Generated
reference pages do not count as use, so these terms needed a plain sentence in the concepts and guides.
