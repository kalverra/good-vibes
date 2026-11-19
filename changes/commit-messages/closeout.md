# Close-out

## Consequences

Git history from orchestrated runs is easier to read and query: subjects stay under 72 characters, bodies explain why a change happened, and `Change`, `ADR`, `Phase`, and `Ticket` trailers parse with `git interpret-trailers`. Keeping proposal metadata (`Title`, `ADRPath`, `Tickets`) on `Run` and commit prose (`CommitSubject`, `CommitBody`) on `Checkpoint` keeps commit planning pure and lets replay work after the change folder is deleted.

The trade-off is five new `omitempty` fields in `state.json` that must remain backward-compatible with older runs, plus an extra `## Commit` instruction in worker prompts. We would revisit adding repository-level commit dialect configuration if downstream projects need strict Conventional Commits enforcement.

## Alternatives considered

- **Dedicated commit-drafting LLM turn per checkpoint.** Rejected because it adds an extra LLM call and latency to every checkpoint. Piggybacking on the note the worker already writes at the end of its turn costs zero extra turns while the diff and design are in context.
- **Purely deterministic reformatting of raw TODO lines.** Rejected because code can wrap lines, strip backticks, and fix trailers, but cannot supply the *why* missing from implementation checklists.
- **Requiring `## Commit` in `CheckTaskNote`.** Rejected because a missing section would trigger repair turns or block a run. Making it optional with deterministic fallbacks guarantees zero extra turns and handles legacy checkpoints.
- **Reading `proposal.md` and project config inside `CommitPlans`.** Rejected because `CommitPlans` must remain pure and work after `changes/<slug>/` is deleted. Snapshotting metadata onto `Run` at start and resume avoids filesystem coupling.
- **Forcing Conventional Commits by default.** Rejected because not all repositories use that dialect. Preserving an explicit `type(scope):` prefix when present while defaulting to capitalized imperative subjects works across repos without new config.

## Implementation notes

- The design named the integration prompt template `prompts/integration-worker.md` and the task approval method `approveTask`; in the codebase they are `prompts/integration.md` and `lane.approve`.
- `docs/concepts/orchestrated-runs.md` was already at its 1200-line budget, so documenting the commit format required raising `budget.max_lines` to 1220.
- `wrapBody` uses the 72-column constant directly instead of accepting a width parameter to satisfy `golangci-lint`'s `unparam` check.
- Limits: if a worker omits `## Commit` or writes *what* instead of *why*, the binary enforces formatting bounds and falls back deterministically without spending a retry turn. `ADRPath` is snapshotted from the decision doc config at run start or resume; if no decision doc type is configured, `ADR:` is omitted, and later config changes do not rewrite an existing run's snapshot.

## Follow-ups

- Propose optional repository-level commit style settings (such as enforcing Conventional Commits prefixes or custom trailer keys) if downstream repositories need strict dialect validation beyond preserving explicit `type(scope):` prefixes.
