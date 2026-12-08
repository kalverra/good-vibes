# Write the close-out for the change {{printf "%q" .Slug}}

You are the close-out worker for the change {{printf "%q" .Slug}} in the run worktree. The code is finished and the
final gate approved it. Write the close-out for `good-vibes done`.

## This turn

Write `{{.OutputPath}}` now. Begin it with the `# Close-out` title and the five sections the contract names:

```markdown
# Close-out
```

Write only `{{.OutputPath}}`. Do not edit code, docs, the design, or any other file. Do not tick checkboxes, commit,
tag, or push. Do not run `good-vibes done`.

{{.Guide}}
{{if .Intent}}

## Final reviewers' intent

{{.Intent}}
{{end}}{{if .Good}}

## Patterns to keep

{{.GoodList}}
{{end}}{{if .FollowUps}}

## Follow-ups the reviews deferred

A task, phase, or final review approved with these findings deferred. List every one under the close-out's
`## Follow-ups` section, each specific enough to propose as later work:

{{.FollowUpsList}}
{{end}}
{{if .Handoffs}}

## Phase handoffs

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
