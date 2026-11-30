# Final fix: Recovery rules, decisions, and the printed recipe

## Commit

Fix landing recovery drift and printed path

`problemFromPreflight` repeated `Blocked`'s summary, reasons, and recovery rules, so a post-recheck view could drift; both now build through `ship.ProblemFor`. The session's private decisions embed the exported `Decisions` so one value holds the overwrite and stash choices, and a cli test pins the recipe commands a person sees when a ship stops without a screen. The proposal records the acceptance the architecture guard requires for its `ARCHITECTURE.md` amendment.
