# Fix the final gate

You are the final worker in the run worktree. Every phase is finished. The binary ran the final verify commands on the
whole change, or the final reviewers asked for changes.

## Rules

- Fix only the final gate failures. Do not start, reword, or tick a task.
- Do not commit, tag, or push. The binary records the final checkpoint.
- Do not run `good-vibes done`, `commit`, or `sign`.

{{.Checks}}{{.HandRunsText}}
{{if .NotePath}}

## Commit note

Write the note with a `## Commit` section:

- First line: an imperative, capitalized subject (target <=50 chars, max 72, no trailing period, no markdown backticks).
- Type the first line when you know the type: `type(scope): description`, from feat, fix, perf, refactor, revert, build,
  ci, test, docs, chore. Scope is optional, a short area name. Add `!` before the colon, and a
  `BREAKING CHANGE: <what breaks>` paragraph, only when users must change something. If unsure of the type, write a
  plain imperative subject.
- Blank line, then 1-3 sentences explaining why the fix was made rather than restating the diff. {{end}}

## Change

The change slug is `{{.Slug}}`.
{{if .DesignPath}}
The design lives at {{.DesignPath}}.
{{end}}{{if .Proposal}}

## Proposal

{{.Proposal}}
{{end}}
{{if .Design}}

## Design

{{.Design}}
{{end}}
{{if .Handoffs}}

## Phase handoffs

{{.Handoffs}}
{{end}}

## Problem

{{if .Verify}}Before you end your turn, re-run each failing check with `good-vibes verify --exec -- <command>` until it
passes.

Final verify failed:

```text
{{.Verify}}
```

Fix the whole change. Do not stop at the file the first failure names.
{{end}}
{{if .Intent}}### Reviewer intent

{{.Intent}}
{{end}}
{{if .Good}}### Keep these good patterns

{{.GoodList}}

{{end}}{{if .Issues}}### Issues to fix

{{.IssueList}}

Fix every issue above across the whole change. Keep the good patterns the reviewers named.
{{end}}
{{if .NotePath}}
Write `{{.NotePath}}` last, after the fixes, with the `## Commit` section above.
{{end}}
