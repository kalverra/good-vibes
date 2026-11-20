## Commit

Sync form cadence and catalog updates through Draft

One-phase orchestrated forms and background catalog discovery previously left Draft out of sync, dropping cadence
changes and normalized roles on submit while preserving dead phase-save code. Delegating cadence updates, catalog
normalization, and team-limit calculation to Draft keeps form edits and submit results consistent.
