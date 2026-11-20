## Commit

Fix PR publishing gate, stack linking, and doc accuracy

Stopped runs were previously allowed through `good-vibes pr` even though replay skips non-done runs, which pushed an un-replayed branch and deleted checkpoint refs. Incremental 3+ level stacks also linked only one ancestor PR instead of walking the full chain back to trunk, and the landing screen's PR label bypassed `internal/publish`'s base resolver and risked a synchronous `git ls-remote` call. Aligning the architecture diagram and user docs removes inaccurate package edges and internal Go identifiers.
