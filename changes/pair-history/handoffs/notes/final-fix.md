## Commit

Fix pair history count, dedupe, and docs

A used lineup's reason now reports the window the store actually held, so five runs read `ran in 5 of 5 runs` instead of
claiming 50. The `add` dedupe uses the same resolved key as history grouping, which keeps a tier and its model from
appearing as two choices, and the duplicate lineup rules in the docs now live only where the implementation explains
them.
