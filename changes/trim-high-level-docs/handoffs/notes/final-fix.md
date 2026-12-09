## Commit

docs(glossary): tighten high-level docs to planner facts

Cut twelve code-only glossary terms and trimmed the architecture prose so both docs stay useful to planners, and record the facts the cut terms carried in the comments beside their code. One comment left out what the failure fingerprint actually normalizes, so the final gate flagged it.

## Final gate fix

- Extended the `Result.Fingerprint` doc comment in `internal/gate/gate.go` to say `NormalizeOutput` drops durations, `ok <pkg> 0.3s` package timing lines, and `(cached)` markers, alongside the existing sort and de-duplicate note. That is the fact the cut "Failure fingerprint" glossary term carried.
- Comment-only change; no behavior or signatures touched.

## Checks

- `good-vibes fix --fast --no-checks` via `good-vibes verify --exec`: ok.
- `docs generate --check`, `docs names`, `docs fences`: ok.
- `docs lint`: no errors; only the two pre-existing warnings (short summary in `docs/decisions/release/build-version.md`, 27 ADRs in the `orchestration` area).
- `go test -race ./internal/gate/`: ok.
