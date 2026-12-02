## Done

- The publish provider interface gained `SquashSettings(ctx, dir) (SquashSettings, bool, error)`, and
  `GitHubProvider` reads `allow_squash_merge`, `squash_merge_commit_title`, and `squash_merge_commit_message` with
  `gh api repos/{owner}/{repo}`.
- `publish.Publish` asks once per non-dry-run publish, adds one warning to `Result.Warnings` when squash is allowed and
  the title or message is not `PR_TITLE`/`PR_BODY`, and the existing result printer writes it to stderr with the
  `gh api -X PATCH` command that fixes the settings.
- Tests cover the GitHub read and its silent read failure, the warning combinations, one warning per publish, and the
  warning reaching `good-vibes pr` output.
- `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` give the recommended settings, the fix command,
  and note that merge and rebase keep every per-task commit and its `Task` trailer.

## Deviations

None. The warning runs in `publish.Publish` rather than in the `pr` command, so the current-branch and landing publish
paths inherit it without separate wiring.

## Open issues

- Dry runs skip the settings read, so `pr --dry-run` never warns.
- The landing flow calls `publishSingleRun` without printing `Result.Warnings`; only `pr` and `pr --current` show the
  warning today.
- The warning says the record is dropped even when only one of the two modes is wrong; the fix command always sets
  both.

## Next-phase notes

- Phase 5's `docs why --fetch` is unaffected. The warning is repository-wide and has no per-change state.
- Any new provider must answer `SquashSettings`; return `ok = false` to stay silent.

## Commit

Warn when squash merges drop the record

GitHub can squash a pull request into a commit that ignores its body, which would discard the provenance block. Publish
now reads the repository's squash settings once and prints the gh api command that keeps the pull request title and
body.
