# Task 8

## Done

- Added an **Upgrade** section to `docs/guides/install.md`: the notice line, the 24-hour cache under the user cache
  directory, the clean-release/terminal/no-CI eligibility rules, the silent cases, and both off switches
  (`upgrade_notice = false` and `GOOD_VIBES_UPGRADE_NOTICE=false`), with a pointer to `good-vibes update` for each repo.
- Added `covers: internal/upgrade` to the install guide's front matter, so a change to the notice's behavior puts the
  guide on the docs impact list.
- Added the **Upgrade notice** entry to `GLOSSARY.md`, with the exact line and the two ways to turn it off.
- Ran `good-vibes docs generate config`; it made no changes because the `upgrade_notice` row was already current.

## Deviations

None.

## Open issues

- `good-vibes check release-cadence` still fails on one generated region: `docs/reference/commands.md`, the missing
  keybinding-row drift recorded in Task 4. This task does not touch the commands reference.
- `good-vibes docs lint` reports the three existing warnings: the short `build-version` summary, the hand-written
  `change-files` reference, and the over-cap `orchestration` area.

## Next-phase notes

- That was the last task in Phase 4. The change is ready for its close-out; no later task needs these files.
- The install guide and `GLOSSARY.md` both show the notice example in a `text` fence. The command and flag name rules
  read inline code spans only, and a span such as `good-vibes v0.5.0 is out` reads as an invalid command named `v`.
  Keep the example fenced when editing either doc.

## Commit

docs(release): document the upgrade notice

The install guide never told anyone the new once-a-day line exists or how to quiet it. A new Upgrade section names the
builds and terminals that see it, the cache behind it, and both off switches, and the glossary coins the term.
