## Done

- `implement` calls `check.Managed` before it prints the plan or opens the start screen, and prints each finding to
  stderr as `note: managed-<state>: <message>`.
- A test covers `implement --print` on a stale repo: it prints the note and still writes the plan.
- `update` now stamps a matching copy that has no stamp, so this repo's skills and `AGENTS.md` block are stamped.
  Running `update` here wrote `<!-- good-vibes dev -->` to every skill and `dev` in the `AGENTS.md` notice.
- `docs/concepts/implement-sessions.md` describes the note. The update docs and the design risk now say that an
  unstamped matching copy gains a stamp once.

## Deviations

Task 1 left a matching unstamped copy alone, so `update` reported `unchanged` for every copy in this repo and nothing
got stamped. The task asked for stamped copies, so `update` now writes a stamp when the body matches but no stamp
exists. An existing stamp still stays on an unchanged body, so a new release does not touch all nine files. The
`TestUpdateLeavesMatchingUnstampedCopiesAlone` test became `TestUpdateStampsMatchingUnstampedCopies`, and the design's
risk and verification sections were corrected to match.

`docs/reference/commands.md` grew by one body line after the update prose, so its budget rose from 792 to 793 and the
reason now names the unstamped-copy stamp.

## Open issues

The repo's own stamps say `dev` because `go run` builds without a release version. A later binary leaves those stamps
alone while the text matches, so they stay `dev` until a release changes the skill or block text.

## Next-phase notes

None: this is the last task in the change. Closing needs the close-out; the repo copies already report current under
`check`.

## Commit

feat(implement): note stale managed copies

Implement now prints the same drift warnings as check, so a session or plan can see that it started from outdated
skills. Update also stamps matching copies that predate stamps, so this repo and older checkouts record a version once.
