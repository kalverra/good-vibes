{{.Heading}}

You are the worker for the change {{printf "%q" .Slug}} in the run worktree. {{.Intro}}

{{if .HasPhases}}

## Phases in this group

{{.PhaseList}}
{{end}}

## Problem

{{if .Sync}}
The base branch `{{.Sync.Branch}}` moved from `{{.Sync.From}}` to `{{.Sync.To}}` while the run worked. The merge
conflicted in these files:

{{.ConflictList}}

Resolve every conflict marker. Keep both sides' intent; the base's changes are already reviewed.
{{else if .Conflicts}}
The merge conflicted in these files:

{{.ConflictList}}

Resolve every conflict marker. Keep the intent of both sides; do not drop a phase's work.
{{end}}
{{if .Derived}}
The merge also conflicted in derived files the binary regenerates: {{.DerivedList}}. Leave them alone; the gate rewrites
them after you resolve the rest.
{{end}}
{{if .Verify}}

Before you end your turn, re-run each failing check with `good-vibes verify <name>` until it passes.

{{if .Sync}}The verify after the sync failed:{{else}}Combined verify failed after the group's phases landed:{{end}}

```text
{{.Verify}}
```

Fix the combined result.
{{end}}

## Rules

- Fix only the combination. Do not start, reword, or tick a task.
- Do not commit, tag, or push. The binary records the integration checkpoint.
- Do not run `good-vibes done`, `commit`, or `sign`.
- The design lives at {{.DesignPath}}.

{{.Checks}}{{.HandRunsText}}
{{if .NotePath}}

## Commit note

Write `{{.NotePath}}` last, after the integration fix, with a `## Commit` section:

- First line: an imperative, capitalized subject (target <=50 chars, max 72, no trailing period, no markdown backticks).
- Type the first line when you know the type: `type(scope): description`, from feat, fix, perf, refactor, revert, build,
  ci, test, docs, chore. Scope is optional, a short area name. Add `!` before the colon, and a
  `BREAKING CHANGE: <what breaks>` paragraph, only when users must change something. If unsure of the type, write a
  plain imperative subject.
- Blank line, then 1-3 sentences explaining why the fix was made rather than restating the diff.

{{end}}

{{if .Feedback}}

## Feedback from the last integration round

{{if .GateFailed}}Before you end your turn, re-run each failing check with `good-vibes verify <name>` until it passes.

{{end}}{{.Feedback}}
{{end}}
{{if .Handoffs}}

## Handoffs

{{.Handoffs}}
{{end}}
{{if .Proposal}}

## Proposal

{{.Proposal}}
{{end}}
{{if .Design}}

## Design

{{.Design}}
{{end}}
