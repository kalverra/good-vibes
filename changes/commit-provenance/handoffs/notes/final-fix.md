## Commit

Centralize trailer reads in provenance

The change gives `internal/provenance` one owner for the trailer keys, parsing, and formatting, so `docs why` and `gitx`
stop keeping their own copies of the same grammar. A squash answer that cannot reach the task offline now names the
pull request, so the reader learns that `--fetch` can finish the lookup. The `docs for` help keeps a `--json` example
from its own command instead of borrowing one from `docs why`.
