# Final fix notes

## Done

- `lintADRFolders` now skips a pre-migration flat ADR when `docs.lint.existing` is `off`, instead of emitting a finding
  whose severity is the literal `off`.
- Added coverage for a changed flat ADR under `existing = "off"`, the path that reached the bad finding.
- The `gv-areas` skill template and the installed copy now say `set`, `rename`, and `sync` move files and fix links,
  and steps 6 and 7 run `good-vibes docs area sync` after a hand-added `replaces`, so the older ADR lands in
  `replaced/`.
- Corrected the Rules line to let the commands move files rather than telling an agent to touch only front matter.

## Commit

Fix area lint severity and stale areas skill

A changed flat ADR leaked a finding with severity `off`, which `check` passed through instead of hiding, and the shipped
skill still told agents to hand-move ADRs, leaving `check` red on the next run. Both now match the behavior the change
ships.
