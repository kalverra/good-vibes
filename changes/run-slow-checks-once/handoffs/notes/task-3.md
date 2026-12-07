# Task 3

## Done

- Gave the final `race` check `fresh = "go clean -testcache && go test -race ./..."`, so a fresh pass clears the run's test results and then records new ones.
- Gave `docs-generated`, `docs-names`, and `docs-fences` `fresh` equal to their `run`, so an attempt whose docs and Go inputs did not move reuses them.
- Set `GOCACHE = "{run_cache}/go"` under `[implement.final.verify.env]` and removed the `GOFLAGS = "-count=1"` pin.
- Replaced the pin's comment with one explaining the fresh-once rule and the run-scoped cache.

## Deviations

None.

## Open issues

- The first final attempt of a run pays one cold race build into `.good-vibes/runs/<id>/cache/go`; later attempts and a resume build warm. The folder lives until the run's state is cleaned up.
- `resyncVerify` still runs each check's plain `run` command with the run-cache env, so a resync warms the cache without a fresh pass.
- The design's end-to-end check (a second final attempt logging `race (passed, cached, …)`) was not observed in this turn; only config load and `config show --origin` were exercised here.

## Next-phase notes

No tasks remain in the design. The close-out should record that the repo now opts into the fresh-once rule and that the `-count=1` pin is gone.

## Commit

feat(config): opt repo into fresh final checks

The final gate paid a full race build every attempt. The repo now gives race a fresh command that clears only the run's test cache, opts the docs checks into reuse, and scopes Go's cache to the run so later attempts stay warm.
