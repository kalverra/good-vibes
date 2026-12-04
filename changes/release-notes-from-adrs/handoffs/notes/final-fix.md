# Final fix

## What changed

- Extracted `forgeBaseURL` in `internal/cli/prbody.go` and used it from both PR body links and `runReleaseNotes`.
- Built the release decisions path from `recordLayout(...).Decisions.Root` and deleted `decisionsRel`.
- Dropped `release body` from the glossary's `Release notes` avoid list, because the GitHub field name is used on purpose in the command help and runbook.

## Commit

refactor(cli): Share forge base URL resolution

The release command repeated the remote defaulting and repo URL lookup that PR body links already use, and derived the
decisions root a second way. Both now go through `forgeBaseURL` and `recordLayout`, so a change to either rule lands in
one place; the glossary also stops rejecting the release body term its own docs use.
